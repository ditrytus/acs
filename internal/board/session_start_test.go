package board

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
	_ "github.com/ditrytus/acs/internal/harness/claudecode"
)

// sessionStartStdin builds a SessionStart hook's own JSON, with source as
// its own "source" field, the same shape [claudecode]'s real capture has
// (testdata/session-start-{resume,compact}.json).
func sessionStartStdin(sessionID, source string) []byte {
	return fmt.Appendf(nil, `{"session_id":%q,"cwd":"/work/dir","hook_event_name":"SessionStart","source":%q}`, sessionID, source)
}

// TestSessionStartPrintsNothingForANewSession proves acceptance criterion 2:
// a fresh start (source "startup") records the ordinary session.started
// event, like any other hook, and prints nothing.
func TestSessionStartPrintsNothingForANewSession(t *testing.T) {
	t.Parallel()
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_TASK": res.Plan.Env["ACS_TASK"], "ACS_AGENT": "developer",
		"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-new-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-new-1", "startup"))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("output = %q, want nothing for a fresh start", out)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(res.Plan.Env["ACS_TASK"])
	if err != nil {
		t.Fatal(err)
	}
	last := task.Events[len(task.Events)-1]
	if last.ShortType() != TypeSessionStarted {
		t.Errorf("last event = %s, want session.started recorded regardless", last.ShortType())
	}
}

// TestSessionStartAfterCompactionPrintsTheDiff proves acceptance criterion
// 2: a compacted start, with the prompt changed since the session's own
// reference, prints the headline and the diff, and, for a task session,
// the board-is-the-truth line.
func TestSessionStartAfterCompactionPrintsTheDiff(t *testing.T) {
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	taskID := res.Plan.Env["ACS_TASK"]
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_TASK": taskID, "ACS_AGENT": "developer",
		"ACS_PROMPT_FILE":        res.Plan.Env["ACS_PROMPT_FILE"],
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-compact-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-compact-1", "compact"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "Your context was compacted.") {
		t.Errorf("output = %q, want the compacted headline", text)
	}
	if !strings.Contains(text, "in-progress (delivery)") || !strings.Contains(text, "-note v1") || !strings.Contains(text, "+note v2, changed") {
		t.Errorf("output = %q, want the same diff acs prompt --diff gives", text)
	}
	if !strings.Contains(text, "Run acs show "+taskID) {
		t.Errorf("output = %q, want the board-is-the-truth line for a task session", text)
	}
}

// TestSessionStartWithACurrentPromptSaysSo proves acceptance criterion 2's
// other case: a resumed start with nothing changed says the prompt is
// current, instead of an empty diff.
func TestSessionStartWithACurrentPromptSaysSo(t *testing.T) {
	t.Parallel()
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	taskID := res.Plan.Env["ACS_TASK"]

	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_TASK": taskID, "ACS_AGENT": "developer",
		"ACS_PROMPT_FILE":        res.Plan.Env["ACS_PROMPT_FILE"],
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-resume-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-resume-1", "resume"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "Your session resumed.") {
		t.Errorf("output = %q, want the resumed headline", text)
	}
	if !strings.Contains(text, "Your prompt is current.") {
		t.Errorf("output = %q, want the current-prompt line", text)
	}
}

// TestSessionStartClearedGetsItsOwnHeadline proves the architect's own scope
// decision on ACS-68: a cleared session gets the same block as a compacted
// one, with its own first line.
func TestSessionStartClearedGetsItsOwnHeadline(t *testing.T) {
	t.Parallel()
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_TASK": res.Plan.Env["ACS_TASK"], "ACS_AGENT": "developer",
		"ACS_PROMPT_FILE":        res.Plan.Env["ACS_PROMPT_FILE"],
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-clear-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-clear-1", "clear"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "Your context was cleared.") {
		t.Errorf("output = %q, want the cleared headline", out)
	}
}

// TestSessionStartForAWatchingSessionIncludesWaitStatus proves acceptance
// criterion 2: a watching agent type (examples/personal's own coordinator)
// gets its wait status in the block, whether or not a wait is currently
// armed; and, for a project session (no ACS_TASK), no board-is-the-truth
// line.
func TestSessionStartForAWatchingSessionIncludesWaitStatus(t *testing.T) {
	t.Parallel()
	p := personal(t)
	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_AGENT": "coordinator",
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-coord-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-coord-1", "resume"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "No wait is armed") {
		t.Errorf("output = %q, want the no-wait-armed status with nothing recorded yet", text)
	}
	if strings.Contains(text, "Run acs show") {
		t.Errorf("output = %q, want no board-is-the-truth line for a project session", text)
	}

	stop, err := p.RecordWait(Actor{Name: "coordinator", Session: "s-coord-1"})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	out, err = Hook(env, harness.HookSessionStart, sessionStartStdin("s-coord-1", "compact"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "A wait is already armed") {
		t.Errorf("output = %q, want the already-armed status with a live wait", out)
	}
}

// TestSessionStartFallsBackToChangedPartNamesPastTheLineLimit proves
// acceptance criterion 2's line limit: a diff longer than
// [sessionStartBlockMaxLines] is replaced by the names of the parts that
// changed, and the command to see the diff in full.
func TestSessionStartFallsBackToChangedPartNamesPastTheLineLimit(t *testing.T) {
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	taskID := res.Plan.Env["ACS_TASK"]

	var long strings.Builder
	for i := range sessionStartBlockMaxLines + 50 {
		fmt.Fprintf(&long, "line %d\n", i)
	}
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), long.String())

	env := hookEnv(map[string]string{
		"ACS_BOARD": p.Root, "ACS_TASK": taskID, "ACS_AGENT": "developer",
		"ACS_PROMPT_FILE":        res.Plan.Env["ACS_PROMPT_FILE"],
		"CLAUDECODE":             "1",
		"CLAUDE_CODE_SESSION_ID": "s-huge-1",
	})

	out, err := Hook(env, harness.HookSessionStart, sessionStartStdin("s-huge-1", "compact"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if countLines(text) > sessionStartBlockMaxLines+20 {
		t.Errorf("output has %d lines, want it capped near the limit, not the full diff: %q", countLines(text), text)
	}
	if !strings.Contains(text, "Your prompt changed in: in-progress (delivery)") {
		t.Errorf("output = %q, want the changed part named instead of the full diff", text)
	}
	if !strings.Contains(text, "acs prompt --diff") {
		t.Errorf("output = %q, want the command that still shows the diff in full", text)
	}
	if strings.Contains(text, "+line 0") {
		t.Errorf("output = %q, want the long diff itself left out", text)
	}
}

// TestPromptDiffAndAckWorkForAProjectSession proves the generalization this
// task makes to ACS-61's own mechanism: a project session (no ACS_TASK),
// once it has a prompt reference the way a future `acs start` gives one
// (ACS-62), diffs and acknowledges exactly like a task session does.
func TestPromptDiffAndAckWorkForAProjectSession(t *testing.T) {
	t.Parallel()
	p, dir := stalePromptProject(t)
	writeText(t, filepath.Join(dir, "agents", "coordinator.md"), "coordinator prose\n")
	parts, err := p.ComposePromptParts("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}
	promptFile := filepath.Join(p.Root, PromptDir, "coordinator.md")
	plan := SpawnPlan{
		Agent:          "coordinator",
		Harness:        "claude-code",
		PermissionMode: "auto",
		PromptFile:     promptFile,
		ScriptFile:     filepath.Join(p.Root, PromptDir, "coordinator.sh"),
		PromptText:     joinParts(parts),
		PromptParts:    parts,
		PromptHash:     hashText(joinParts(parts)),
		Message:        "You are the coordinator. Start with: acs show",
		Env:            map[string]string{"ACS_AGENT": "coordinator", "ACS_PROMPT_HASH": hashText(joinParts(parts)), "ACS_PROMPT_FILE": promptFile},
	}
	if err := writeSpawnFiles(p.Root, plan); err != nil {
		t.Fatal(err)
	}
	getenv := envFromPlan(plan)

	if out, err := p.PromptDiff(getenv); err != nil || out != "" {
		t.Fatalf("PromptDiff before any change = %q, %v, want empty", out, err)
	}

	writeText(t, filepath.Join(dir, "agents", "coordinator.md"), "coordinator prose, changed\n")
	nextCommand(p)

	out, err := p.PromptDiff(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "what you are") {
		t.Errorf("PromptDiff = %q, want the changed \"what you are\" part named", out)
	}

	acked, err := p.PromptAck(coordinator, getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !acked {
		t.Fatal("PromptAck reported nothing to acknowledge")
	}
	if out, err := p.PromptDiff(getenv); err != nil || out != "" {
		t.Fatalf("PromptDiff after ack = %q, %v, want empty", out, err)
	}
}
