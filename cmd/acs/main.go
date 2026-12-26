// Command acs is the CLI of the Agent Coordination System.
//
// ACS coordinates standalone agent sessions and humans that work on one
// project. A profile gives the workflow. An append-only event log in the
// project root records each change, and acs renders the log into BOARD.md.
//
// Usage:
//
//	acs [-C DIR] <command> [flags] [arguments]
//
// The project root is the directory that contains acs.yaml.
// The -C flag or the ACS_BOARD variable gives the project root.
// If the two are not set, a harness session uses the board that the
// session index names for it. Else acs examines the current directory and
// its parents.
//
// The ACS_AGENT variable names the actor. An agent sets it to its agent type.
// A human keeps it empty. This is permitted only in a shell that no
// registered harness started.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ditrytus/acs/internal/board"
	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the default harness
	"github.com/ditrytus/acs/internal/profile"
)

type command struct {
	name    string
	args    string
	summary string
	run     func(root string, args []string) error
}

var commands []command

func init() {
	commands = []command{
		{"init", "--name N --prefix P --profile REF [--workdir DIR] [--knowledge DIR] [--worktrees DIR] [--checkpoint push|local|off] [--live]", "Make a directory a project root, and, with --profile, a project profile that extends it", runInit},
		{"create", "--title T [--type T] [--id ID] [--blocked-by IDS] [--after IDS] [--stacked-on ID] [--body TEXT] [--priority N] [--label NAME=VALUE]", "Record a new task", runCreate},
		{"edit", "ID [--title T] [--body B | --body-file F] [--blocked-by IDS | --add-blocker ID | --remove-blocker ID] [--after IDS | --add-after ID | --remove-after ID] [--stacked-on ID | --unstack] [--priority N] [--label NAME=VALUE] [--unlabel NAME]", "Change the title, the body, the blockers, the base task, the priority or the labels of a task", runEdit},
		{"list", "[-o|--output table|yaml|json|csv|mermaid] [--full] [--all] [--stale] [--where KEY=VALUE] [--status V] [--owner V] [--type V] [--label NAME=VALUE]", "Show all the tasks and their statuses", runList},
		{"limits", "[-o|--output table|json]", "Show how full each limit of the profile is: the named limits, then the limits of the agent types", runLimits},
		{"show", "[ID] [-o|--output text|yaml|json] [--history-full] [--sections LIST] [--color auto|always|never]", "Show one task and the transitions that you can do", runShow},
		{"prompt", "ID | --role TYPE [--status S] [--task ID] | --diff | --ack", "Print the composed prompt of a task's owner, or of a role", runPrompt},
		{"spawn", "ID [--cwd DIR] [--permission-mode MODE] [--force-new]", "Start, or reuse, the session that owns a task's current status", runSpawn},
		{"start", "TYPE [--permission-mode MODE] [--force-new]", "Start the coordinator, or another project-scope agent type, from the composed prompt (a human only)", runStart},
		{"up", "[--dry-run] [--all] [--no-dashboard] [--no-otel] [--no-relay]", "After a restart, bring back the project's sessions and the session that owns each task now (--all: every session that acs did not close), the dashboard, the relay and, when an OTLP endpoint is set, the trace exporter (a human only)", runUp},
		{"dashboard", "[--url] [--port N] [--open] [--no-reexec]", "Serve the project as a web page and a JSON API, for the human only; --url prints its address and starts nothing", runDashboard},
		{"otel", "[--once] [--replay] [--logs]", "Export every task as an OpenTelemetry trace, derived from the log, to an OTLP/HTTP endpoint", runOtel},
		{"move", "ID STATUS [--note TEXT] [--force]", "Move a task to a different status", runMove},
		{"ask", "ID [--blocked-by OTHER-ID] [--file F] [TEXT]", "Ask a question on a task, or wait for another task", runAsk},
		{"answer", profile.AnswerUsage(true), "Answer the question of a task, or return the task from its wait", runAnswer},
		{"note", "ID [--file F] TEXT", "Record a progress note on a task", runNote},
		{"item", "open ID TYPE [--arg NAME=VALUE] [--hold] [--file F] [TEXT] | close ID ITEM OUTCOME [--file F] [NOTE] | list [ID] | help [TYPE]", "Open, close and list the items of tasks, and show the types of items of the profile", runItem},
		{"link", "ID KIND URL", "Record an outside reference of a task, for example its pull request", runLink},
		{"approve", "ID [--note TEXT]", "Record an approval on a task", runApprove},
		{"render", "", "Write BOARD.md from the log", runRender},
		{"checkpoint", "[--push=false] [--push-only]", "Commit the log to its git ref and push the ref", runCheckpoint},
		{"restore", "", "Get the log from the remote checkpoint ref", runRestore},
		{"log", "[-n N] [--since TIME] [--until TIME]", "Show the most recent events, or a time window", runLog},
		{"wait", "[--after SEQ] [--timeout DURATION] [--poll DURATION] [--settle DURATION] [--every-event] [--full] | --cursor | --reset-cursor[=SEQ]", "Block until a different actor's event, then print it", runWait},
		{"poll", "[--last]", "Run each task's triggers once, and move a task whose probe fired; --last prints the record of the last pass", runPoll},
		{"relay", "", "Run the triggers of the board at an interval, with no agent, until stopped; one relay for each board", runRelay},
		{"workflow", "[TASK-TYPE...]", "Show a workflow as a Mermaid state diagram", runWorkflow},
		{"check", "[FILE | DIR...] | --event SEQ", "Validate a profile file, or a project's log against its profile, one or several projects at once, the scripts that the profile and acs.yaml name, and the acs move commands that the prose names; --event prints one event whole, even if the fold refuses it", runCheck},
		{"profile", "migrate FILE | show [--merged] [--origin]", "Rewrite a profile's deprecated transitions list, or show it merged over its extends chain", runProfile},
		{"repair", "", "Remove a partial last line from the log", runRepair},
		{"whoami", "", "Show the actor that acs sees", runWhoami},
		{"hook", "EVENT", "Record a harness hook event on the current task, for the hook dispatcher", runHook},
		{"hooks", "install|status|uninstall [--dir DIR]", "Install, inspect or remove the harness hook drop-ins", runHooks},
		{"version", "", "Print the version of this acs binary", runVersion},
		{"adopt", "[VERSION]", "Record the version of acs this project adopts, default the running binary's own", runAdopt},
	}
}

func main() {
	code := run(os.Args[1:])
	endBySignal()
	os.Exit(code)
}

// endBySignal ends the process by the signal that stopped a command of the
// profile, if one did. An exit code would tell a shell that acs handled the
// signal, and a loop of the shell would go on.
func endBySignal() {
	sig, ok := board.StoppedBy().(syscall.Signal)
	if !ok {
		return
	}
	signal.Reset(sig)
	if syscall.Kill(os.Getpid(), sig) == nil {
		// The delivery is not immediate.
		time.Sleep(time.Second)
	}
}

// run implements the top-level argument handling that main itself would
// otherwise do: the optional leading "-C DIR", "-h"/"--help"/"help", and
// dispatch to runCommand. It returns the process exit code, pulled out of
// main so a test can call it without os.Exit ending the test binary.
//
// "-C" with no directory after it, or an empty one, exits 2 before any
// board is opened: dir must never fall back to ACS_BOARD or the current
// directory just because the flag's own value was empty.
func run(args []string) int {
	dir := ""
	if len(args) > 0 && args[0] == "-C" {
		if len(args) < 2 || args[1] == "" {
			fmt.Fprintln(os.Stderr, "acs: -C needs a directory")
			return 2
		}
		dir, args = args[1], args[2:]
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(dir)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	return runCommand(dir, args)
}

// longRunning names the commands that read the log and the profile again
// each time they need them: they run for a long time.
var longRunning = map[string]bool{"dashboard": true, "relay": true, "wait": true}

// versionNoticeExcluded names the commands [runCommand] never prints the
// version notice after, because they already tell the caller what it would
// say.
var versionNoticeExcluded = map[string]bool{"adopt": true}

// runCommand finds the command named args[0], runs it with args[1:], and
// returns the process exit code: main's own body, pulled out of main so a
// test can call it without os.Exit ending the test binary. Past the
// command's own error, it prints this session's stale-prompt notice and
// its version notice, if either is due, for the project that the command
// loaded: a command that loaded none prints none. A notice never goes to
// stdout and never changes the exit code. After `acs hook` it prints no
// notice: the harness does not give a hook's stderr to the
// session, and the session waits while the hook runs.
func runCommand(dir string, args []string) int {
	for _, c := range commands {
		if c.name == args[0] {
			return execute(c, dir, args[1:])
		}
	}
	c, found, err := profileCommand(dir, args[0])
	reason := ""
	switch {
	case found:
		return execute(c, dir, args[1:])
	case errors.As(err, new(errNoBoard)):
		reason = ": " + err.Error()
	case err != nil:
		fmt.Fprintf(os.Stderr, "acs %s: %v\n", args[0], err)
		return 1
	}
	fmt.Fprintf(os.Stderr, "acs: the command %q is not known%s\n\n", args[0], reason)
	usage(dir)
	return 2
}

// execute runs the command c, prints its error and the notices that are due,
// and returns the process exit code.
func execute(c command, dir string, args []string) int {
	commandProject.loaded, commandProject.root, commandProject.keepsState = nil, "", !longRunning[c.name]
	defer func() { commandProject.loaded, commandProject.root, commandProject.keepsState = nil, "", false }()
	err := c.run(dir, args)
	// The process must not end before the commands that a signal stopped.
	board.AwaitStopped()
	code, message := exitCode(err)
	if message {
		fmt.Fprintf(os.Stderr, "acs %s: %v\n", c.name, err)
	}
	if c.name != "hook" {
		before := board.EventAsks()
		printStalePromptNotice()
		if !versionNoticeExcluded[c.name] {
			printVersionNotice()
		}
		if p := commandProject.loaded; p != nil {
			p.TraceReaderAsks(before)
			p.TraceCommandReads(c.name)
		}
	}
	return code
}

// printStalePromptNotice prints, to stderr only, the one-line notice
// [board.Project.CheckStalePrompt] gives when this session's own prompt
// changed since it started and the notice is due now. It never fails or
// changes the command that just ran: when the command loaded no project, or
// the check itself fails, it prints nothing.
func printStalePromptNotice() {
	p, err := noticeProject()
	if err != nil {
		return
	}
	notice := p.CheckStalePrompt(os.Getenv, p.Log.Now())
	if notice.Message != "" {
		fmt.Fprintln(os.Stderr, notice.Message)
	}
}

// printVersionNotice prints, to stderr only, the one-line notice
// [board.Project.CheckVersion] gives the first time an agent session's own
// command sees the running binary's version differ from the version this
// project adopted. It never fails or changes the command that just ran:
// when the command loaded no project, it prints nothing.
func printVersionNotice() {
	p, err := noticeProject()
	if err != nil {
		return
	}
	notice := p.CheckVersion(os.Getenv)
	if notice.Message != "" {
		fmt.Fprintln(os.Stderr, notice.Message)
	}
}

// noticeProject returns the project that the command loaded. A command that
// loaded none, such as `acs version` or `acs init`, gets no notice, so it
// never reads the session index. A long-running command loads the project
// again, from the root that it used.
func noticeProject() (*board.Project, error) {
	if p := commandProject.loaded; p != nil {
		return p, nil
	}
	if commandProject.root == "" {
		return nil, errors.New("the command loaded no project")
	}
	return board.Load(commandProject.root)
}

// exitCode returns the process exit code for the error that a command
// returns, and whether main must print it. A timed-out acs wait is not a
// failure: runWait already printed its outcome, so main prints nothing.
func exitCode(err error) (code int, message bool) {
	switch {
	case err == nil:
		return 0, false
	case errors.Is(err, errWaitTimeout):
		return 3, false
	case isUsageError(err):
		return 2, true
	default:
		return 1, true
	}
}

// usage prints the commands of the engine, then those of the profile of the
// board that dir selects.
func usage(dir string) {
	fmt.Fprintln(os.Stderr, "Usage: acs [-C DIR] <command> [flags] [arguments]")
	fmt.Fprintln(os.Stderr, "\nCommands:")
	writeCommands(os.Stderr, commands)
	writeProfileCommands(os.Stderr, dir)
	fmt.Fprintln(os.Stderr, "\nEnvironment:")
	fmt.Fprintln(os.Stderr, "  ACS_BOARD  the project root, if -C is not given; a harness session with no ACS_BOARD uses its session index")
	fmt.Fprintln(os.Stderr, "  ACS_AGENT  your agent type; a human keeps it empty, but not in a harness session")
}

// writeCommands writes the lines of the command list.
func writeCommands(w io.Writer, list []command) {
	for _, c := range list {
		fmt.Fprintf(w, "  %-10s %s\n", c.name, c.summary)
		if c.args != "" {
			fmt.Fprintf(w, "  %-10s   acs %s %s\n", "", c.name, c.args)
		}
	}
}

// parse parses flags that can come before or after the positional arguments.
// All the words after "--" are positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	if i := slices.Index(args, "--"); i >= 0 {
		args, rest = args[:i], args[i+1:]
	}
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return append(pos, rest...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// parseNone parses flags and refuses positional arguments.
func parseNone(fs *flag.FlagSet, args []string) error {
	pos, err := parse(fs, args)
	if err == nil && len(pos) > 0 {
		err = fmt.Errorf("the argument %q is not expected", pos[0])
	}
	return err
}

// synopsis returns the usage of the command name, as the command list gives it.
func synopsis(name string) string {
	for _, c := range commands {
		if c.name == name {
			return strings.TrimSpace("acs " + name + " " + c.args)
		}
	}
	return "acs " + name
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("acs "+name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func splitList(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func exactly(n int, pos []string, what string) error {
	if len(pos) != n {
		return errors.New("usage: " + what)
	}
	return nil
}
