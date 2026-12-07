package board

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/traceid"
)

// lookPath is [exec.LookPath], as a variable so that [chooseBackend] can
// take a fake in tests.
var lookPath = exec.LookPath

// backendEnvVar overrides acs's automatic choice of [Backend]. See
// [chooseBackend].
const backendEnvVar = "ACS_BACKEND"

// HarnessPIDEnv names the environment variable that the launcher script sets
// to its own pid. The script execs the harness, so the pid is the
// harness's; the SessionStart hook records it on session.started.
const HarnessPIDEnv = "ACS_HARNESS_PID"

// PromptDir is the directory, relative to the project root, where Spawn
// writes the prompt and launcher files it hands to a new session. It is
// added to .gitignore next to [LogFile] and [BoardFile].
const PromptDir = "prompts"

// DefaultPermissionMode returns the permission mode that [Project.Spawn]
// uses when the caller does not choose one, for the harness that a profile
// uses when it names none.
func DefaultPermissionMode() string {
	h, err := harness.Get("")
	if err != nil {
		return ""
	}
	return h.DefaultPermissionMode()
}

// PermissionModes lists the permission modes that the harness a profile uses
// when it names none accepts.
func PermissionModes() []string {
	h, err := harness.Get("")
	if err != nil {
		return nil
	}
	return h.PermissionModes()
}

// A SpawnPlan is everything a [Backend] needs to start one agent session.
// [Project.PlanSpawn] resolves it from a task and its profile; nothing in it
// is derived later.
type SpawnPlan struct {
	Place            Place  // where the session lives: its workspace title and its tab name
	Description      string // the description of the session's workspace: a task's own title, "" for the project
	SessionName      string // the session's --name, for example "acs-acs-ACS-6-developer"
	Agent            string // the agent type that owns the session
	Cwd              string
	Model            string
	PermissionMode   string
	Harness          string // the name of the harness that runs this session
	PromptFile       string // where the agent and activity prose is written
	ScriptFile       string // where the launcher script is written
	PromptText       string
	PromptParts      []ComposedPart // PromptText's own parts, kept as the session's stale-prompt reference; see promptRefPath
	PromptHash       string         // SHA-256 (hex) of PromptText; see ACS_PROMPT_HASH
	Message          string
	Env              map[string]string
	CompactAt        int  // the agent type's own compact_at, 0 if the profile sets none
	KeepQuestionTool bool // the agent type's own questions: window; see [harness.LaunchPlan.KeepQuestionTool]

	// Group is the name of the workspace group this session's spawn should
	// join, from [Config.GroupName]; "" if grouping is off for the chosen
	// backend. A backend with no notion of a workspace group ignores it.
	Group string

	// Anchor is the chosen backend's own reference for the caller's own
	// place ([Backend.CallerRef]), filled only when the real caller is a
	// session of a project-scope agent type with watch: true; empty for
	// any other caller, or when the backend cannot tell. See
	// [Project.groupPlan].
	Anchor string

	// GroupMembers are the backend references of the project's other live
	// sessions with the same backend, for a backend that must create Group
	// fresh from Anchor and wants its existing sessions in it too. Empty
	// when Group is "".
	GroupMembers []string

	// ResumeSessionID is the harness session ID that [Project.decideAndStart]
	// found for a project-scope agent type's own live session with no
	// workspace the backend can find by title (ACS-107): the harness
	// launches the session plan describes through [harness.Harness.Resume]
	// instead of [harness.Harness.Launch], continuing that session's own
	// conversation. Empty for every other spawn, task or project, which
	// always launches fresh.
	ResumeSessionID string

	// Position is the place, counted from 1, that a [Placer] backend gives
	// the new session's workspace: the place of the workspace that a dead
	// session had. 0 means no place; a backend with no places ignores it.
	Position int
}

// SpawnCwd resolves the working directory for the session that owns the
// status named status, for the --cwd flag of [Project.Spawn] and for
// [Project.agentSpawnAction], which share this decision.
//
// explicit, when it is not empty, always wins: an --cwd flag on the CLI.
// Without it, the status owner's agent type decides.
//
// [profile.CwdRoot] always gives the project root. A worktree that t
// already has does not change this: a deployer must reach the project's
// own board and profile, not a task's code.
//
// [profile.CwdTask], the default, gives, in this order:
//
//  1. t's own Workdir.
//  2. t's own resolved repository's own workdir, [Project.ResolveRepo]:
//     the entry of repos: that t's own repo label names, or the project's
//     own configured workdir with no such label.
//  3. the project root, if that repository names no workdir either.
//
// An unresolvable repo label ([Project.ResolveRepo]) is returned as an
// error, since there is then no directory to start the session in.
func (p *Project) SpawnCwd(t *Task, status, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	return p.taskCwd(t, p.Profile.Workflows[t.Workflow].Statuses[status].Owner)
}

// taskCwd is [Project.SpawnCwd] for the agent type agent, without an
// explicit directory: [Project.Up] resumes a session of an agent type that
// does not own the task's current status.
func (p *Project) taskCwd(t *Task, agent string) (string, error) {
	if p.Profile.Agents[agent].CwdMode() == profile.CwdRoot {
		return p.Root, nil
	}
	if t.Workdir != "" {
		return t.Workdir, nil
	}
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return "", err
	}
	return repo.Workdir, nil
}

// sessionTitle returns the human title of taskID's own session of agent,
// for example "ACS-6 developer": [SpawnPlan.Title], the same title
// [CmuxBackend.Start] gives `new-workspace --name` and a human already
// reads in the cmux sidebar. [Project.PlanSpawn] and [Project.agentsClose]
// share it, so that a session [Backend.Find] locates by title, on a
// reference the log has lost, is looked up under the very title it was
// started with.
func sessionTitle(taskID, agent string) string {
	return taskID + " " + agent
}

// A Place is where a session lives in a backend that groups sessions: the
// title of its workspace and the name of its tab. A task's sessions share
// one workspace, each a tab named by its agent type; the project's own
// sessions share the project's workspace. A backend with no such grouping
// ([TerminalBackend], [NoneBackend]) ignores the place.
type Place struct {
	Workspace string // the workspace title, for example "🕸️ ACS-6"
	Tab       string // the tab name: the agent type, or [DashboardAgent]
	// Legacy is the title that a session of this place had when it was a
	// workspace of its own, for example "ACS-6 developer". A workspace that
	// still carries it is the session's place too, until its session ends.
	Legacy string
	// Key names the session's subject inside the workspace title, for
	// example the task id "ACS-6". A workspace whose title is the key, or
	// ends with a space and the key, is the place's workspace although its
	// emoji differs; Start renames it.
	Key string
	// Others are the tab names that sessions of the project can have,
	// separated by spaces: a tab with such a name, other than Tab, belongs
	// to a different session.
	Others string
}

// String returns the workspace title and the tab name, joined with a space.
func (pl Place) String() string { return pl.Workspace + " " + pl.Tab }

// otherTabs returns the tab names that sessions of the project can have, for
// [Place.Others].
func (p *Project) otherTabs() string {
	names := slices.Sorted(maps.Keys(p.Profile.Agents))
	return strings.Join(append(names, DashboardAgent, OtelAgent), " ")
}

// taskPlace returns the [Place] of t's own session of agent: the workspace
// "<emoji> <id>", the tab agent.
func (p *Project) taskPlace(t *Task, agent string) Place {
	return Place{
		Workspace: TaskEmoji(t.ID, t.Labels) + " " + t.ID,
		Tab:       agent,
		Legacy:    sessionTitle(t.ID, agent),
		Key:       t.ID,
		Others:    p.otherTabs(),
	}
}

// projectPlace returns the [Place] of the project's own session of agent:
// the workspace "<emoji> <name>", or the name alone when the project has no
// emoji, the tab agent.
func (p *Project) projectPlace(agent string) Place {
	ws := p.Config.Name
	if p.Config.Emoji != "" {
		ws = p.Config.Emoji + " " + ws
	}
	return Place{Workspace: ws, Tab: agent, Legacy: p.projectSessionTitle(agent), Key: p.Config.Name, Others: p.otherTabs()}
}

// projectSessionTitle returns the human title of the project's own session
// of agent, for example "acs coordinator": [Project.PlanStart]'s own
// [SpawnPlan.Title], which [Project.FocusProject] must match against, the
// same reason [sessionTitle] exists for a task's.
func (p *Project) projectSessionTitle(agent string) string {
	return p.Config.Name + " " + agent
}

// PlanSpawn resolves the session that owns task t's current status: its
// name, its model, its prompt, and the environment it must start with. cwd
// is the session's working directory, resolved by [Project.SpawnCwd], and it
// must already exist; PlanSpawn does not create it. permissionMode defaults
// to the harness's own default if it is empty, and it must otherwise be one
// the harness accepts.
func (p *Project) PlanSpawn(t *Task, cwd, permissionMode string) (SpawnPlan, error) {
	owner := p.Profile.Workflows[t.Workflow].Statuses[t.Status].Owner
	agent, ok := p.Profile.Agents[owner]
	if !ok || agent.IsProjectScope() {
		return SpawnPlan{}, p.spawnRefusal(t.ID, t.Status, owner)
	}
	return p.planTaskSession(t, owner, cwd, permissionMode)
}

// planTaskSession is [Project.PlanSpawn] for the task-scope agent type
// name, which owns the current status of t or, for [Project.Up], owned an
// earlier one. A type that does not own the status gets the prompt of the
// status that its session was spawned into.
func (p *Project) planTaskSession(t *Task, name, cwd, permissionMode string) (SpawnPlan, error) {
	if cwd == "" {
		return SpawnPlan{}, errors.New("spawn needs a working directory: the task's worktree")
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return SpawnPlan{}, fmt.Errorf("the directory %q does not exist; create the task's worktree first", cwd)
	}

	agent, ok := p.Profile.Agents[name]
	if !ok || agent.IsProjectScope() {
		return SpawnPlan{}, fmt.Errorf("%q is not a task-scope agent type (known: %s)", name, strings.Join(p.Profile.TaskScopeAgentNames(), ", "))
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(name))
	if err != nil {
		return SpawnPlan{}, err
	}
	if err := h.ValidateModel(agent.Model); err != nil {
		return SpawnPlan{}, err
	}
	if permissionMode == "" {
		permissionMode = h.DefaultPermissionMode()
	}
	if err := h.ValidatePermissionMode(permissionMode); err != nil {
		return SpawnPlan{}, err
	}

	parts, err := p.taskPromptParts(t, name, t.spawnStatus(name))
	if err != nil {
		return SpawnPlan{}, err
	}
	text := joinParts(parts)
	hash := hashText(text)

	session := fmt.Sprintf("acs-%s-%s-%s", p.Config.Name, t.ID, name)
	promptFile := filepath.Join(p.Root, PromptDir, session+".md")
	plan := SpawnPlan{
		Place:          p.taskPlace(t, name),
		Description:    t.Title,
		SessionName:    session,
		Agent:          name,
		Cwd:            cwd,
		Model:          agent.Model,
		PermissionMode: permissionMode,
		Harness:        h.Name(),
		PromptFile:     promptFile,
		ScriptFile:     filepath.Join(p.Root, PromptDir, session+".sh"),
		PromptText:     text,
		PromptParts:    parts,
		PromptHash:     hash,
		Message:        fmt.Sprintf("You are the %s of %s. Start with: acs show %s", name, t.ID, t.ID),
		Env: map[string]string{
			"ACS_AGENT":                name,
			"ACS_TASK":                 t.ID,
			"ACS_BOARD":                p.Root,
			"ACS_PROMPT_HASH":          hash,
			"ACS_PROMPT_FILE":          promptFile,
			"OTEL_RESOURCE_ATTRIBUTES": p.resourceAttributes(t.ID, name),
			"TRACEPARENT":              p.traceparent(t),
		},
		CompactAt:        compactAt(agent),
		KeepQuestionTool: agent.KeepsWindowQuestions(),
	}
	state, err := p.State()
	if err != nil {
		return SpawnPlan{}, err
	}
	if base, ok := state.Tasks[t.StackedOn]; ok {
		plan.Env["ACS_STACKED_ON"] = base.ID
		if base.Branch != "" {
			plan.Env["ACS_STACKED_ON_BRANCH"] = base.Branch
		}
	}
	return plan, nil
}

// resourceAttributes returns the value of OTEL_RESOURCE_ATTRIBUTES for a
// session: the pairs of the spawner's own value, then those of acs. An acs key replaces
// the same key there. task is empty for a project session.
func (p *Project) resourceAttributes(task, agent string) string {
	inherited, project := os.Getenv("OTEL_RESOURCE_ATTRIBUTES"), p.Config.Name
	if p.getenv != nil {
		inherited = p.getenv("OTEL_RESOURCE_ATTRIBUTES")
	}
	ours := []string{"acs.project=" + attrValue(project)}
	if task != "" {
		ours = append(ours, "acs.task.id="+attrValue(task))
	}
	ours = append(ours, "acs.agent="+attrValue(agent))
	var pairs []string
	for _, kv := range strings.Split(inherited, ",") {
		key, _, _ := strings.Cut(kv, "=")
		if kv == "" || key == "acs.project" ||
			key == "acs.task.id" || key == "acs.agent" {
			continue
		}
		pairs = append(pairs, kv)
	}
	return strings.Join(append(pairs, ours...), ",")
}

// attrValue percent-encodes the characters that the W3C baggage format of
// OTEL_RESOURCE_ATTRIBUTES does not allow in a value.
func attrValue(v string) string {
	var b strings.Builder
	for _, c := range []byte(v) {
		if c > ' ' && c < 0x7f && !strings.ContainsRune(`",;\%`, rune(c)) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// traceparent returns the W3C TRACEPARENT that points at the stay of t, the
// parent of a session that is spawned now.
func (p *Project) traceparent(t *Task) string {
	trace, span := traceid.StayParent(p.Config.Name, t.ID, t.StayCount)
	return fmt.Sprintf("00-%x-%x-01", trace, span)
}

// compactAt returns a's own CompactAt, or 0 if it sets none: the sentinel
// [SpawnPlan.CompactAt] uses for "the profile sets no compact_at", since
// its own valid range, 1 to 100, never includes zero.
func compactAt(a profile.Agent) int {
	if a.CompactAt == nil {
		return 0
	}
	return *a.CompactAt
}

// spawnRefusal returns the error [Project.PlanSpawn] gives for a status
// whose owner is not a task-scope agent type: a human, the coordinator, the
// system, a project-scope agent type, or no owner at all. acs spawn starts
// only a task-scope agent's own session; starting the coordinator or the
// architect this way would give a project a second one.
func (p *Project) spawnRefusal(id, status, owner string) error {
	who := "nobody"
	if owner != "" {
		who = "the " + owner
	}
	return fmt.Errorf("%s is in '%s', which %s owns; acs spawn starts only task agents (%s)",
		id, status, who, strings.Join(p.Profile.TaskScopeAgentNames(), ", "))
}

// A Backend starts and locates agent sessions on this machine. cmux backs it
// on a machine that has cmux; a plain terminal backs it elsewhere. See
// [DefaultBackend].
type Backend interface {
	// Name identifies the backend, for messages, and for the events that
	// [Project.Spawn] and [Project.agentsClose] record.
	Name() string
	// Find looks for a running session at place. found is false if the
	// backend found no match, or if it cannot search at all.
	Find(ctx context.Context, place Place) (ref string, found bool, err error)
	// Start launches the session that plan describes. The reference's form
	// is backend-specific.
	Start(ctx context.Context, plan SpawnPlan) (StartResult, error)
	// Confirm checks, best-effort, that ref is running. confirmed is false
	// if the backend could not tell, which is not by itself an error that
	// [Project.Spawn] returns: the session may still be starting, or the
	// backend may simply have no way to check.
	Confirm(ctx context.Context, ref string) (confirmed bool, err error)
	// Close closes ref's session, for agents.close, but only when ref still
	// names it: a backend that can tell verifies ref against place first
	// (see [CmuxBackend.Close]), rather than closing whatever session a
	// reused reference now belongs to. A backend with no way to verify
	// ignores place and answers as it always did. result is one of
	// [CloseClosed], [CloseGone] or [CloseCannotClose]; none of the three is
	// itself an error, only a genuine failure to ask the backend is.
	Close(ctx context.Context, ref string, place Place) (result string, err error)
	// CallerRef reports the backend's own reference for the calling
	// process's own place (the workspace, window or session it runs
	// inside), if it can tell at all. ok is false when it cannot: a
	// backend with no such notion, or a caller that is not itself running
	// inside one of the backend's own places.
	CallerRef() (ref string, ok bool)
}

// A Focuser is the optional part of a [Backend] that can bring an existing
// session's own window to the front, for the dashboard's "jump to a
// window" button (D23, ACS-75). [CmuxBackend] implements it, by checking
// ref against title (the same reason [Backend.Close] takes title: a reused
// reference must never raise a different session's window), falling back to
// title when ref no longer carries it (see [CmuxBackend.Focus]), then
// selecting the session's own workspace and raising cmux's own window with
// it; [TerminalBackend] and [NoneBackend] do not, since neither has a way
// to bring a window to the front by reference — the same reason neither can
// [Backend.Find] by title. [Project.Focus] and [Project.CanFocus]
// type-assert a resolved [Backend] for this interface, rather than adding
// it to [Backend] itself, so a backend that cannot focus need not carry a
// method that always fails.
type Focuser interface {
	// Focus brings the window or workspace that carries title to the
	// front, using ref directly when it still carries title itself; see
	// [CmuxBackend.Focus].
	Focus(ctx context.Context, ref string, place Place) error
}

// A Waker is the optional part of a [Backend] that can deliver a wake
// message into a session it only found, rather than started (ACS-140):
// agent.spawn's own reused-session path, [Project.agentSpawnAction], uses it
// so a task that moves into a session-owned status is followed by that
// session acting on it, without a human or the coordinator relaying the
// move by hand. [CmuxBackend] implements it by typing into the session's own
// workspace, the same input path [CmuxBackend.Start] already uses to hand a
// fresh session its first command; [TerminalBackend] and [NoneBackend] do
// not, since neither has a way to type into a session's own window
// headlessly — the same reason neither can [Backend.Find] by title.
type Waker interface {
	// Wake delivers message into the session that ref names, so an idle
	// session starts a new turn with it, or a busy one queues it for
	// after the current turn — the same as a human typing it in. ref must
	// still be title's own session; a backend that can verify (cmux) never
	// types into whichever session ended up with a stale reference. See
	// [CmuxBackend.Wake].
	Wake(ctx context.Context, ref string, place Place, message string) error
}

// WakeNudger is a [Waker] that can also look at the session's screen: the
// backend's own second net for a wake that [Project.wakeReusedResult] did
// not see begin a turn. A backend with no way to read a screen does not
// implement it, and the hook alone confirms its wakes.
type WakeNudger interface {
	// Nudge reads the screen of the session that ref names. If message
	// sits on its last line, unsent, Nudge submits it once with a bare
	// Enter and reports true. It reports false, without sending anything,
	// when the message is not there. ref and title carry the same meaning
	// as for [Waker.Wake].
	Nudge(ctx context.Context, ref string, place Place, message string) (bool, error)
}

// ErrNoLiveSession is what [Project.Focus] returns when agent has no live
// session on the task: no session.spawned for it at all, or its own
// [SessionView.State] is already "ended" or "closed".
var ErrNoLiveSession = errors.New("no live session for that agent")

// ErrCannotFocus is what [Project.Focus] returns when the live session's
// own backend does not implement [Focuser].
var ErrCannotFocus = errors.New("this backend cannot bring a window to the front")

// ErrNotThisSession is what [CmuxBackend.Focus] gives when title is nowhere
// in the workspace listing, or sits on more than one row: cmux reuses a
// closed workspace's number and a restart renumbers every workspace, either
// way leaving title, not the recorded reference, as the session's actual
// identity. [CmuxBackend.Focus] looks title up in the listing before giving
// up, the same fallback [CmuxBackend.Close] uses; it only reaches this error
// once that lookup itself found nothing to raise, or found more than one
// candidate and declined to guess between them.
var ErrNotThisSession = errors.New("this reference no longer names the session's own workspace")

// Focus runs the backend's own focus operation for t's own live session of
// agent: the dashboard's "jump to a window" button (D23, ACS-75). It
// changes nothing on the board — no event, no lock — since bringing a
// window to the front is a convenience for the human at the keyboard, not
// a fact about the task.
func (p *Project) Focus(ctx context.Context, t *Task, agent string) error {
	sess, ok, err := liveSessionView(t, agent)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoLiveSession
	}
	b, err := p.resolveBackend(sess.Backend)
	if err != nil {
		return err
	}
	f, ok := b.(Focuser)
	if !ok {
		return ErrCannotFocus
	}
	return f.Focus(ctx, sess.Ref, p.taskPlace(t, agent))
}

// FocusProject runs the backend's own focus operation for the project's own
// live session of agent: [Project.Focus]'s own analogue for a project-scope
// agent type, which has no task (ACS-124). It changes nothing on the board,
// the same reason [Project.Focus] does not.
func (p *Project) FocusProject(ctx context.Context, s *State, agent string) error {
	sess, ok, err := liveProjectSessionView(s, agent)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoLiveSession
	}
	b, err := p.resolveBackend(sess.Backend)
	if err != nil {
		return err
	}
	f, ok := b.(Focuser)
	if !ok {
		return ErrCannotFocus
	}
	return f.Focus(ctx, sess.Ref, p.projectPlace(agent))
}

// CanFocus reports whether backend implements [Focuser]: [Project.TaskView]
// uses it to fill each [SessionView.CanFocus], the dashboard's own signal
// to show, or hide, the "jump to a window" button. An empty name, or one
// [Project.resolveBackend] does not know, reports false, never an error:
// unknown or absent is the same as "cannot" here.
func (p *Project) CanFocus(backend string) bool {
	if backend == "" {
		return false
	}
	b, err := p.resolveBackend(backend)
	if err != nil {
		return false
	}
	_, ok := b.(Focuser)
	return ok
}

// liveSessionView returns t's own live session of agent type agent — one
// whose [SessionView.State] is not "ended" or "closed" — for [Project.Focus].
func liveSessionView(t *Task, agent string) (SessionView, bool, error) {
	views, err := sessionViews(t)
	if err != nil {
		return SessionView{}, false, err
	}
	for _, sess := range views {
		if sess.Agent == agent && SessionIsLive(sess.State) {
			return sess, true, nil
		}
	}
	return SessionView{}, false, nil
}

// liveProjectSessionView returns s's own live project session of agent type
// agent — one whose [SessionView.State] is not "ended" or "closed" — for
// [Project.FocusProject]. [ProjectSessionViews] already keeps only the
// latest session per agent, so there is at most one to find.
func liveProjectSessionView(s *State, agent string) (SessionView, bool, error) {
	events, err := s.Events()
	if err != nil {
		return SessionView{}, false, err
	}
	for _, sess := range ProjectSessionViews(events) {
		if sess.Agent == agent {
			return sess, SessionIsLive(sess.State), nil
		}
	}
	return SessionView{}, false, nil
}

// A StartResult is what [Backend.Start] returns for a session it started.
type StartResult struct {
	Ref     string // the backend's own reference for the new session
	Group   string // the workspace group name the session actually joined, "" if it started ungrouped
	Warning string // a non-fatal warning about starting it, "" if there is none
}

// CloseResult values that a session.closed event records. [Backend.Close]
// reports [CloseClosed], [CloseGone] or [CloseCannotClose]; none of the
// three is a failure. [Project.Spawn] and [Project.agentSpawnAction] record
// [CloseFailed] themselves, without asking a [Backend], when [Backend.Start]
// itself returns an error: the attempt is over, and the failure is real,
// but the event still uses this shape, since it already says "a session
// that this task had is no longer there" for the same reason the other
// three do.
const (
	CloseClosed      = "closed"       // the backend closed the session now
	CloseGone        = "gone"         // the session was already gone
	CloseCannotClose = "cannot-close" // this backend has no way to close a session by reference
	CloseFailed      = "failed"       // the backend could not start the session at all
)

// A SpawnResult tells what [Project.Spawn] did.
type SpawnResult struct {
	Plan         SpawnPlan
	Backend      string
	Reused       bool
	Reason       string // why the session that Reused found is alive: "process 1234", "found by name"
	Ref          string
	Group        string // the workspace group name the session joined, "" if none
	Warning      string // a non-fatal warning from starting the session, "" if there is none
	Confirmed    bool
	ConfirmError error

	// Resumed is true when [Project.decideAndStart] started this session
	// over an existing harness session's own conversation instead of a
	// wholly new one; SessionID is that harness session's own ID. Both are
	// always zero for a task's own [Project.Spawn], which never resumes.
	Resumed   bool
	SessionID string

	// Restarted is true when [Project.decideAndSpawn] found a session whose
	// harness process had exited, closed it, and started a new one; the
	// Ref is the new session's.
	Restarted bool

	// Replaced is true when [Project.decideAndSpawn] closed a live session
	// because the status has instance: new, and started a new one.
	Replaced bool

	// Note is a non-fatal, informational message about how Start decided
	// to start this session, "" when there is nothing to say: for example,
	// the project's own live session has no workspace the backend can find
	// by title, but the log holds no harness session ID to resume either,
	// so Start began a wholly new session in its place. Unlike Warning,
	// Note describes an ordinary, expected choice, not a problem.
	Note string
}

// Outcome says in words what [Project.Spawn] did with a session it did not
// find: "started", "found dead, resumed", "found dead, restarted" or
// "replaced (instance: new)".
func (r SpawnResult) Outcome() string {
	switch {
	case r.Replaced:
		return "replaced (instance: new)"
	case r.Resumed:
		return "found dead, resumed"
	case r.Restarted:
		return "found dead, restarted"
	}
	return "started"
}

// sessionLiveTimeout is how long a session.spawned event with no
// session.started hook event yet still counts as live: the session may
// simply still be starting up. Past it, with still no hook event at all,
// [liveSession] counts the session as lost, so it does not block a new
// spawn forever over a session that never got anywhere.
const sessionLiveTimeout = 10 * time.Minute

// liveSession reports whether events already has a live session of agent
// type agent, by [decideSession] with no check of the harness process: the
// log has a session of it that no session.closed closed, whose hook session
// did not end. ref is the reference the log recorded for it, "" if none. A
// session.spawned with no session.started hook event yet counts as live only
// within [sessionLiveTimeout] of when it was recorded.
//
// events is a task's own t.Events for a task-scope agent, or
// [projectEvents] of the whole log for a project-scope one.
func liveSession(events []eventlog.Event, agent string, now time.Time) (ref string, live bool) {
	d := decideSession(events, agent, now, nil)
	return d.Ref, d.Kind == sessionAlive
}

// projectEvents returns the events of events whose subject is empty: a
// project-scope agent's own history, folded the same way a task's own
// t.Events already is. [Project.Start] uses it wherever [Project.Spawn]'s
// own machinery reads a task's events.
func projectEvents(events []eventlog.Event) []eventlog.Event {
	var out []eventlog.Event
	for _, e := range events {
		if e.Subject == "" {
			out = append(out, e)
		}
	}
	return out
}

// liveSessionRefs returns the backend references of every live session in s
// whose last recorded backend is named backend, across every task: the
// siblings a backend that must create a workspace group fresh adds to it
// alongside the caller's own anchor. See [liveSession] for what "live"
// means. The result is ordered by task, then by agent type, so it is the
// same from one call to the next.
func liveSessionRefs(s *State, backend string, now time.Time) ([]string, error) {
	var refs []string
	for _, id := range s.Order {
		t := s.Tasks[id]
		lastByAgent := map[string]*spawnRecord{}
		var agents []string
		events, err := t.Events()
		if err != nil {
			return nil, err
		}
		for _, sp := range spawnRecords(events) {
			if _, ok := lastByAgent[sp.Agent]; !ok {
				agents = append(agents, sp.Agent)
			}
			lastByAgent[sp.Agent] = sp
		}
		slices.Sort(agents)
		for _, agent := range agents {
			if lastByAgent[agent].Backend != backend {
				continue
			}
			if ref, live := liveSession(events, agent, now); live {
				refs = append(refs, ref)
			}
		}
	}
	return refs, nil
}

// groupPlan resolves the [SpawnPlan.Group], [SpawnPlan.Anchor] and
// [SpawnPlan.GroupMembers] fields that b.Start uses to keep every session
// of the project under one workspace group in the backend b names. group
// comes from [Config.GroupName]; "" turns grouping off, and skips the rest.
//
// anchor is b's own reference for the caller's own place
// ([Backend.CallerRef]), filled only when the process actually running
// this call is a session of a project-scope agent type with watch: true —
// read fresh from ACS_AGENT in the environment, not from the actor a
// triggered move logs (always "system", regardless of who ran the poll
// that fired it): acs wait --poll runs [Project.Poll] in the same process,
// never a subprocess, so ACS_AGENT in the environment still names the real
// caller even then.
func (p *Project) groupPlan(b Backend, s *State) (group, anchor string, members []string, err error) {
	group = p.Config.GroupName(b.Name())
	if group == "" {
		return "", "", nil, nil
	}
	getenv := p.getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if ag, ok := p.Profile.Agents[getenv("ACS_AGENT")]; ok && ag.IsProjectScope() && ag.Watch {
		if ref, ok := b.CallerRef(); ok {
			anchor = ref
		}
	}
	members, err = liveSessionRefs(s, b.Name(), p.Log.Now())
	return group, anchor, members, err
}

// spawnLockPath returns the path of the advisory lock file that serializes
// every attempt to spawn task id's agent session: [Project.Spawn] and
// [Project.agentSpawnAction] share it, so that two calls at the same moment
// cannot both decide that no live session exists and both start one.
func spawnLockPath(root, id, agent string) string {
	return filepath.Join(root, PromptDir, "spawn-"+id+"-"+agent+".lock")
}

// withSpawnLock runs fn while holding the exclusive advisory lock at
// [spawnLockPath] for id and agent, making it first if it is not there. The
// lock is a plain file, separate from the event log's own lock, so that a
// slow backend call inside fn (asking cmux to open a workspace, for
// example) blocks only another spawn of the same task's agent, never a
// different write to the log.
func withSpawnLock(root, id, agent string, fn func() error) error {
	dir := filepath.Dir(spawnLockPath(root, id, agent))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(spawnLockPath(root, id, agent), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return fn()
}

// Spawn starts the session that owns task t's current status, or finds one
// that already runs.
//
// Spawn first folds the log: if [liveSession] finds one already recorded for
// the status's owner, Spawn reports it as found and starts nothing. Only if
// none exists, and the status has instance: reuse, does Spawn ask b to find
// a session already titled with the plan's title, for a session that a human
// started by hand; if that finds one too, Spawn reports it and still starts
// nothing. Otherwise Spawn writes the plan's prompt and launcher files under
// [PromptDir] and asks b to start the session, records a session.spawned
// event, and asks b to confirm it, best-effort: a confirmation failure is
// recorded on the result, not returned as an error, because the session can
// still be starting up. If b.Start itself fails, Spawn records a
// session.closed event with the result [CloseFailed], so the next spawn is
// not blocked by this one.
//
// forceNew skips both checks above and starts a session regardless: a human
// restarting a session that hangs. Spawn refuses forceNew for anyone else.
//
// The whole decision, from the fold to the recorded event, runs under
// [withSpawnLock], so that two calls to Spawn (or to [Project.agentSpawnAction],
// which shares this code) at the same moment cannot both decide to start.
func (p *Project) Spawn(ctx context.Context, a Actor, b Backend, t *Task, cwd, permissionMode string, forceNew bool) (SpawnResult, error) {
	if forceNew && !a.IsHuman() {
		return SpawnResult{}, errors.New("--force-new is for a human only: it starts a session although the log shows one is live")
	}
	return p.spawnSession(ctx, a, b, t, cwd, permissionMode, forceNew, false)
}

// spawnSession is [Project.Spawn]'s and [Project.agentSpawnAction]'s shared
// implementation, without Spawn's forceNew authorization check: the action
// never sets forceNew, so it needs none.
func (p *Project) spawnSession(ctx context.Context, a Actor, b Backend, t *Task, cwd, permissionMode string, forceNew, keepLive bool) (SpawnResult, error) {
	plan, err := p.PlanSpawn(t, cwd, permissionMode)
	if err != nil {
		return SpawnResult{}, err
	}

	var res SpawnResult
	err = withSpawnLock(p.Root, t.ID, plan.Agent, func() error {
		var err error
		res, err = p.decideAndSpawn(ctx, a, b, t, plan, forceNew, keepLive)
		return err
	})
	if err != nil {
		return SpawnResult{}, err
	}
	if !res.Reused {
		res.Confirmed, res.ConfirmError = b.Confirm(ctx, res.Ref)
	}
	return res, nil
}

// decideAndSpawn makes the found-or-resume-or-start decision and, if it
// starts a session, records it: the work [withSpawnLock] serializes. It folds
// the log fresh (a task that is not in the log yet, built by a caller for a
// dry run, simply has no session), decides with [decideSession], asks b to
// find one by title for a status with instance: reuse when the log has no
// session, and otherwise starts or resumes one ([Project.startOrRevive]).
// forceNew skips the decision and the search, but not the fold itself:
// [Project.groupPlan] needs it regardless.
//
// A session that the decision calls alive is found, and the caller wakes it.
// A dead one is resumed in a new window at the old one's place when its
// harness session ID is known, and replaced by a fresh one when it is not.
func (p *Project) decideAndSpawn(ctx context.Context, a Actor, b Backend, t *Task, plan SpawnPlan, forceNew, keepLive bool) (SpawnResult, error) {
	res := SpawnResult{Plan: plan, Backend: b.Name()}

	s, err := p.State()
	if err != nil {
		return SpawnResult{}, err
	}

	var d sessionDecision
	replace := false
	if forceNew {
		line, err := p.handoffBeforeReplace(ctx, b, s, t, plan)
		if err != nil {
			return SpawnResult{}, err
		}
		if line != "" {
			plan.Message += "\n\n" + line
			res.Plan = plan
		}
	}
	if !forceNew {
		var events []eventlog.Event
		if task, err := s.Task(t.ID); err == nil {
			if events, err = decisionEvents(task, t); err != nil {
				return SpawnResult{}, err
			}
			d = p.decide(events, plan.Agent)
		}
		w := p.Profile.Workflows[t.Workflow]
		if w.Statuses[t.Status].Instance == "new" && !keepLive && d.Kind != sessionNone {
			replace = true
			if d.Kind == sessionAlive {
				line, err := p.handoffBeforeReplace(ctx, b, s, t, plan)
				if err != nil {
					return SpawnResult{}, err
				}
				if line != "" {
					plan.Message += "\n\n" + line
					res.Plan = plan
				}
				d.Kind, d.handedOff, d.replaced = sessionDead, true, true
			}
			d.SessionID = ""
		}
		if d.Kind == sessionAlive {
			res.Reused, res.Ref, res.Reason = true, d.Ref, d.Reason
			if d.Ref == "" {
				ref, _, err := b.Find(ctx, plan.Place)
				if err != nil {
					return SpawnResult{}, fmt.Errorf("looking for an existing session: %w", err)
				}
				res.Ref = ref
			}
			return res, nil
		}

		if d.Kind == sessionNone && w.Statuses[t.Status].Instance == "reuse" {
			ref, found, err := b.Find(ctx, plan.Place)
			if err != nil {
				return SpawnResult{}, fmt.Errorf("looking for an existing session: %w", err)
			}
			if found && p.harnessGone(lastHookWithProcess(events, plan.Agent)) {
				d = sessionDecision{Kind: sessionDead, Ref: ref, Reason: "its harness process is gone"}
			} else if found {
				res.Reused, res.Ref = true, ref
				return res, nil
			}
		}
	}

	res, err = p.startOrRevive(ctx, a, b, t.ID, plan, s, d, restoredMessage+" "+wakePointer(t.ID, t.Status), res)
	if err == nil && replace {
		res.Note = "instance: new; the previous session was closed"
	}
	return res, err
}

// handoffBeforeReplace asks the live session of plan's agent on t for a
// handoff note, for a forced spawn that replaces it, and returns the line
// that the replacement's first message carries: "" when no request went out
// (no live session, no way to type into it, or a zero timeout).
func (p *Project) handoffBeforeReplace(ctx context.Context, b Backend, s *State, t *Task, plan SpawnPlan) (string, error) {
	if _, ok := b.(Waker); !ok || p.HandoffTimeout <= 0 {
		return "", nil
	}
	task, err := s.Task(t.ID)
	if err != nil {
		return "", nil
	}
	events, err := decisionEvents(task, t)
	if err != nil {
		return "", err
	}
	d := p.decide(events, plan.Agent)
	if d.Kind != sessionAlive {
		return "", nil
	}
	ref := d.Ref
	if ref == "" {
		var err error
		if ref, _, err = b.Find(ctx, plan.Place); err != nil {
			return "", fmt.Errorf("looking for an existing session: %w", err)
		}
	}
	if ref == "" {
		return "", nil
	}
	r, err := p.requestHandoff(ctx, b, ref, plan.Place, plan.Agent, t.ID, p.HandoffTimeout)
	if err != nil || !r.Typed {
		return "", err
	}
	return handoffLine(t.ID, r, p.HandoffTimeout), nil
}

// pendingEvents returns the events that an earlier action of the move
// folded onto t and that the log does not hold yet: they have no sequence.
func pendingEvents(t *Task) ([]eventlog.Event, error) {
	events, err := t.Events()
	if err != nil {
		return nil, err
	}
	var out []eventlog.Event
	for _, e := range events {
		if e.Sequence == "" {
			out = append(out, e)
		}
	}
	return out, nil
}

// decisionEvents returns the events of task, the task as the log holds it,
// followed by the pending events of t, the task as the move changed it.
func decisionEvents(task, t *Task) ([]eventlog.Event, error) {
	logged, err := task.Events()
	if err != nil {
		return nil, err
	}
	pending, err := pendingEvents(t)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(logged), pending...), nil
}

// harnessGone reports whether hook recorded a harness process that no
// longer runs: the process is gone, or the pid now belongs to a process that
// started at another time. It is false for a nil hook, and for one that
// recorded no process (a session from a version before the pid, or one that
// no launcher script started), and when the lookup itself fails: those
// sessions are treated as alive, as they were before the check existed.
func (p *Project) harnessGone(hook *hookSession) bool {
	if hook == nil || hook.pid <= 0 || hook.pidStarted.IsZero() {
		return false
	}
	started, ok, err := p.processStartTime(hook.pid)
	if err != nil {
		return false
	}
	return !ok || !started.Equal(hook.pidStarted)
}

// lastHookWithProcess returns the last hook session of agent in events that
// recorded a harness process, nil if there is none.
func lastHookWithProcess(events []eventlog.Event, agent string) *hookSession {
	var f hookFold
	for _, e := range events {
		f.apply(e)
	}
	return f.lastWithProcess(agent)
}

// recordSessionSpawned appends the session.spawned event for the session
// that [Project.launch] just started on subject: a task, or "" for a project
// session. Resumed and SessionID come from res.
func (p *Project) recordSessionSpawned(a Actor, subject string, plan SpawnPlan, res SpawnResult) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if subject != "" {
			if _, err := s.Task(subject); err != nil {
				return nil, err
			}
		}
		e, err := p.event(a, TypeSessionSpawned, subject, SessionSpawned{
			Agent: plan.Agent, Name: plan.SessionName, Backend: res.Backend, Ref: res.Ref, Cwd: plan.Cwd, Group: res.Group,
			PromptHash: plan.PromptHash, CompactAt: plan.CompactAt,
			Resumed: res.Resumed, SessionID: res.SessionID, Warning: res.Warning,
		})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// recordStartFailed appends a session.closed event with the result
// [CloseFailed] after b.Start returned an error: [Project.launch] never
// recorded a session.spawned event for the attempt, so this is its only
// trace in the log, and it leaves [decideSession] with nothing to find, so
// the next spawn is not blocked by it. subject is a task, or "" for a
// project session.
func (p *Project) recordStartFailed(a Actor, subject, backend string) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if subject != "" {
			if _, err := s.Task(subject); err != nil {
				return nil, err
			}
		}
		e, err := p.event(a, TypeSessionClosed, subject, SessionClosed{Backend: backend, Result: CloseFailed})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// writeSpawnFiles writes plan's prompt and launcher script under root, and
// makes sure [PromptDir] is ignored by git. It also writes plan's own
// prompt-reference file, at [promptRefPath] of plan.PromptFile: the
// session's stale-prompt reference, until `acs prompt --ack` replaces it.
func writeSpawnFiles(root string, plan SpawnPlan) error {
	dir := filepath.Join(root, PromptDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(plan.PromptFile, []byte(plan.PromptText), 0o644); err != nil {
		return err
	}
	script, err := launcherScript(plan)
	if err != nil {
		return err
	}
	if err := os.WriteFile(plan.ScriptFile, []byte(script), 0o644); err != nil {
		return err
	}
	if err := writePromptRef(promptRefPath(plan.PromptFile), plan.PromptHash, plan.PromptParts); err != nil {
		return err
	}
	return ensureIgnored(root, PromptDir)
}

// launcherScript returns the shell script that starts the session that plan
// describes: it exports plan's environment, then runs the argv that plan's
// harness returns for it. A flag or a program name (a [harness.Arg] with
// Literal set) is written as-is; a value is quoted.
//
// With plan.ResumeSessionID set, launcherScript asks the harness to
// continue that session ([harness.Harness.Resume]) instead of starting a
// wholly new one ([harness.Harness.Launch]); see [Project.decideAndStart].
//
// When plan.CompactAt is set, launcherScript asks the harness for the
// environment variable that lowers its own auto-compact threshold to it
// ([harness.Harness.CompactAtEnv]) and exports that too, alongside plan's
// own Env; a harness with no such control (ok false) leaves the script
// unchanged, and the session compacts on its own schedule.
func launcherScript(plan SpawnPlan) (string, error) {
	h, err := harness.Get(plan.Harness)
	if err != nil {
		return "", err
	}
	launchPlan := harness.LaunchPlan{
		SessionName:      plan.SessionName,
		Title:            plan.Place.Legacy,
		Cwd:              plan.Cwd,
		Model:            plan.Model,
		PermissionMode:   plan.PermissionMode,
		PromptFile:       plan.PromptFile,
		Message:          plan.Message,
		KeepQuestionTool: plan.KeepQuestionTool,
	}
	var argv []harness.Arg
	if plan.ResumeSessionID != "" {
		argv, err = h.Resume(launchPlan, plan.ResumeSessionID)
	} else {
		argv, err = h.Launch(launchPlan)
	}
	if err != nil {
		return "", err
	}

	env := plan.Env
	if plan.CompactAt != 0 {
		if name, value, ok := h.CompactAtEnv(plan.CompactAt); ok {
			env = make(map[string]string, len(plan.Env)+1)
			maps.Copy(env, plan.Env)
			env[name] = value
		}
	}

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, k := range sortedKeys(env) {
		fmt.Fprintf(&b, "export %s=%s\n", k, shQuote(env[k]))
	}
	fmt.Fprintf(&b, "export %s=$$\n", HarnessPIDEnv)
	b.WriteString("exec")
	for _, a := range argv {
		if a.Literal {
			fmt.Fprintf(&b, " %s", a.Value)
		} else {
			fmt.Fprintf(&b, " %s", shQuote(a.Value))
		}
	}
	b.WriteString("\n")
	return b.String(), nil
}

// shQuote returns s as one POSIX shell word: single-quoted, with each
// embedded single quote closed, escaped, and reopened.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sortedKeys returns the keys of m in sorted order, so that generated
// scripts do not change from one run to the next only because a map
// iterated in a different order.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// DefaultBackend returns the [Backend] for this machine. [backendEnvVar]
// (ACS_BACKEND), when set, picks it directly: "cmux", "terminal" or "none"
// (see [NoneBackend]); any other value is an error. With it unset,
// DefaultBackend chooses cmux if it is on PATH, a plain terminal otherwise —
// except inside a test binary ([testing.Testing]), where it returns a
// backend that refuses every operation with a clear message, so that a test
// which forgot to set a fake [Backend] or ACS_BACKEND=none fails loudly
// instead of opening a real window. acs spawn and agent.spawn share this
// choice.
func DefaultBackend() (Backend, error) {
	return chooseBackend(lookPath, os.Getenv, testing.Testing)
}

// chooseSpawnBackend returns [Project.spawnBackend] if a test set it,
// [DefaultBackend] otherwise, for the agent.spawn action.
func (p *Project) chooseSpawnBackend() (Backend, error) {
	if p.spawnBackend != nil {
		return p.spawnBackend, nil
	}
	return DefaultBackend()
}

// chooseBackend is [DefaultBackend]'s implementation, with lookPath, getenv
// and isTest as parameters so that a test can fake each of them. getenv's
// [backendEnvVar] value wins outright when it is one of "cmux", "terminal"
// or [NoneBackendName]; any other non-empty value is an error. With it
// empty, isTest() (ordinarily [testing.Testing]) picks a [guardBackend]
// over the machine's own automatic choice.
func chooseBackend(lookPath func(string) (string, error), getenv func(string) string, isTest func() bool) (Backend, error) {
	switch v := getenv(backendEnvVar); v {
	case "":
		// no override: choose automatically, below.
	case "cmux":
		return NewCmuxBackend(), nil
	case "terminal":
		return NewTerminalBackend(), nil
	case NoneBackendName:
		return NewNoneBackend(), nil
	default:
		return nil, fmt.Errorf("%s=%q is not known (known: cmux, terminal, %s)", backendEnvVar, v, NoneBackendName)
	}
	if isTest() {
		return guardBackend{}, nil
	}
	if _, err := lookPath("cmux"); err == nil {
		return NewCmuxBackend(), nil
	}
	return NewTerminalBackend(), nil
}
