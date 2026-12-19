package adapters

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/adarsh-kishore786/kintsugi/tools/cli"
	"github.com/adarsh-kishore786/kintsugi/tools/orchestrate"
	"github.com/adarsh-kishore786/kintsugi/tools/verify"
)

type runOutput struct {
	verify.Verdict
	Truncated bool `json:"truncated"`
}

func Run(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "verify run")
	var schedulePath, outPath string
	var failOnViolation, jsonOut bool
	fs.StringVar(&schedulePath, "schedule", "", "schedule file or id")
	fs.StringVar(&outPath, "out", "", "write trace JSONL to file")
	fs.BoolVar(&failOnViolation, "fail-on-violation", false, "exit 1 when the verdict fails")
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if err := cli.RequireFlag("schedule", schedulePath); err != nil {
		return cli.WriteError(ctx, err)
	}

	schedule, err := loadScheduleArg(schedulePath)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if outPath != "" {
		if _, statErr := os.Lstat(outPath); statErr == nil {
			return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: fmt.Sprintf("refusing to overwrite existing file %s", outPath)})
		} else if !os.IsNotExist(statErr) {
			return cli.WriteError(ctx, statErr)
		}
	}
	start := time.Now()
	res, err := verify.Run(schedule)
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if _, err := orchestrate.RecordRun(".", schedule, res, start, time.Since(start).Milliseconds()); err != nil {
		return cli.WriteError(ctx, err)
	}
	if outPath != "" {
		data, err := res.Trace.JSONL()
		if err != nil {
			return cli.WriteError(ctx, err)
		}
		if err := writeCreateOnly(outPath, data); err != nil {
			return cli.WriteError(ctx, err)
		}
	}

	out := runOutput{Verdict: res.Verdict, Truncated: res.Truncated}
	if jsonOut {
		if err := cli.WriteJSON(ctx, out); err != nil {
			return cli.WriteError(ctx, err)
		}
	} else {
		fmt.Fprintln(ctx.Stdout, formatVerdict(out.Verdict, out.Truncated))
	}

	if failOnViolation && !res.Verdict.Pass {
		return 1
	}
	return 0
}

// writeCreateOnly writes data to path with O_EXCL. Existing files are
// never overwritten (the spec treats traces as create-only artifacts).
func writeCreateOnly(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return &cli.ExitError{Code: 2, Msg: fmt.Sprintf("refusing to overwrite existing file %s", path)}
		}
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func formatVerdict(v verify.Verdict, truncated bool) string {
	if v.Pass {
		if truncated {
			return "PASS (truncated)"
		}
		return "PASS"
	}
	s := fmt.Sprintf("FAIL invariant=%s op=%d trace_line=%d: %s", v.Invariant, v.Op, v.TraceLine, v.Detail)
	if truncated {
		s += " (truncated)"
	}
	return s
}
