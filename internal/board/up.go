package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/ditrytus/acs/internal/profile"
)

// DashboardAgent names the dashboard in the output of [Project.Up], and
// gives the title of its window: the project's session title scheme, with
// this name where a session has its agent type.
const DashboardAgent = "dashboard"

// UpOptions are the choices of [Project.Up].
type UpOptions struct {
	// DryRun decides every line and changes nothing: no event, no start,
	// no close, no message.
	DryRun bool

	// All brings back also the sessions of the roles that do not own their
	// task now.
	All bool

	// Dashboard describes the dashboard to bring up, nil to leave it out.
	Dashboard *UpDashboard

	// Otel describes the trace exporter to bring up, nil to leave it out.
	Otel *UpOtel

	// Relay describes the relay to bring up, nil to leave it out.
	Relay *UpRelay
}

// An UpRelay tells [Project.Up] how to start `acs relay` for the project.
type UpRelay struct {
	// Command is the program that runs `relay`: the acs binary.
	Command string
}

// OtelAgent names the trace exporter in the output of [Project.Up], and
// gives the name of its tab in the project's workspace.
const OtelAgent = "otel"

// An UpOtel tells [Project.Up] how to find and start `acs otel` for the
// project.
type UpOtel struct {
	// Command is the program that runs `otel`: the acs binary.
	Command string
	// Configured is false when no OTLP endpoint is set: the exporter has
	// nothing to send to, and Up skips it.
	Configured bool
	// Env holds the OTEL_* variables of the shell that ran `acs up`, as
	// NAME=value. A tab that a terminal backend opens does not inherit that
	// shell, so the launcher script sets them.
	Env []string
}

// An UpDashboard tells [Project.Up] how to find and start the dashboard of
// the project.
type UpDashboard struct {
	// Command is the program that runs `dashboard`: the acs binary.
	Command string
	// Port is the port that the dashboard of the project listens on.
	Port int
	// Alive reports whether the dashboard of the project answers on Port,
	// wherever it was started.
	Alive func(ctx context.Context) bool
}

// An UpLine is the outcome of [Project.Up] for one member of the set.
type UpLine struct {
	Agent   string // the agent type, or [DashboardAgent]
	Task    string // the task ID, "" for a project session and the dashboard
	Outcome string // one of the UpOutcome values, with its reason when it has one
	Failed  bool
}

// What an [UpLine] says about a member.
const (
	UpStarted = "started"
	UpAlive   = "alive"
	UpWoken   = "woken"
	UpResumed = "resumed"
	UpFresh   = "started fresh: "
	UpSkipped = "skipped: "
	UpFailed  = "failed: "
)

// upLeftOut is the reason of a session that [Project.Up] leaves out.
const upLeftOut = "comes back when the task moves to it"

// withReason adds the reason of a decision to an outcome: "alive (process
// 1234)". An outcome with no reason stays as it is.
func withReason(outcome, reason string) string {
	if reason == "" {
		return outcome
	}
	return outcome + " (" + reason + ")"
}

// withWarning adds the warning of a start to an outcome. An outcome of a
// start with no warning stays as it is.
func withWarning(outcome, warning string) string {
	if warning == "" {
		return outcome
	}
	return outcome + ", warning: " + warning
}

// String gives the line as `acs up` prints it: what the member is, then the
// outcome.
func (l UpLine) String() string {
	return fmt.Sprintf("%s: %s", l.name(), l.Outcome)
}

func (l UpLine) name() string {
	if l.Task != "" {
		return sessionTitle(l.Task, l.Agent)
	}
	return l.Agent
}

// An upMember is one session of the set that [Project.Up] brings up.
type upMember struct {
	agent string
	task  string // "" for a project session
}

// Up brings back the sessions of the project that acs did not close and that
// are needed now, the dashboard, the trace exporter and the relay, in one
// pass. It applies the decision of
// [decideSession] to each member, under the same spawn lock as
// [Project.Start] and [Project.Spawn]. For each member that it does not leave
// out:
//
//   - A session that runs is left alone. It is woken, with the pointer of a
//     resumed session, when it has work now and has started no turn since it
//     came up: the backend resumed it, and nobody gave it work.
//   - A dead session is resumed in a new window at the same place. It gets
//     the pointer only when it has work now; an idle one gets no message,
//     so it costs nothing until it is needed.
//   - A dead session with no harness session ID is started fresh when it
//     has work now, and skipped otherwise.
//
// A dead session of a task is left out when its agent type does not own the
// status of the task ([Project.upOwner]) and opts.All is false. Up records
// that such a session ended, so that no view shows it as alive. A session
// that never sent a start event has no end to record; it stays as it was.
// The next move that needs a session that was left out resumes it when the
// log holds its harness session ID, and starts a fresh one when it does not.
//
// The set is the coordinator, always; every other project-scope agent type
// whose last session acs did not close; and, for every task that is not in a
// done-category status, every agent type whose last session on it acs did
// not close. The order is the task sessions by priority, the project agents,
// the coordinator last, so that it reads a board on which everything is up,
// and the dashboard.
//
// A session has work now when its agent type owns the current status of its
// task, or when it is a project agent with watch: true; the coordinator
// always does. One failure does not stop the rest: its line says so, and
// every line goes to emit as it is decided. Up is for a human only.
func (p *Project) Up(ctx context.Context, a Actor, b Backend, opts UpOptions, emit func(UpLine)) ([]UpLine, error) {
	if !a.IsHuman() {
		return nil, errors.New("for a human only; an agent's own shell must not start sessions")
	}
	s, err := p.State()
	if err != nil {
		return nil, err
	}

	var lines []UpLine
	add := func(l UpLine) {
		lines = append(lines, l)
		if emit != nil {
			emit(l)
		}
	}
	members, err := p.upMembers(s)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		add(p.upMember(ctx, a, b, m, opts))
	}
	if opts.Dashboard != nil {
		add(p.upDashboard(ctx, b, *opts.Dashboard, opts.DryRun))
	}
	if opts.Otel != nil {
		add(p.upOtel(ctx, b, *opts.Otel, opts.DryRun))
	}
	if opts.Relay != nil {
		add(p.upRelay(ctx, b, *opts.Relay, opts.DryRun))
	}
	return lines, nil
}

// upMembers lists the sessions that [Project.Up] decides on, in the order it
// decides them.
func (p *Project) upMembers(s *State) ([]upMember, error) {
	var members []upMember

	tasks := make([]*Task, 0, len(s.Order))
	for _, id := range s.Order {
		t := s.Tasks[id]
		if p.Profile.Workflows[t.Workflow].Statuses[t.Status].Category == profile.CategoryDone {
			continue
		}
		tasks = append(tasks, t)
	}
	slices.SortStableFunc(tasks, comparePriority)
	for _, t := range tasks {
		for _, agent := range p.taskSessionAgents(t) {
			if p.decideTask(t, agent).Kind != sessionNone {
				members = append(members, upMember{agent: agent, task: t.ID})
			}
		}
	}

	events, err := s.ProjectEvents()
	if err != nil {
		return nil, err
	}
	for _, agent := range p.Profile.ProjectScopeAgentOrder() {
		if agent == profile.ActorCoordinator {
			continue
		}
		if p.decide(events, agent).Kind != sessionNone {
			members = append(members, upMember{agent: agent})
		}
	}
	return append(members, upMember{agent: profile.ActorCoordinator}), nil
}

// taskSessionAgents returns, sorted, the task-scope agent types that have a
// session on t in the log.
func (p *Project) taskSessionAgents(t *Task) []string {
	seen := map[string]bool{}
	for _, sp := range t.facts.spawnRecords() {
		seen[sp.Agent] = true
	}
	for _, hs := range t.hooks.sessions() {
		seen[hs.agent] = true
	}
	var agents []string
	for agent := range seen {
		if a, ok := p.Profile.Agents[agent]; ok && !a.IsProjectScope() {
			agents = append(agents, agent)
		}
	}
	slices.Sort(agents)
	return agents
}

// upOwner returns the agent type whose session on t [Project.Up] brings back,
// "" for none. An interrupt status counts as the status that the task returns
// to. Any other frozen status has no such agent type.
func (p *Project) upOwner(t *Task) string {
	w := p.Profile.Workflows[t.Workflow]
	st := w.Statuses[t.Status]
	switch {
	case st.Interrupt != "":
		return w.Statuses[t.ReturnTo].Owner
	case st.Category == profile.CategoryFrozen:
		return ""
	}
	return st.Owner
}

// hasWork reports whether the session of m has work now, in the state s.
func (p *Project) hasWork(s *State, m upMember) bool {
	if m.task == "" {
		return m.agent == profile.ActorCoordinator || p.Profile.Agents[m.agent].Watch
	}
	t := s.Tasks[m.task]
	// A task that waits has nothing for its session to do.
	return p.Profile.Workflows[t.Workflow].Statuses[t.Status].Owner == m.agent && len(p.HeldBy(t)) == 0
}

// upMember decides on one session and carries the decision out, under the
// spawn lock of the session. A failure is the outcome of its line.
func (p *Project) upMember(ctx context.Context, a Actor, b Backend, m upMember, opts UpOptions) UpLine {
	line := UpLine{Agent: m.agent, Task: m.task}
	err := withSpawnLock(p.Root, m.task, m.agent, func() error {
		var err error
		line.Outcome, err = p.upSession(ctx, a, b, m, opts)
		return err
	})
	if err != nil {
		line.Outcome, line.Failed = UpFailed+err.Error(), true
	}
	return line
}

// upSession is the work that [Project.upMember] does under the lock.
func (p *Project) upSession(ctx context.Context, a Actor, b Backend, m upMember, opts UpOptions) (string, error) {
	dry := opts.DryRun
	s, err := p.State()
	if err != nil {
		return "", err
	}
	var (
		plan SpawnPlan
		t    *Task
	)
	var d sessionDecision
	if m.task != "" {
		if t, err = s.Task(m.task); err != nil {
			return "", err
		}
		d = p.decideTask(t, m.agent)
	} else {
		events, err := s.ProjectEvents()
		if err != nil {
			return "", err
		}
		d = p.decide(events, m.agent)
	}
	if !opts.All && t != nil && d.Kind == sessionDead && p.upOwner(t) != m.agent {
		if !dry {
			if err := p.recordGone(t.ID, m.agent, d.Hook); err != nil {
				return "", err
			}
		}
		return UpSkipped + upLeftOut, nil
	}
	work := p.hasWork(s, m)

	var message string
	if work {
		message = projectRestoreMessage
		if t != nil {
			message = restoredMessage + " " + wakePointer(t.ID, t.Status)
		}
	}

	switch d.Kind {
	case sessionAlive:
		if !work || d.Hook == nil || d.Hook.turned {
			return withReason(UpAlive, d.Reason), nil
		}
		if dry {
			return UpWoken, nil
		}
		return p.upWake(ctx, b, m, t, d, message)
	case sessionDead:
		if d.SessionID == "" && !work {
			return UpSkipped + fmt.Sprintf("its session is dead (%s) and the log holds no harness session ID; the next move that needs it starts one", d.Reason), nil
		}
	case sessionNone:
		if !work {
			return UpSkipped + "it has no session and no work now", nil
		}
	}

	if t != nil {
		cwd, err := p.taskCwd(t, m.agent)
		if err != nil {
			return "", err
		}
		plan, err = p.planTaskSession(t, m.agent, cwd, "")
		if err != nil {
			return "", err
		}
	} else if plan, err = p.PlanStart(m.agent, ""); err != nil {
		return "", err
	}

	resumes := d.Kind == sessionDead && d.SessionID != "" && p.canResume(plan)
	switch {
	case dry && resumes:
		return withReason(UpResumed, d.Reason), nil
	case dry:
		return UpFresh + p.freshReason(d), nil
	}

	res, err := p.startOrRevive(ctx, a, b, m.task, plan, s, d, message, SpawnResult{Plan: plan, Backend: b.Name()})
	if err != nil {
		return "", err
	}
	if res.Resumed {
		return withWarning(withReason(UpResumed, d.Reason), res.Warning), nil
	}
	reason := res.Note
	if reason == "" {
		reason = p.freshReason(d)
	}
	return withWarning(UpFresh+reason, res.Warning), nil
}

// canResume reports whether the harness of plan can continue a session.
func (p *Project) canResume(plan SpawnPlan) bool {
	plan.ResumeSessionID = "probe"
	_, err := launcherScript(plan)
	return err == nil
}

// freshReason says why a session starts fresh.
func (p *Project) freshReason(d sessionDecision) string {
	switch {
	case d.Kind == sessionNone:
		return "it has no session on the log"
	case d.SessionID == "":
		return fmt.Sprintf("its session is dead (%s) and the log holds no harness session ID", d.Reason)
	}
	return fmt.Sprintf("its session is dead (%s) and the harness cannot resume it", d.Reason)
}

// upWake types message into the live session of m, such as one that the backend
// resumed and nobody woke, and waits for the turn that it starts.
func (p *Project) upWake(ctx context.Context, b Backend, m upMember, t *Task, d sessionDecision, message string) (string, error) {
	place := p.projectPlace(m.agent)
	if t != nil {
		place = p.taskPlace(t, m.agent)
	}
	ref := d.Ref
	if ref == "" {
		found, ok, err := b.Find(ctx, place)
		if err != nil {
			return "", fmt.Errorf("looking for the session: %w", err)
		}
		if !ok {
			return "", errors.New("the log has no window for the session and the backend finds none")
		}
		ref = found
	}
	seen, err := p.deliverWake(b, ref, place, m.agent, m.task, message)
	switch {
	case err != nil:
		return "", err
	case !seen:
		return "", fmt.Errorf("wake not confirmed within %s", p.wakeTimeout())
	}
	return UpWoken, nil
}

// upDashboard leaves the dashboard alone when it answers, and otherwise
// closes the window that has its title, if there is one, and starts a new
// one that runs `acs dashboard`.
func (p *Project) upDashboard(ctx context.Context, b Backend, d UpDashboard, dry bool) UpLine {
	line := UpLine{Agent: DashboardAgent}
	if d.Alive != nil && d.Alive(ctx) {
		line.Outcome = UpAlive
		return line
	}
	reason := fmt.Sprintf("it does not answer on port %d", d.Port)
	if dry {
		line.Outcome = UpFresh + reason
		return line
	}
	warning, err := p.startDashboard(ctx, b, d)
	if err != nil {
		line.Outcome, line.Failed = UpFailed+err.Error(), true
		return line
	}
	line.Outcome = withWarning(UpFresh+reason, warning)
	return line
}

func (p *Project) startDashboard(ctx context.Context, b Backend, d UpDashboard) (warning string, err error) {
	name := fmt.Sprintf("acs-%s-%s", p.Config.Name, DashboardAgent)
	body := fmt.Sprintf("#!/bin/sh\nexport ACS_BOARD=%s\nexec %s %s\n", shQuote(p.Root), shQuote(d.Command), DashboardAgent)
	return p.startProjectTab(ctx, b, DashboardAgent, name, body, 0o644)
}

// upRelay leaves the relay alone while one runs for the board, wherever it was
// started, and otherwise starts one in its tab.
func (p *Project) upRelay(ctx context.Context, b Backend, r UpRelay, dry bool) UpLine {
	line := UpLine{Agent: RelayAgent}
	_, live, err := p.LiveRelay()
	switch {
	case err != nil:
		line.Outcome, line.Failed = UpFailed+err.Error(), true
	case live:
		line.Outcome = UpAlive
	case dry:
		line.Outcome = "would start"
	default:
		name := fmt.Sprintf("acs-%s-%s", p.Config.Name, RelayAgent)
		body := fmt.Sprintf("#!/bin/sh\nexec %s -C %s %s\n", shQuote(r.Command), shQuote(p.Root), RelayAgent)
		if warning, err := p.startProjectTab(ctx, b, RelayAgent, name, body, 0o644); err != nil {
			line.Outcome, line.Failed = UpFailed+err.Error(), true
		} else {
			line.Outcome = withWarning(UpStarted, warning)
		}
	}
	return line
}

// startProjectTab closes the window that has the title of agent, if there
// is one, and starts a new one that runs the launcher script body. It returns
// the [StartResult.Warning] of the start. The log holds no reference of such a
// tab, so a tab that could not be named is not found, and not closed, by the
// next call.
func (p *Project) startProjectTab(ctx context.Context, b Backend, agent, name, body string, mode os.FileMode) (warning string, err error) {
	place := p.projectPlace(agent)
	if placer, ok := b.(Placer); ok {
		titled, err := placer.Titled(ctx, place)
		if err != nil {
			return "", fmt.Errorf("looking for the %s window: %w", agent, err)
		}
		for _, w := range titled {
			if _, err := b.Close(ctx, w.Ref, place); err != nil {
				return "", fmt.Errorf("closing the %s window %s: %w", agent, w.Ref, err)
			}
		}
	} else if ref, found, err := b.Find(ctx, place); err != nil {
		return "", fmt.Errorf("looking for the %s window: %w", agent, err)
	} else if found {
		if _, err := b.Close(ctx, ref, place); err != nil {
			return "", fmt.Errorf("closing the %s window %s: %w", agent, ref, err)
		}
	}

	s, err := p.State()
	if err != nil {
		return "", err
	}
	script, err := p.writeLauncher(name, body, mode)
	if err != nil {
		return "", err
	}
	plan := SpawnPlan{Place: place, SessionName: name, Agent: agent, Cwd: p.Root, ScriptFile: script}
	plan.Group, plan.Anchor, plan.GroupMembers = p.groupPlan(b, s)
	started, err := p.startTab(ctx, b, "", plan)
	return started.Warning, err
}

// writeLauncher writes the launcher script called name under [PromptDir]
// and returns its path.
func (p *Project) writeLauncher(name, body string, mode os.FileMode) (string, error) {
	script := filepath.Join(p.Root, PromptDir, name+".sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		return "", err
	}
	if err := os.Remove(script); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.WriteFile(script, []byte(body), mode); err != nil {
		return "", err
	}
	if err := os.Chmod(script, mode); err != nil {
		return "", err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return "", err
	}
	return script, nil
}

// upOtel leaves the exporter alone when a process of it runs for the
// project, and otherwise starts one.
func (p *Project) upOtel(ctx context.Context, b Backend, o UpOtel, dry bool) UpLine {
	line := UpLine{Agent: OtelAgent}
	switch {
	case !o.Configured:
		line.Outcome = UpSkipped + "not configured"
	case p.otelRunning():
		line.Outcome = UpAlive
	case dry:
		line.Outcome = "would start"
	default:
		if warning, err := p.startOtel(ctx, b, o); err != nil {
			line.Outcome, line.Failed = UpFailed+err.Error(), true
		} else {
			line.Outcome = withWarning(UpStarted, warning)
		}
	}
	return line
}

// otelRunning reports whether an `acs otel` process that follows the log of
// the project runs, wherever it was started. It finds the process by the
// process ID that the exporter recorded, by its arguments, "-C ROOT otel",
// and by the launcher script, which names the process before it execs.
func (p *Project) otelRunning() bool {
	procs, err := p.processTable()
	if err != nil {
		return false
	}
	script := p.otelScript()
	recorded := p.readOtelPID()
	for _, proc := range procs {
		f := strings.Fields(proc.Args)
		if proc.PID == recorded && slices.Contains(f, OtelAgent) && !slices.Contains(f, "--once") {
			return true
		}
		if i := slices.Index(f, "-C"); i >= 0 && i+2 < len(f) && f[i+1] == p.Root && f[i+2] == OtelAgent && !slices.Contains(f, "--once") {
			return true
		}
		if len(f) == 2 && f[0] == "sh" && f[1] == script {
			return true
		}
	}
	return false
}

func (p *Project) otelScript() string {
	return filepath.Join(p.Root, PromptDir, fmt.Sprintf("acs-%s-%s.sh", p.Config.Name, OtelAgent))
}

// startOtel starts `acs otel` in the otel tab of the project's workspace and
// returns the warning of the start. The none backend has no tabs: the process
// then runs detached.
func (p *Project) startOtel(ctx context.Context, b Backend, o UpOtel) (warning string, err error) {
	var body strings.Builder
	body.WriteString("#!/bin/sh\n")
	for _, kv := range o.Env {
		name, value, _ := strings.Cut(kv, "=")
		fmt.Fprintf(&body, "export %s=%s\n", name, shQuote(value))
	}
	fmt.Fprintf(&body, "exec %s -C %s %s\n", shQuote(o.Command), shQuote(p.Root), OtelAgent)
	name := fmt.Sprintf("acs-%s-%s", p.Config.Name, OtelAgent)
	if b.Name() != NoneBackendName {
		return p.startProjectTab(ctx, b, OtelAgent, name, body.String(), 0o600)
	}
	script, err := p.writeLauncher(name, body.String(), 0o600)
	if err != nil {
		return "", err
	}
	logFile, err := os.OpenFile(filepath.Join(p.Root, PromptDir, name+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer logFile.Close()
	cmd := exec.Command("sh", script)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	return "", cmd.Process.Release()
}
