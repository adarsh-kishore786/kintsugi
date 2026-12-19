package infra

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
	"google.golang.org/genai"

	"github.com/adarsh-kishore786/kintsugi/agents/infra/tools"
)

// cycleState flows through the ADK workflow graph for one generation
// cycle: suite -> attack -> heal -> route -> commit | cleanup.
type cycleState struct {
	Cfg            *runConfig
	Tools          *tools.InfraTools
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
	Attempt        int
	ForceRewrite   bool
	Refactor       bool
	NearMissDir    string
	Commit         string
	HeldoutPassed  int
	HeldoutTotal   int
	Ledger         *atomLedger
	NovelAtoms     []string
	AttackHistory  []string
}

// runCycleWorkflow builds and runs the ADK workflow graph for one cycle.
// Nodes are explicit: suite, attack fan-out, heal agent, route (emitting
// conditional node), commit, cleanup.
func runCycleWorkflow(ctx context.Context, cfg runConfig, client *nexusClient, tr *tools.InfraTools, bi branchInfo, gen, attempt int, accepted []acceptedNote, failed []failedNote, attackSeq int, attackHistory []string, forceRewrite, refactorDue bool) (*cycleState, error) {
	nearMissDir := filepath.Join(filepath.Dir(cfg.suiteDir), "nearmiss")
	suitePaths, err := suiteFiles(cfg.suiteDir)
	if err != nil {
		return nil, err
	}
	if len(suitePaths) == 0 {
		return nil, fmt.Errorf("no schedules in %s", cfg.suiteDir)
	}

	st := &cycleState{
		Cfg:           &cfg,
		Tools:         tr,
		Branch:        bi,
		SuitePaths:    suitePaths,
		Accepted:      accepted,
		Failed:        failed,
		AttackSeq:     attackSeq,
		Attempt:       attempt,
		ForceRewrite:  forceRewrite,
		NearMissDir:   nearMissDir,
		AttackHistory: attackHistory,
		Ledger:        loadAtomLedger(cfg.resultsDir),
	}
	// Workflow nodes receive converted copies of the state; keep the latest
	// state seen by any node as the result of the workflow.
	latest := st

	nodeSuite := workflow.NewFunctionNode("suite", func(_ agent.Context, _ string) (*cycleState, error) {
		fmt.Printf("\n=== cycle %d (attempt %d): branch %s (from %s) ===\n", gen, attempt, bi.Branch, bi.Base)
		fmt.Printf("-- phase 0: run suite on %s --\n", bi.storeDir())
		results, err := tr.RunSuite(bi.storeDir(), st.SuitePaths)
		if err != nil {
			return nil, err
		}
		st.Results = results
		st.PassedBefore = countPassed(results)
		st.Total = len(results)
		for _, r := range results {
			if fresh := st.Ledger.observe(r.Atoms); len(fresh) > 0 {
				st.NovelAtoms = append(st.NovelAtoms, fresh...)
			}
		}
		_ = st.Ledger.save()
		fmt.Printf("[suite] base store: %d/%d pass (novel atoms: %d)\n", st.PassedBefore, st.Total, len(st.NovelAtoms))
		latest = st
		return st, nil
	}, workflow.NodeConfig{})

	nodeAttack := workflow.NewFunctionNode("attack", func(ctx agent.Context, st *cycleState) (*cycleState, error) {
		if !cfg.attack || cfg.attackFanout <= 0 {
			return st, nil
		}
		if streak := deltaGapStreak(cfg.resultsDir); streak >= 2 {
			fmt.Printf("[attack] frozen: Δ gap > 15pp for %d consecutive generations; suite growth paused\n", streak)
			latest = st
			return st, nil
		}
		fmt.Printf("-- phase 1: attack fan-out (%d parallel ADK agents, modes hypothesis/mutation/swarm) --\n", cfg.attackFanout)
		suiteEntries, err := loadSuiteEntries(cfg.suiteDir)
		if err != nil {
			return nil, err
		}
		nearMissEntries, _ := loadSuiteEntries(nearMissDir)
		aout := runAttackFanout(ctx, attackConfig{
			Root:            cfg.root,
			Tools:           tr,
			Client:          client,
			ResultsDir:      cfg.resultsDir,
			SuiteDir:        cfg.suiteDir,
			NearMissDir:     nearMissDir,
			StoreDir:        bi.storeDir(),
			Branch:          bi.Branch,
			Cycle:           attempt,
			Fanout:          cfg.attackFanout,
			MaxTokens:       cfg.maxTokens,
			Temperature:     cfg.temperature,
			SuiteEntries:    suiteEntries,
			NearMissEntries: nearMissEntries,
			Failures:        failingResults(st.Results),
			NovelAtoms:      st.NovelAtoms,
			History:         st.AttackHistory,
			ArchiveDirs:     archiveStoreDirsForBase(cfg.resultsDir, bi.Base, 4),
			NextSeq:         st.AttackSeq + 1,
		})
		st.AttackSeq += cfg.attackFanout
		for _, rec := range aout.Records {
			if err := appendAttempt(cfg.resultsDir, rec); err != nil {
				return nil, err
			}
			fmt.Printf("[attack] %s\n", attackSummary(rec))
			st.AttackHistory = append(st.AttackHistory, attackSummary(rec))
		}
		if len(st.AttackHistory) > 24 {
			st.AttackHistory = st.AttackHistory[len(st.AttackHistory)-24:]
		}
		st.AttackAdmitted = len(aout.Admitted)
		for i := range aout.Admitted {
			r := aout.Admitted[i]
			st.Results = append(st.Results, r)
			st.SuitePaths = append(st.SuitePaths, filepath.Join(cfg.suiteDir, r.Schedule))
			if fresh := st.Ledger.observe(r.Atoms); len(fresh) > 0 {
				st.NovelAtoms = append(st.NovelAtoms, fresh...)
			}
		}
		_ = st.Ledger.save()
		sort.Strings(st.SuitePaths)
		st.Total = len(st.Results)
		if st.AttackAdmitted > 0 {
			fmt.Printf("[attack] %d new violating schedule(s) admitted to the train suite\n", st.AttackAdmitted)
		}
		latest = st
		return st, nil
	}, workflow.NodeConfig{})

	nodeHeal := workflow.NewFunctionNode("heal", func(ctx agent.Context, st *cycleState) (*cycleState, error) {
		failures := failingResults(st.Results)
		st.Failures = failures
		st.Refactor = refactorDue && len(failures) == 0
		if len(failures) == 0 && !st.Refactor {
			fmt.Printf("[cycle %d] suite passes (%d/%d); no heal needed — no new branch\n", gen, st.Total, st.Total)
			latest = st
			return st, nil
		}
		if len(failures) > 0 {
			byInv := map[string]int{}
			for _, f := range failures {
				byInv[f.Invariant]++
			}
			fmt.Printf("[cycle %d] %d failure(s) to heal: %v\n", gen, len(failures), byInv)
		}
		fmt.Printf("-- phase 2: ONE heal agent (ADK LlmAgent + function tools; budget: %d patches, %d tool calls) --\n", cfg.maxPatches, cfg.maxToolCalls)
		if st.Refactor {
			fmt.Printf("[cycle %d] refactor generation (every %d): quality-only patch, byte-identical traces required\n", gen, cfg.refactorEvery)
		}

		healRes, err := runHeal(ctx, healConfig{
			Tools:        tr,
			Client:       client,
			ResultsDir:   cfg.resultsDir,
			SuiteDir:     cfg.suiteDir,
			SuitePaths:   st.SuitePaths,
			StoreDir:     bi.storeDir(),
			Branch:       bi.Branch,
			Cycle:        attempt,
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
			ForceRewrite: st.ForceRewrite,
			Refactor:     st.Refactor && len(failures) == 0,
		})
		if err != nil {
			fmt.Printf("[heal] error: %v\n", err)
			st.Heal = healOutcome{LastRejection: "error", LastDetail: err.Error()}
			st.Failed = append(st.Failed, failedNote{Summary: fmt.Sprintf("cycle %d aborted", gen), Reason: err.Error()})
			latest = st
			return st, nil
		}
		st.Heal = healRes
		st.Failed = healRes.Failed
		if healRes.Accepted && healRes.AcceptedNote != nil {
			st.Accepted = append(st.Accepted, *healRes.AcceptedNote)
		}
		latest = st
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
		latest = st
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
		hp, ht := evalHeldout(tr, bi.storeDir(), heldoutPaths(cfg))
		st.HeldoutPassed, st.HeldoutTotal = hp, ht
		if ht > 0 {
			fmt.Printf("[heldout] %d/%d pass (Δ gap %.0fpp)\n", hp, ht, deltaPP(st.Heal.Outcome.SuitePassed, st.Heal.Outcome.SuiteTotal, hp, ht))
		}
		eff := suiteEfficiency(st.Heal.Outcome.Results)
		fmt.Printf("[efficiency] %.1f msgs/committed-write, p95 ticks commit/read %d/%d, writes/tick@SLA %.4f, durable-amp %.1f, read-amp %.1f, recovery p95 %d\n",
			eff.MsgsPerWrite, eff.TicksP95, eff.TicksReadP95, eff.ThroughputAtSla, eff.DurableAmp, eff.ReadAmp, eff.RecoveryP95)
		fullSha, _ := runGit(bi.Worktree, "rev-parse", "HEAD")
		snapDir, _ := snapshotStore(bi.storeDir(), cfg.resultsDir, gen)
		arch := loadArchive(cfg.resultsDir)
		arch.append(archiveEntry{
			Generation: gen, Branch: bi.Branch, Commit: commit, FullCommit: fullSha,
			SnapshotDir: snapDir, Passed: st.Heal.Outcome.SuitePassed, Total: st.Total,
			HeldoutPassed: st.HeldoutPassed, HeldoutTotal: st.HeldoutTotal,
			MsgsPerWrite: eff.MsgsPerWrite, TicksP95: eff.TicksP95, TicksReadP95: eff.TicksReadP95,
			ThroughputAtSla: eff.ThroughputAtSla, RecoveryP95: eff.RecoveryP95,
			DurableAmp: eff.DurableAmp, ReadAmp: eff.ReadAmp,
			DiffHash: st.Heal.Patch.Hash(), Accepted: true,
		})
		_ = arch.save(cfg.resultsDir)
		fmt.Printf("[heal] ACCEPTED %s patch=%s changed=%v\n",
			st.Heal.AcceptedNote.AttemptID, st.Heal.Patch.Hash(), st.Heal.Patch.ChangedFiles())
		fmt.Printf("[heal] suite %d/%d pass; committed %s on %s\n", st.Heal.Outcome.SuitePassed, st.Heal.Outcome.SuiteTotal, commit, bi.Branch)
		_ = appendCycle(cfg.resultsDir, cycleRecord{
			Cycle: attempt, Branch: bi.Branch, Base: bi.Base,
			PassedBefore: st.PassedBefore, Total: st.Total, Failures: len(st.Failures),
			AttackAdmitted: st.AttackAdmitted, HealAccepted: true,
			PassedAfter:   st.Heal.Outcome.SuitePassed,
			PatchAttempts: st.Heal.PatchAttempts, ToolCalls: st.Heal.ToolCalls,
			DiffHash: st.Heal.Patch.Hash(), Commit: commit,
			HeldoutPassed: st.HeldoutPassed, HeldoutTotal: st.HeldoutTotal,
			Refactor:        st.Refactor,
			MsgsPerWrite:    eff.MsgsPerWrite,
			TicksToCommit:   eff.TicksP95,
			TicksToReadP95:  eff.TicksReadP95,
			ThroughputAtSla: eff.ThroughputAtSla,
			RecoveryTicks:   eff.RecoveryP95,
			DurableAmp:      eff.DurableAmp,
			ReadAmp:         eff.ReadAmp,
		})
		latest = st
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
		hp, ht := evalHeldout(tr, bi.storeDir(), heldoutPaths(cfg))
		st.HeldoutPassed, st.HeldoutTotal = hp, ht
		eff := suiteEfficiency(st.Results)
		if cerr := cleanupFailedCycle(bi); cerr != nil {
			fmt.Printf("[cleanup] warning: cleanupFailedCycle: %v; forcing worktree prune\n", cerr)
			_ = os.RemoveAll(bi.Worktree)
			_, _ = runGit(bi.Root, "worktree", "prune")
			_, _ = runGit(bi.Root, "branch", "-D", bi.Branch)
		}
		_ = appendCycle(cfg.resultsDir, cycleRecord{
			Cycle: attempt, Branch: bi.Branch, Base: bi.Base,
			PassedBefore: st.PassedBefore, Total: st.Total, Failures: len(st.Failures),
			AttackAdmitted: st.AttackAdmitted, HealAccepted: false, PassedAfter: st.PassedBefore,
			PatchAttempts: st.Heal.PatchAttempts, ToolCalls: st.Heal.ToolCalls,
			HeldoutPassed: st.HeldoutPassed, HeldoutTotal: st.HeldoutTotal,
			Refactor:        st.Refactor,
			MsgsPerWrite:    eff.MsgsPerWrite,
			TicksToCommit:   eff.TicksP95,
			TicksToReadP95:  eff.TicksReadP95,
			ThroughputAtSla: eff.ThroughputAtSla,
			RecoveryTicks:   eff.RecoveryP95,
			DurableAmp:      eff.DurableAmp,
			ReadAmp:         eff.ReadAmp,
			Detail:          st.Heal.LastRejection + ": " + st.Heal.LastDetail,
		})
		arch := loadArchive(cfg.resultsDir)
		arch.append(archiveEntry{
			Generation: gen, Branch: bi.Branch, Passed: st.PassedBefore, Total: st.Total,
			HeldoutPassed: st.HeldoutPassed, HeldoutTotal: st.HeldoutTotal,
			MsgsPerWrite: eff.MsgsPerWrite, TicksP95: eff.TicksP95, TicksReadP95: eff.TicksReadP95,
			ThroughputAtSla: eff.ThroughputAtSla, RecoveryP95: eff.RecoveryP95,
			DurableAmp: eff.DurableAmp, ReadAmp: eff.ReadAmp, Accepted: false,
			Detail: st.Heal.LastRejection + ": " + st.Heal.LastDetail,
		})
		_ = arch.save(cfg.resultsDir)
		latest = st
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
		Name:        fmt.Sprintf("cycle_%d_%d", gen, attempt),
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
	for _, runErr := range r.Run(ctx, "kintsugi", fmt.Sprintf("cycle-%d-%d", gen, attempt),
		genai.NewContentFromText("run", "user"), agent.RunConfig{MaxLLMCalls: 1000}) {
		if runErr != nil {
			return latest, runErr
		}
	}
	return latest, nil
}

// heldoutPaths returns the sealed held-out schedules (never in prompts).
func heldoutPaths(cfg runConfig) []string {
	dir := filepath.Join(filepath.Dir(cfg.suiteDir), "heldout")
	paths, err := suiteFiles(dir)
	if err != nil {
		return nil
	}
	return paths
}

func evalHeldout(tr *tools.InfraTools, storeDir string, paths []string) (int, int) {
	if len(paths) == 0 {
		return 0, 0
	}
	results, err := tr.RunSuite(storeDir, paths)
	if err != nil {
		return 0, len(paths)
	}
	return countPassed(results), len(paths)
}

// suiteEff is the suite-level performance summary across schedules.
type suiteEff struct {
	MsgsPerWrite    float64
	TicksP95        int64
	TicksReadP95    int64
	ThroughputAtSla float64
	RecoveryP95     int64
	DurableAmp      float64
	ReadAmp         float64
}

// suiteEfficiency aggregates performance metrics across a suite:
// ratio metrics are summed from counts (exact); latency percentiles take
// the max per-schedule percentile (conservative).
func suiteEfficiency(results []tools.ScheduleResult) suiteEff {
	var e suiteEff
	var sends, committed, reads, durable, slaCommitted int
	var activeTicks int64
	for _, r := range results {
		m := r.Metrics
		sends += m.Sends
		committed += m.CommittedWrite
		reads += m.Reads
		if m.DurableWrites > 0 {
			durable += m.DurableWrites
		} else {
			durable += int(float64(m.DurableAmp)*float64(m.CommittedWrite) + 0.5)
		}
		slaCommitted += m.SlaCommitted
		activeTicks += m.ActiveTicks
		if m.TicksToCommit > e.TicksP95 {
			e.TicksP95 = m.TicksToCommit
		}
		if m.TicksToRead > e.TicksReadP95 {
			e.TicksReadP95 = m.TicksToRead
		}
		if m.RecoveryTicksP95 > e.RecoveryP95 {
			e.RecoveryP95 = m.RecoveryTicksP95
		}
	}
	if committed > 0 {
		e.MsgsPerWrite = float64(sends) / float64(committed)
		e.DurableAmp = float64(durable) / float64(committed)
	}
	if reads > 0 {
		e.ReadAmp = float64(sends) / float64(reads)
	}
	if activeTicks > 0 {
		e.ThroughputAtSla = float64(slaCommitted) / float64(activeTicks)
	}
	return e
}

// deltaPP is the train-vs-heldout gap in percentage points.
func deltaPP(trainPassed, trainTotal, heldPassed, heldTotal int) float64 {
	if trainTotal == 0 || heldTotal == 0 {
		return 0
	}
	tr := 100 * float64(trainPassed) / float64(trainTotal)
	he := 100 * float64(heldPassed) / float64(heldTotal)
	return tr - he
}
