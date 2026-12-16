package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
)

// Context carries the streams and backend dependencies for one CLI run.
type Context struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
	Deps   Deps
}

// ExitError carries an explicit process exit code and message.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

// Handler executes one subcommand against the shared CLI context.
type Handler func(*Context, []string) int

type command struct {
	name    string
	summary string
	run     Handler
}

var registry = map[string]command{}

// Register adds a subcommand to the dispatch table. Command packages
// call this from init(); duplicate names are a programming error.
func Register(name, summary string, run Handler) {
	if name == "" || summary == "" || run == nil {
		panic(fmt.Sprintf("cli.Register(%q): name, summary and handler are required", name))
	}
	if _, dup := registry[name]; dup {
		panic(fmt.Sprintf("cli.Register(%q): duplicate command", name))
	}
	registry[name] = command{name: name, summary: summary, run: run}
}

// Main runs the CLI with the default dependency set.
func Main(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx := &Context{
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
		Deps:   DefaultDeps(),
	}
	return Run(ctx, args)
}

// Run dispatches args against the registered commands using ctx.
func Run(ctx *Context, args []string) int {
	if len(args) == 0 {
		printUsage(ctx.Stderr)
		return 2
	}
	switch args[0] {
	case "-h", "--help", "help":
		printUsage(ctx.Stdout)
		return 0
	}

	cmd, ok := registry[args[0]]
	if !ok {
		fmt.Fprintf(ctx.Stderr, "kintsugi: unknown command %q\n", args[0])
		printUsage(ctx.Stderr)
		return 2
	}
	return cmd.run(ctx, args[1:])
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: kintsugi <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "commands:")
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "  %-9s %s\n", name, registry[name].summary)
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

// Finish renders a dependency result. JSON mode emits the result as JSON;
// human mode falls back to its default formatting.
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
