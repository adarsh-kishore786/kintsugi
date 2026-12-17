package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/adarsh-kishore786/kintsugi/agents/tools"
	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/commands/bounds"
)

// healConfig is everything one bounded-turn heal agent run needs.
type healConfig struct {
	Tools        tools.Tools
	Client       *nexusClient
	ResultsDir   string
	SuiteDir     string
	SuitePaths   []string
	StoreDir     string // the cycle worktree's store/ directory
	Branch       string
	Cycle        int
	Failures     []tools.ScheduleResult
	PrevPassing  map[string]bool
	PrevPassed   int
	Total        int
	Accepted     []acceptedNote
	Failed       []failedNote
	Bounds       bounds.Bounds
	MaxPatches   int
	MaxToolCalls int
	MaxTokens    int
	Temperature  float64
}

type healOutcome struct {
	Accepted      bool
	Patch         *tools.Patch
	Outcome       tools.Outcome
	AcceptedNote  *acceptedNote
	Failed        []failedNote
	PatchAttempts int
	ToolCalls     int
	LastRejection string
	LastDetail    string
}

// runHeal runs the single bounded-turn heal agent for one cycle: one
// context with all failures, function-calling tools, one proposed patch
// per patch attempt, cascade feedback as the next turn.
func runHeal(ctx context.Context, cfg healConfig) (healOutcome, error) {
	outcome := healOutcome{Failed: append([]failedNote(nil), cfg.Failed...)}

	invSet := map[string]bool{}
	for _, f := range cfg.Failures {
		if f.Invariant != "" {
			invSet[f.Invariant] = true
		}
	}
	invList := make([]string, 0, len(invSet))
	for inv := range invSet {
		invList = append(invList, inv)
	}
	sort.Strings(invList)

	messages, err := buildHealInit(healInput{
		StoreDir:   cfg.StoreDir,
		Branch:     cfg.Branch,
		Cycle:      cfg.Cycle,
		Failures:   cfg.Failures,
		Accepted:   cfg.Accepted,
		Failed:     cfg.Failed,
		PrevPassed: cfg.PrevPassed,
		Total:      cfg.Total,
		Bounds:     cfg.Bounds,
	})
	if err != nil {
		return outcome, err
	}

	failingPaths := make([]string, 0, len(cfg.Failures))
	for _, f := range cfg.Failures {
		failingPaths = append(failingPaths, filepath.Join(cfg.SuiteDir, f.Schedule))
	}

	modelCalls := 0
	patchAttempts := 0
	toolCalls := 0
	maxModelCalls := cfg.MaxPatches + cfg.MaxToolCalls + 6

	for patchAttempts < cfg.MaxPatches {
		if modelCalls >= maxModelCalls {
			break
		}
		modelCalls++

		res, err := cfg.Client.Chat(ctx, messages, healToolDefs(), cfg.MaxTokens, cfg.Temperature)
		rec := attemptRecord{
			AttemptID: fmt.Sprintf("heal-g%d-m%d", cfg.Cycle, modelCalls),
			Kind:      "heal",
			Cycle:     cfg.Cycle,
			Branch:    cfg.Branch,
			Turn:      modelCalls,
			Model:     "auto",
			ClassIDs:  invList,
		}
		if err != nil {
			rec.Error = err.Error()
			_ = appendAttempt(cfg.ResultsDir, rec)
			return outcome, fmt.Errorf("heal model call: %w", err)
		}
		rec.ModelServed = res.Model
		rec.PromptTokens = res.PromptTokens
		rec.CompTokens = res.CompletionTokens
		rec.CostUSD = res.CostUSD
		rec.LatencyMs = res.LatencyMs
		rec.LengthRetry = res.LengthRetried

		if len(res.ToolCalls) > 0 {
			var names []string
			for _, tc := range res.ToolCalls {
				names = append(names, tc.Function.Name)
			}
			fmt.Printf("[heal] %s model=%s latency=%.1fs tokens=%d/%d -> tool calls: %s\n",
				rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, rec.PromptTokens, rec.CompTokens, strings.Join(names, ", "))
			messages = append(messages, chatMessage{
				Role: "assistant", Content: res.Content, ToolCalls: res.ToolCalls,
			})
			for _, tc := range res.ToolCalls {
				if toolCalls >= cfg.MaxToolCalls {
					messages = append(messages, chatMessage{
						Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name,
						Content: "tool call budget exhausted; propose a patch",
					})
					continue
				}
				toolCalls++
				start := time.Now()
				result, argsSummary := executeHealTool(cfg.Tools, cfg.StoreDir, cfg.SuitePaths, tc.Function.Name, tc.Function.Arguments)
				ms := time.Since(start).Milliseconds()
				fmt.Printf("[heal]   tool %s %s (%dms)\n", tc.Function.Name, truncate(argsSummary, 80), ms)
				messages = append(messages, chatMessage{
					Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: result,
				})
				_ = appendAttempt(cfg.ResultsDir, attemptRecord{
					AttemptID:  fmt.Sprintf("tool-g%d-%d", cfg.Cycle, toolCalls),
					Kind:       "tool",
					Cycle:      cfg.Cycle,
					Branch:     cfg.Branch,
					Turn:       modelCalls,
					ToolName:   tc.Function.Name,
					ToolArgs:   argsSummary,
					ToolResult: truncate(result, 1200),
					ToolMs:     ms,
				})
			}
			_ = appendAttempt(cfg.ResultsDir, rec)
			continue
		}

		// Patch proposal.
		patchAttempts++
		messages = append(messages, chatMessage{Role: "assistant", Content: res.Content})
		patch, perr := tools.ParsePatch(res.Content)
		if perr != nil {
			rec.Patch = res.Content
			rec.Rejection = "patch_parse"
			rec.Detail = perr.Error()
			rec.SuitePassed = cfg.PrevPassed
			rec.SuiteTotal = cfg.Total
			_ = appendAttempt(cfg.ResultsDir, rec)
			fmt.Printf("[heal] %s model=%s patch parse error: %s\n", rec.AttemptID, rec.ModelServed, perr.Error())
			outcome.LastRejection = rec.Rejection
			outcome.LastDetail = rec.Detail
			outcome.Failed = append(outcome.Failed, failedNote{
				Summary: fmt.Sprintf("unparseable patch (turn %d)", modelCalls),
				Reason:  "patch_parse: " + perr.Error(),
			})
			messages = append(messages, chatMessage{
				Role:    "user",
				Content: fmt.Sprintf("PATCH PARSE ERROR: %s\nReply with edit blocks only (FILE: store/... followed by SEARCH/REPLACE or FULL blocks).", perr.Error()),
			})
			continue
		}

		rec.Patch = res.Content
		rec.DiffHash = patch.Hash()
		rec.ChangedFiles = patch.ChangedFiles()

		out, err := cfg.Tools.Cascade(cfg.StoreDir, cfg.SuitePaths, failingPaths, patch)
		if err != nil {
			rec.Error = err.Error()
			_ = appendAttempt(cfg.ResultsDir, rec)
			return outcome, fmt.Errorf("cascade: %w", err)
		}
		rec.ApplyOK = out.ApplyOK
		rec.CompileOK = out.CompileOK
		rec.ApplyMs = out.ApplyMs
		rec.BuildMs = out.BuildMs
		rec.VerifyMs = out.VerifyMs
		rec.SuitePassed = out.SuitePassed
		rec.SuiteTotal = out.SuiteTotal
		rec.Detail = out.Detail

		regressionOK := true
		rejection := out.RejectionReason
		detail := out.Detail
		if out.CompileOK && len(out.Results) > 0 {
			passSet := map[string]bool{}
			for _, r := range out.Results {
				passSet[r.Schedule] = r.Pass
			}
			for name := range cfg.PrevPassing {
				if !passSet[name] {
					regressionOK = false
					rejection = "regression"
					detail = fmt.Sprintf("previously passing schedule %s now fails", name)
					break
				}
			}
			if regressionOK && out.SuitePassed <= cfg.PrevPassed {
				rejection = "no_improvement"
				detail = fmt.Sprintf("suite still %d/%d passing", out.SuitePassed, out.SuiteTotal)
			}
		}
		accepted := out.ApplyOK && out.CompileOK && regressionOK && rejection == "" && out.SuitePassed > cfg.PrevPassed
		rec.RegressionOK = regressionOK
		rec.Rejection = rejection
		rec.Detail = detail
		rec.Accepted = accepted
		_ = appendAttempt(cfg.ResultsDir, rec)
		if accepted {
			fmt.Printf("[heal] %s model=%s latency=%.1fs patch=%s apply=ok build=ok suite=%d/%d regression=ok -> ACCEPTED\n",
				rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, patch.Hash(), out.SuitePassed, out.SuiteTotal)
		} else {
			fmt.Printf("[heal] %s model=%s latency=%.1fs patch=%s apply=%v build=%v suite=%d/%d regression=%v -> REJECTED (%s: %s)\n",
				rec.AttemptID, rec.ModelServed, float64(rec.LatencyMs)/1000, patch.Hash(), out.ApplyOK, out.CompileOK, out.SuitePassed, out.SuiteTotal, regressionOK, rejection, truncateDetail(detail))
		}

		if accepted {
			outcome.Accepted = true
			outcome.Patch = patch
			outcome.Outcome = out
			outcome.AcceptedNote = &acceptedNote{
				AttemptID: rec.AttemptID,
				Invariant: strings.Join(invList, ","),
				Summary:   fmt.Sprintf("changed %s (patch %s)", strings.Join(patch.ChangedFiles(), ", "), patch.Hash()),
			}
			outcome.PatchAttempts = patchAttempts
			outcome.ToolCalls = toolCalls
			return outcome, nil
		}

		outcome.LastRejection = rejection
		outcome.LastDetail = detail
		outcome.Failed = append(outcome.Failed, failedNote{
			Summary: fmt.Sprintf("patch %s changing %s", patch.Hash(), strings.Join(patch.ChangedFiles(), ",")),
			Reason:  rejection + ": " + detail,
		})
		messages = append(messages, chatMessage{
			Role:    "user",
			Content: formatOutcomeFeedback(out, accepted, rejection, detail, cfg.PrevPassed, cfg.Total),
		})
	}

	outcome.PatchAttempts = patchAttempts
	outcome.ToolCalls = toolCalls
	return outcome, nil
}

// executeHealTool runs one read-only deterministic tool and returns the
// text result plus a compact args summary for the log.
func executeHealTool(tr tools.Tools, storeDir string, suitePaths []string, name, rawArgs string) (result, argsSummary string) {
	argsSummary = truncate(rawArgs, 200)
	var args map[string]any
	_ = json.Unmarshal([]byte(rawArgs), &args)
	if args == nil {
		args = map[string]any{}
	}

	switch name {
	case "replay":
		sched, _ := args["schedule"].(string)
		sched = filepath.Base(sched)
		var path string
		for _, p := range suitePaths {
			if filepath.Base(p) == sched {
				path = p
				break
			}
		}
		if path == "" {
			return fmt.Sprintf("error: unknown schedule %q (available: %s)", sched, strings.Join(baseNames(suitePaths), ", ")), argsSummary
		}
		results, err := tr.RunSuite(storeDir, []string{path})
		if err != nil {
			return "error: " + err.Error(), argsSummary
		}
		if len(results) == 0 {
			return "error: no verdict returned", argsSummary
		}
		raw, _ := json.Marshal(results[0])
		return string(raw), argsSummary

	case "list_verdicts":
		results, err := tr.RunSuite(storeDir, suitePaths)
		if err != nil {
			return "error: " + err.Error(), argsSummary
		}
		var b strings.Builder
		for _, r := range results {
			if r.Pass {
				fmt.Fprintf(&b, "%s: PASS\n", r.Schedule)
			} else {
				fmt.Fprintf(&b, "%s: FAIL %s op=%d trace_line=%d — %s\n", r.Schedule, r.Invariant, r.Op, r.TraceLine, r.Detail)
			}
		}
		return b.String(), argsSummary

	case "read_store_file":
		p, _ := args["path"].(string)
		clean := filepath.Clean(strings.TrimPrefix(p, "./"))
		clean = strings.TrimPrefix(clean, "store/")
		if clean == "" || strings.HasPrefix(clean, "..") || strings.Contains(clean, "/") {
			return fmt.Sprintf("error: invalid store file path %q", p), argsSummary
		}
		raw, err := os.ReadFile(filepath.Join(storeDir, clean))
		if err != nil {
			return "error: " + err.Error(), argsSummary
		}
		return truncate(string(raw), 12000), argsSummary

	default:
		return fmt.Sprintf("error: unknown tool %q (available: replay, list_verdicts, read_store_file)", name), argsSummary
	}
}

func truncateDetail(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

func baseNames(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	return out
}
