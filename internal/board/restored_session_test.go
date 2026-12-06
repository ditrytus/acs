package board

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// restoreProcess makes the process a harness session with a record of agent
// and no ACS_AGENT, as a session that its terminal restored.
func restoreProcess(t *testing.T, p *Project, agent, task string) {
	t.Helper()
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-restored")
	t.Setenv("ACS_AGENT", "")
	if err := p.writeSessionRecord(Actor{Name: agent, Session: "s-restored"}, task); err != nil {
		t.Fatal(err)
	}
}

func TestCheckOfARestoredSessionKnowsTheAgent(t *testing.T) {
	// Not parallel: it sets environment variables of the process.
	p := checkProject(t, `printf 'AGENT=%s\n' "$ACS_AGENT"`)
	task := mustCreate(t, p, "work")
	restoreProcess(t, p, "developer", task.ID)

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if got := checkRanEvent(t, p, task.ID).Output; got != "AGENT=developer" {
		t.Errorf("check output = %q, want the agent of the session's record", got)
	}
}

func TestProbeOfARestoredSessionKnowsTheAgent(t *testing.T) {
	// Not parallel: it sets environment variables of the process.
	dir := t.TempDir()
	writeText(t, filepath.Join(dir, "profile.yaml"), `
profile: probe
task_types: {feature: delivery}
triggers:
  seen: {probe: seen.sh}
workflows:
  delivery:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, on: seen}
`)
	writeText(t, filepath.Join(dir, "seen.sh"), "printf 'AGENT=%s\\n' \"$ACS_AGENT\"\n")
	p := newProject(t, filepath.Join(dir, "profile.yaml"))
	task := mustCreate(t, p, "work")
	restoreProcess(t, p, "coordinator", "")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].Evidence != "AGENT=coordinator" {
		t.Errorf("Poll = %+v, want the move of %s with the evidence AGENT=coordinator", res, task.ID)
	}
}

// restoredEnv returns the variables of a restored session of the spawn res,
// with extra added, and writes the record of the session's agent and task.
func restoredEnv(t *testing.T, p *Project, res SpawnResult, extra ...string) func(string) string {
	t.Helper()
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: "s-restored"}, res.Plan.Env["ACS_TASK"]); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-restored"}
	for _, name := range append([]string{"ACS_PROMPT_FILE", "ACS_PROMPT_HASH"}, extra...) {
		env[name] = res.Plan.Env[name]
	}
	return hookEnv(env)
}

func TestPromptCommandsOfARestoredSessionUseItsRecord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		set  []string
	}{
		{"no ACS_AGENT and no ACS_TASK", nil},
		{"ACS_AGENT only", []string{"ACS_AGENT"}},
		{"ACS_TASK only", []string{"ACS_TASK"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p, dir := stalePromptProject(t)
			res := spawnInProgress(t, p)
			getenv := restoredEnv(t, p, res, c.set...)

			if out, err := p.PromptDiff(getenv); err != nil || out != "" {
				t.Fatalf("PromptDiff before any change = %q, %v, want empty", out, err)
			}
			if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
				t.Fatalf("CheckStalePrompt before any change = %+v, want current", n)
			}

			writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2\n")
			nextCommand(p)

			if n := p.CheckStalePrompt(getenv, time.Now()); n.Message == "" {
				t.Errorf("CheckStalePrompt after a change = %+v, want a notice", n)
			}
			if acked, err := p.PromptAck(developer, getenv); err != nil || !acked {
				t.Fatalf("PromptAck = %v, %v, want an acknowledgement", acked, err)
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			events := s.Tasks[res.Plan.Env["ACS_TASK"]].events
			if last := events[len(events)-1]; last.ShortType() != TypeSessionPromptAcked {
				t.Errorf("last event of the task = %s, want %s", last.ShortType(), TypeSessionPromptAcked)
			}
		})
	}
}

func TestPromptDiffOfARestoredSessionNeedsThePromptFile(t *testing.T) {
	t.Parallel()
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	delete(res.Plan.Env, "ACS_PROMPT_FILE")
	getenv := restoredEnv(t, p, res)

	if _, err := p.PromptDiff(getenv); err == nil || !strings.Contains(err.Error(), "ACS_PROMPT_FILE is not set") {
		t.Errorf("PromptDiff with no ACS_PROMPT_FILE = %v, want an error that names the variable", err)
	}
}

func TestPromptCommandsIgnoreTheRecordOfAnotherAgent(t *testing.T) {
	t.Parallel()
	p, dir := stalePromptProject(t)
	res := spawnInProgress(t, p)
	restored := restoredEnv(t, p, res)
	getenv := func(name string) string {
		if name == "ACS_AGENT" {
			return "coordinator"
		}
		return restored(name)
	}
	writeText(t, filepath.Join(dir, "notes", "in-progress", "developer.md"), "note v2\n")
	nextCommand(p)

	if n := p.CheckStalePrompt(getenv, time.Now()); n.Stale {
		t.Errorf("CheckStalePrompt = %+v, want no task from the record of another agent", n)
	}
}

func TestDetectIdentityTakesTheTaskOfTheRecordOfTheSameAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: "s-agent-only"}, "T-7"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name       string
		env        map[string]string
		wantTask   string
		fromRecord bool
	}{
		{"the same agent and no ACS_TASK", map[string]string{"ACS_AGENT": "developer"}, "T-7", true},
		{"ACS_TASK wins", map[string]string{"ACS_AGENT": "developer", "ACS_TASK": "T-1"}, "T-1", false},
		{"another agent", map[string]string{"ACS_AGENT": "coordinator"}, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.env["CLAUDECODE"], c.env["CLAUDE_CODE_SESSION_ID"] = "1", "s-agent-only"
			id, err := DetectIdentity(p, hookEnv(c.env))
			if err != nil {
				t.Fatal(err)
			}
			if id.Task != c.wantTask || id.TaskFromRecord != c.fromRecord || id.FromRecord {
				t.Errorf("identity = %+v, want task %q, from the record: %v, and an actor from the environment", id, c.wantTask, c.fromRecord)
			}
		})
	}
}

func TestPromptDiffNamesTheAgentWhenTheSessionHasNone(t *testing.T) {
	t.Parallel()
	p, _ := stalePromptProject(t)
	res := spawnInProgress(t, p)
	env := map[string]string{
		"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-no-record",
		"ACS_PROMPT_FILE": res.Plan.Env["ACS_PROMPT_FILE"],
	}

	if _, err := p.PromptDiff(hookEnv(env)); err == nil || !strings.Contains(err.Error(), "no agent") || strings.Contains(err.Error(), "ACS_PROMPT_FILE") {
		t.Errorf("PromptDiff with no agent = %v, want an error that names the agent and not the file", err)
	}
}
