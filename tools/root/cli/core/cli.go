package core

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
)

// Context carries the streams for one CLI run.
type Context struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// ExitError carries an explicit process exit code and message.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

// Handler executes one subcommand against the shared CLI context.
type Handler func(*Context, []string) int

// Command is one node in the explicit CLI command tree. A leaf has Run;
// a group has Children.
type Command struct {
	Name     string
	Summary  string
	Run      Handler
	Children []Command
}

// Run dispatches args against the explicit command tree using ctx.
func Run(ctx *Context, commands []Command, args []string) int {
	if len(args) == 0 {
		printUsage(ctx.Stderr, commands)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage(ctx.Stdout, commands)
		return 0
	}
	cmd, ok := findCommand(commands, args[0])
	if !ok {
		fmt.Fprintf(ctx.Stderr, "kintsugi: unknown command %q\n", args[0])
		printUsage(ctx.Stderr, commands)
		return 2
	}
	return runCommand(ctx, cmd, args[1:])
}

func runCommand(ctx *Context, cmd Command, args []string) int {
	if len(cmd.Children) == 0 {
		if cmd.Run == nil {
			fmt.Fprintf(ctx.Stderr, "kintsugi %s: command has no handler\n", cmd.Name)
			return 2
		}
		return cmd.Run(ctx, args)
	}
	if len(args) == 0 {
		printGroupUsage(ctx.Stderr, cmd)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printGroupUsage(ctx.Stdout, cmd)
		return 0
	}
	sub, ok := findCommand(cmd.Children, args[0])
	if !ok {
		fmt.Fprintf(ctx.Stderr, "kintsugi %s: unknown subcommand %q\n", cmd.Name, args[0])
		printGroupUsage(ctx.Stderr, cmd)
		return 2
	}
	return runCommand(ctx, sub, args[1:])
}

func findCommand(commands []Command, name string) (Command, bool) {
	for _, c := range commands {
		if c.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

func printUsage(w io.Writer, commands []Command) {
	fmt.Fprintln(w, "usage: kintsugi <command> [flags]")
	fmt.Fprintln(w, "       kintsugi <group> <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	sorted := append([]Command(nil), commands...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, c := range sorted {
		fmt.Fprintf(w, "  %-11s %s\n", c.Name, c.Summary)
	}
}

func printGroupUsage(w io.Writer, group Command) {
	fmt.Fprintf(w, "usage: kintsugi %s <command> [flags]\n", group.Name)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%s commands:\n", group.Name)
	sorted := append([]Command(nil), group.Children...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, c := range sorted {
		fmt.Fprintf(w, "  %-11s %s\n", c.Name, c.Summary)
	}
}

// NewFlagSet returns a flag set for one subcommand wired to stderr.
func NewFlagSet(ctx *Context, name string) *flag.FlagSet {
	fs := flag.NewFlagSet("kintsugi "+name, flag.ContinueOnError)
	fs.SetOutput(ctx.Stderr)
	return fs
}

// ParseFlags parses args and rejects unexpected positional arguments.
func ParseFlags(ctx *Context, fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// The flag package already printed usage; -h is not a tool error.
			return &ExitError{Code: 0}
		}
		return &ExitError{Code: 2, Msg: err.Error()}
	}
	if fs.NArg() > 0 {
		return &ExitError{Code: 2, Msg: fmt.Sprintf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))}
	}
	return nil
}

// RequireFlag rejects a missing required flag with a tool error.
func RequireFlag(name, value string) error {
	if value == "" {
		return &ExitError{Code: 2, Msg: fmt.Sprintf("missing required flag --%s", name)}
	}
	return nil
}

// NotImplemented is the uniform error for unwired command backends.
func NotImplemented(name string) error {
	return &ExitError{Code: 2, Msg: fmt.Sprintf("kintsugi %s: not implemented", name)}
}

// exitCode converts an error into the uniform CLI exit code: 2 for tool
// errors unless an explicit ExitError carries another code.
func exitCode(err error) int {
	var ee *ExitError
	if errors.As(err, &ee) {
		return ee.Code
	}
	return 2
}

// WriteError reports err on stderr and returns its exit code.
func WriteError(ctx *Context, err error) int {
	var ee *ExitError
	if errors.As(err, &ee) && ee.Code == 0 && ee.Msg == "" {
		return 0 // clean early exit (e.g. -h); nothing to report
	}
	fmt.Fprintln(ctx.Stderr, err.Error())
	return exitCode(err)
}

// WriteJSON writes v as indented JSON to stdout.
func WriteJSON(ctx *Context, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(ctx.Stdout, "%s\n", b)
	return err
}

// Finish renders a result. JSON mode emits the result as JSON; human mode
// falls back to its default formatting.
func Finish(ctx *Context, jsonOut bool, result any, err error) int {
	if err != nil {
		return WriteError(ctx, err)
	}
	if result == nil {
		return 0
	}
	if jsonOut {
		if err := WriteJSON(ctx, result); err != nil {
			return WriteError(ctx, err)
		}
		return 0
	}
	if _, err := fmt.Fprintln(ctx.Stdout, result); err != nil {
		return WriteError(ctx, err)
	}
	return 0
}
