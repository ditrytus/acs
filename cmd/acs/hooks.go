package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
)

// runHook implements `acs hook EVENT`. It never prints anything on stderr,
// and it never fails the process that runs it: whatever [board.Hook]
// returns as an error goes to the hook log instead, and runHook always
// returns nil. A hook must never stop or slow the session that runs it.
//
// The one exception to printing nothing is [board.Hook]'s own output: a
// watching session's Stop hook that gets refused writes bytes to its own
// standard output so the harness reads them as its refusal, the one case
// d14 carves out of "a hook prints nothing".
func runHook(dir string, args []string) error {
	kindArg := ""
	if len(args) > 0 {
		kindArg = args[0]
	}
	stdin, _ := io.ReadAll(os.Stdin)
	output, err := doHook(dir, kindArg, stdin)
	if err != nil {
		logHookError(kindArg, err)
	}
	if len(output) > 0 {
		_, _ = os.Stdout.Write(output)
	}
	return nil
}

// doHook does the work that [runHook] must never let escape as an error to
// the caller's stderr: it validates the event name, then calls [board.Hook]
// with the environment that -C dir, if given, overrides ACS_BOARD in.
func doHook(dir, kindArg string, stdin []byte) ([]byte, error) {
	kind, err := parseHookKind(kindArg)
	if err != nil {
		return nil, err
	}
	getenv := os.Getenv
	if dir != "" {
		getenv = func(k string) string {
			if k == "ACS_BOARD" {
				return dir
			}
			return os.Getenv(k)
		}
	}
	return board.Hook(getenv, kind, stdin)
}

func parseHookKind(s string) (harness.HookKind, error) {
	for _, k := range harness.HookKinds() {
		if string(k) == s {
			return k, nil
		}
	}
	return "", fmt.Errorf("%q is not a known hook event (known: %s)", s, strings.Join(hookKindNames(), ", "))
}

func hookKindNames() []string {
	kinds := harness.HookKinds()
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = string(k)
	}
	return names
}

// hookLogPath returns ~/.cache/acs/hook.log, where a hook's errors go
// because it must never print anything itself.
func hookLogPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "acs", "hook.log"), nil
}

// logHookError appends one line to the hook log. It has nowhere left to
// report its own failure, so it gives up quietly if even that does not
// work: a hook must never fail the session that runs it regardless.
func logHookError(kind string, err error) {
	path, perr := hookLogPath()
	if perr != nil {
		return
	}
	if mkErr := os.MkdirAll(filepath.Dir(path), 0o755); mkErr != nil {
		return
	}
	f, operr := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if operr != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s: %v\n", time.Now().UTC().Format(time.RFC3339), kind, err)
}

// runHooks implements `acs hooks install|status|uninstall [--dir DIR]`.
func runHooks(dir string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: acs hooks install|status|uninstall [--dir DIR]")
	}
	sub, rest := args[0], args[1:]
	h, err := harness.Get("")
	if err != nil {
		return err
	}
	fs := newFlags("hooks " + sub)
	dirFlag := fs.String("dir", "", "the hook dispatcher's drop-in directory (default: the harness's own)")
	pos, err := parse(fs, rest)
	if err != nil {
		return err
	}
	if err := exactly(0, pos, "acs hooks "+sub+" [--dir DIR]"); err != nil {
		return err
	}
	hooksDir, err := resolveHooksDir(h, *dirFlag)
	if err != nil {
		return err
	}
	root := projectRootOrEmpty(dir)

	var states []board.HookScriptState
	switch sub {
	case "install":
		states, err = board.InstallHooks(h, hooksDir, root)
	case "status":
		states, err = board.ScanHooks(h, hooksDir, root)
	case "uninstall":
		states, err = board.UninstallHooks(h, hooksDir, root)
	default:
		return fmt.Errorf("acs hooks: %q is not a known sub-command (known: install, status, uninstall)", sub)
	}
	if err != nil {
		return err
	}
	printHookStates(hooksDir, root, states)
	if sub == "install" {
		if _, err := h.RefuseToolCall(""); errors.Is(err, harness.ErrToolRefusalNotSupported) {
			fmt.Printf("%s cannot refuse a tool call: forbidden_commands has no effect on its sessions\n", h.Name())
		}
	}
	return nil
}

func resolveHooksDir(h harness.Harness, flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	return h.DefaultHookDir()
}

// projectRootOrEmpty returns the project root that dir or ACS_BOARD names,
// or "" if there is none: a project root is optional for `acs hooks`, which
// links a project's own hooks only when one is available.
func projectRootOrEmpty(dir string) string {
	root, err := board.FindRoot(dir, os.Getenv)
	if err != nil {
		return ""
	}
	return root
}

func printHookStates(dir, root string, states []board.HookScriptState) {
	fmt.Printf("hook directory %s\n", dir)
	if root == "" {
		fmt.Println("no project root; project hook links are skipped")
	} else {
		fmt.Printf("project root %s\n", root)
	}
	for _, s := range states {
		fmt.Printf("  %s.d/%s: %s\n", s.EventDir, filepath.Base(s.Path), s.State)
		for _, l := range s.Links {
			fmt.Printf("    %s.d/%s -> %s: %s\n", s.EventDir, l.Name, l.Target, l.State)
		}
	}
}
