package cmd

import (
	"context"
	"fmt"
	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/internal/cli"
	"io"
	"strings"

	"github.com/adarsh-kishore786/kintsugi/cmd/kintsugi/commands/bounds"
)

func cmdBounds(ctx *cli.Context, args []string) int {
	fs := cli.NewFlagSet(ctx, "bounds")
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "machine-readable output")
	if err := cli.ParseFlags(ctx, fs, args); err != nil {
		return cli.WriteError(ctx, err)
	}
	if ctx.Deps.Bounds == nil {
		return cli.WriteError(ctx, &cli.ExitError{Code: 2, Msg: "kintsugi bounds: not implemented"})
	}
	b, err := ctx.Deps.Bounds(context.Background())
	if err != nil {
		return cli.WriteError(ctx, err)
	}
	if jsonOut {
		if err := cli.WriteJSON(ctx, b); err != nil {
			return cli.WriteError(ctx, err)
		}
		return 0
	}
	if err := renderBounds(ctx.Stdout, b); err != nil {
		return cli.WriteError(ctx, err)
	}
	return 0
}

// renderBounds writes the human-readable view of the limits set.
// Deterministic by construction: no maps, no timestamps.
func renderBounds(w io.Writer, b bounds.Bounds) error {
	var sb strings.Builder
	fmt.Fprintf(&sb, "kintsugi bounds %s (fingerprint %s)\n", b.Version, b.FingerprintVersion)
	fmt.Fprintf(&sb, "\ncluster:\n")
	fmt.Fprintf(&sb, "  nodes               %d\n", b.Cluster.Nodes)
	fmt.Fprintf(&sb, "  op kinds            %s\n", strings.Join(b.Cluster.OpKinds, ", "))
	fmt.Fprintf(&sb, "  fault kinds         %s\n", strings.Join(b.Cluster.FaultKinds, ", "))
	fmt.Fprintf(&sb, "  client id           %d..%d\n", b.Cluster.ClientID.Min, b.Cluster.ClientID.Max)
	fmt.Fprintf(&sb, "  key length          %d..%d\n", b.Cluster.KeyLen.Min, b.Cluster.KeyLen.Max)
	fmt.Fprintf(&sb, "  value length        %d..%d\n", b.Cluster.ValueLen.Min, b.Cluster.ValueLen.Max)
	fmt.Fprintf(&sb, "\nschedule:\n")
	fmt.Fprintf(&sb, "  events              %d..%d\n", b.Schedule.MinEvents, b.Schedule.MaxEvents)
	fmt.Fprintf(&sb, "  min ops             %d\n", b.Schedule.MinOps)
	fmt.Fprintf(&sb, "  ticks               %d..%d\n", b.Schedule.TickMin, b.Schedule.TickMax)
	fmt.Fprintf(&sb, "  min clean window    %d ticks\n", b.Schedule.MinCleanWindowTicks)
	fmt.Fprintf(&sb, "\nadmission:\n")
	fmt.Fprintf(&sb, "  max per generation  %d (quota counts %s)\n", b.Admission.MaxAdmissionsPerGeneration, b.Admission.QuotaCounts)
	fmt.Fprintf(&sb, "  max suite size      %d\n", b.Admission.MaxSuiteSize)
	fmt.Fprintf(&sb, "\nfeedback:\n")
	fmt.Fprintf(&sb, "  max new atoms       %d\n", b.Feedback.MaxNewAtoms)
	_, err := io.WriteString(w, sb.String())
	return err
}
