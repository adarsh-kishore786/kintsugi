package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
	"google.golang.org/genai"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
)

// cycleState flows through the ADK workflow graph for one generation
// cycle: suite -> attack -> heal -> route -> commit | cleanup.
type cycleState struct {
	Cfg            *runConfig
	Tools          *tools.Placeholder
	Branch         branchInfo
	SuitePaths     []string
	Results        []tools.ScheduleResult
	PassedBefore   int
	Total          int
	Failures       []tools.ScheduleResult
	AttackAdmitted int
	Heal           healOutcome
	Accepted       []acceptedNote
	Failed         []failedNote
	AttackSeq      int
	NearMissDir    string
	Commit         string
}

// runCycleWorkflow builds and runs the ADK workflow graph for one cycle.
// Nodes are explicit: suite, attack fan-out, heal agent, route (emitting
// conditional node), commit, cleanup.
func runCycleWorkflow(ctx context.Context, cfg runConfig, client *nexusClient, tr *tools.Placeholder, bi branchInfo, gen int, accepted []acceptedNote, failed []failedNote, attackSeq int) (*cycleState, error) {
	nearMissDir := filepath.Join(filepath.Dir(cfg.suiteDir), "nearmiss")
	suitePaths, err := suiteFiles(cfg.suiteDir)
	if err != nil {
		return nil, err
	}
	if len(suitePaths) == 0 {
		return nil, fmt.Errorf("no schedules in %s", cfg.suiteDir)
	}

	st := &cycleState{
		Cfg:         &cfg,
		Tools:       tr,
		Branch:      bi,
		SuitePaths:  suitePaths,
		Accepted:    accepted,
		Failed:      failed,
		AttackSeq:   attackSeq,
		NearMissDir: nearMissDir,
	}

	nodeSuite := workflow.NewFunctionNode("suite", func(_ agent.Context, _ string) (*cycleState, error) {
		fmt.Printf("\n=== cycle %d: branch %s (from %s) ===\n", gen, bi.Branch, bi.Base)
		fmt.Printf("-- phase 0: run suite on %s --\n", bi.storeDir())
		results, err := tr.RunSuite(bi.storeDir(), st.SuitePaths)
		if err != nil {
			return nil, err
		}
		st.Results = results
		st.PassedBefore = countPassed(results)
		st.Total = len(results)
		fmt.Printf("[suite] base store: %d/%d pass\n", st.PassedBefore, st.Total)
		return st, nil
	}, workflow.NodeConfig{})

	nodeAttack := workflow.NewFunctionNode("attack", func(ctx agent.Context, st *cycleState) (*cycleState, error) {
		if !cfg.attack || cfg.attackFanout <= 0 {
			return st, nil
		}
		fmt.Printf("-- phase 1: attack fan-out (%d parallel ADK agents, modes hypothesis/mutation/swarm) --\n", cfg.attackFanout)
		suiteEntries, err := loadSuiteEntries(cfg.suiteDir)
		if err != nil {
			return nil, err
		}
		nearMissEntries, _ := loadSuiteEntries(nearMissDir)
		aout := runAttackFanout(ctx, attackConfig{
			Tools:           tr,
			Client:          client,
			ResultsDir:      cfg.resultsDir,
			SuiteDir:        cfg.suiteDir,
			NearMissDir:     nearMissDir,
			StoreDir:        bi.storeDir(),
			Branch:          bi.Branch,
			Cycle:           gen,
			Fanout:          cfg.attackFanout,
			MaxTokens:       cfg.maxTokens,
			Temperature:     cfg.temperature,
			SuiteEntries:    suiteEntries,
			NearMissEntries: nearMissEntries,
			NextSeq:         st.AttackSeq + 1,
		})
		st.AttackSeq += cfg.attackFanout
		for _, rec := range aout.Records {
			if err := appendAttempt(cfg.resultsDir, rec); err != nil {
				return nil, err
			}
			fmt.Printf("[attack] %s\n", attackSummary(rec))
		}
		st.AttackAdmitted = len(aout.Admitted)
		for i := range aout.Admitted {
			r := aout.Admitted[i]
			st.Results = append(st.Results, r)
			st.SuitePaths = append(st.SuitePaths, filepath.Join(cfg.suiteDir, r.Schedule))
		}
		sort.Strings(st.SuitePaths)
		st.Total = len(st.Results)
		if st.AttackAdmitted > 0 {
			fmt.Printf("[attack] %d new violating schedule(s) admitted to the train suite\n", st.AttackAdmitted)
		}
		return st, nil
	}, workflow.NodeConfig{})

	nodeHeal := workflow.NewFunctionNode("heal", func(ctx agent.Context, st *cycleState) (*cycleState, error) {
		failures := failingResults(st.Results)
		st.Failures = failures
		if len(failures) == 0 {
			fmt.Printf("[cycle %d] suite passes (%d/%d); no heal needed — no new branch\n", gen, st.Total, st.Total)
			return st, nil
		}
		byInv := map[string]int{}
		for _, f := range failures {
			byInv[f.Invariant]++
		}
		fmt.Printf("[cycle %d] %d failure(s) to heal: %v\n", gen, len(failures), byInv)
		fmt.Printf("-- phase 2: ONE heal agent (ADK LlmAgent + function tools; budget: %d patches, %d tool calls) --\n", cfg.maxPatches, cfg.maxToolCalls)

		healRes, err := runHeal(ctx, healConfig{
			Tools:        tr,
			Client:       client,
			ResultsDir:   cfg.resultsDir,
			SuiteDir:     cfg.suiteDir,
			SuitePaths:   st.SuitePaths,
			StoreDir:     bi.storeDir(),
			Branch:       bi.Branch,
			Cycle:        gen,
			Failures:     failures,
			PrevPassing:  passingSet(st.Results),
			PrevPassed:   countPassed(st.Results),
			Total:        st.Total,
			Accepted:     st.Accepted,
			Failed:       st.Failed,
			MaxPatches:   cfg.maxPatches,
			MaxToolCalls: cfg.maxToolCalls,
			MaxTokens:    cfg.maxTokens,
			Temperature:  cfg.temperature,
		})
		if err != nil {
			fmt.Printf("[heal] error: %v\n", err)
			st.Heal = healOutcome{LastRejection: "error", LastDetail: err.Error()}
			st.Failed = append(st.Failed, failedNote{Summary: fmt.Sprintf("cycle %d aborted", gen), Reason: err.Error()})
			return st, nil
		}
		st.Heal = healRes
		st.Failed = healRes.Failed
		if healRes.Accepted && healRes.AcceptedNote != nil {
			st.Accepted = append(st.Accepted, *healRes.AcceptedNote)
		}
		return st, nil
	}, workflow.NodeConfig{})

	nodeRoute := workflow.NewEmittingFunctionNode("route", func(ctx agent.Context, st *cycleState, emit func(*session.Event) error) (*cycleState, error) {
		route := "cleanup"
		if st.Heal.Accepted {
			route = "commit"
		}
		ev := session.NewEvent(ctx, ctx.InvocationID())
		ev.Routes = []string{route}
		if err := emit(ev); err != nil {
			return nil, err
		}
		return st, nil
	}, workflow.NodeConfig{})

	nodeCommit := workflow.NewFunctionNode("commit", func(_ agent.Context, st *cycleState) (*cycleState, error) {
		fmt.Printf("-- phase 4: commit accepted patch on %s --\n", bi.Branch)
		if _, err := st.Heal.Patch.ApplyToDir(bi.Worktree); err != nil {
			return nil, err
		}
		commit, cerr := commitStore(bi, st.Heal.AcceptedNote.AttemptID, st.Heal.AcceptedNote.Invariant,
			st.Heal.Outcome.SuitePassed, st.Heal.Outcome.SuiteTotal)
		if cerr != nil {
			fmt.Printf("[heal] warning: git commit failed: %v\n", cerr)
		}
		st.Commit = commit
		fmt.Printf("[heal] ACCEPTED %s patch=%s changed=%v\n",
			st.Heal.AcceptedNote.AttemptID, st.Heal.Patch.Hash(), st.Heal.Patch.ChangedFiles())
		fmt.Printf("[heal] suite %d/%d pass; committed %s on %s\n", st.Heal.Outcome.SuitePassed, st.Heal.Outcome.SuiteTotal, commit, bi.Branch)
		_ = appendCycle(cfg.resultsDir, cycleRecord{
			Cycle: gen, Branch: bi.Branch, Base: bi.Base,
			PassedBefore: st.PassedBefore, Total: st.Total, Failures: len(st.Failures),
			AttackAdmitted: st.AttackAdmitted, HealAccepted: true,
			PassedAfter:   st.Heal.Outcome.SuitePassed,
			PatchAttempts: st.Heal.PatchAttempts, ToolCalls: st.Heal.ToolCalls,
			DiffHash: st.Heal.Patch.Hash(), Commit: commit,
		})
		return st, nil
	}, workflow.NodeConfig{})

	nodeCleanup := workflow.NewFunctionNode("cleanup", func(_ agent.Context, st *cycleState) (*cycleState, error) {
		if st.Heal.Accepted {
			return st, nil
		}
		if st.Heal.LastRejection != "" {
			fmt.Printf("[heal] no acceptable patch after %d patch attempt(s), %d tool call(s) (last: %s: %s)\n",
				st.Heal.PatchAttempts, st.Heal.ToolCalls, st.Heal.LastRejection, truncate(st.Heal.LastDetail, 200))
		}
		fmt.Printf("[cycle %d] no new branch — cleaning up %s\n", gen, bi.Branch)
		_ = cleanupFailedCycle(bi)
		_ = appendCycle(cfg.resultsDir, cycleRecord{
			Cycle: gen, Branch: bi.Branch, Base: bi.Base,
			PassedBefore: st.PassedBefore, Total: st.Total, Failures: len(st.Failures),
			AttackAdmitted: st.AttackAdmitted, HealAccepted: false, PassedAfter: st.PassedBefore,
			PatchAttempts: st.Heal.PatchAttempts, ToolCalls: st.Heal.ToolCalls,
			Detail: st.Heal.LastRejection + ": " + st.Heal.LastDetail,
		})
		return st, nil
	}, workflow.NodeConfig{})

	edges := workflow.Concat(
		workflow.Chain(workflow.Start, nodeSuite, nodeAttack, nodeHeal, nodeRoute),
		[]workflow.Edge{
			{From: nodeRoute, To: nodeCommit, Route: workflow.StringRoute("commit")},
			{From: nodeRoute, To: nodeCleanup, Route: workflow.StringRoute("cleanup")},
		},
	)

	wfAgent, err := workflowagent.New(workflowagent.Config{
		Name:        fmt.Sprintf("cycle_%d", gen),
		Description: "Kintsugi cycle: suite -> attack fan-out -> heal agent -> commit or cleanup",
		Edges:       edges,
	})
	if err != nil {
		return st, err
	}
	r, err := runner.New(runner.Config{
		AppName:           "kintsugi",
		Agent:             wfAgent,
		SessionService:    session.InMemoryService(),
		AutoCreateSession: true,
	})
	if err != nil {
		return st, err
	}
	for _, runErr := range r.Run(ctx, "kintsugi", fmt.Sprintf("cycle-%d", gen),
		genai.NewContentFromText("run", "user"), agent.RunConfig{MaxLLMCalls: 1000}) {
		if runErr != nil {
			return st, runErr
		}
	}
	return st, nil
}
