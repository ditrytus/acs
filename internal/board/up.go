package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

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

	// Dashboard describes the dashboard to bring up, nil to leave it out.
	Dashboard *UpDashboard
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
	UpAlive   = "alive"
	UpWoken   = "woken"
	UpResumed = "resumed"
	UpFresh   = "started fresh: "
	UpSkipped = "skipped: "
	UpFailed  = "failed: "
)

// withReason adds the reason of a decision to an outcome: "alive (process
// 1234)". An outcome with no reason stays as it is.
func withReason(outcome, reason string) string {
	if reason == "" {
		return outcome
	}
	return outcome + " (" + reason + ")"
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

// Up brings back every session of the project that acs did not close, and
// the dashboard, in one pass. It applies the decision of [decideSession] to
// each member, under the same spawn lock as [Project.Start] and
// [Project.Spawn]:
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
		return nil, errors.New("acs up is for a human only; an agent's own shell must not start sessions")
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
	for _, m := range p.upMembers(s) {
		add(p.upMember(ctx, a, b, m, opts.DryRun))
	}
	if opts.Dashboard != nil {
		add(p.upDashboard(ctx, b, *opts.Dashboard, opts.DryRun))
	}
	return lines, nil
}

// upMembers lists the sessions that [Project.Up] decides on, in the order it
// decides them.
func (p *Project) upMembers(s *State) []upMember {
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
			if p.decide(t.Events, agent).Kind != sessionNone {
				members = append(members, upMember{agent: agent, task: t.ID})
			}
		}
	}

	events := projectEvents(s.Events)
	for _, agent := range p.Profile.ProjectScopeAgentOrder() {
		if agent == profile.ActorCoordinator {
			continue
		}
		if p.decide(events, agent).Kind != sessionNone {
			members = append(members, upMember{agent: agent})
		}
	}
	return append(members, upMember{agent: profile.ActorCoordinator})
}

// taskSessionAgents returns, sorted, the task-scope agent types that have a
// session on t in the log.
func (p *Project) taskSessionAgents(t *Task) []string {
	seen := map[string]bool{}
	for _, sp := range spawnRecords(t.Events) {
		seen[sp.Agent] = true
	}
	for _, hs := range hookSessions(t.Events) {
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

// hasWork reports whether the session of m has work now, in the state s.
func (p *Project) hasWork(s *State, m upMember) bool {
	if m.task == "" {
		return m.agent == profile.ActorCoordinator || p.Profile.Agents[m.agent].Watch
	}
	t := s.Tasks[m.task]
	return p.Profile.Workflows[t.Workflow].Statuses[t.Status].Owner == m.agent
}

// upMember decides on one session and carries the decision out, under the
// spawn lock of the session. A failure is the outcome of its line.
func (p *Project) upMember(ctx context.Context, a Actor, b Backend, m upMember, dry bool) UpLine {
	line := UpLine{Agent: m.agent, Task: m.task}
	err := withSpawnLock(p.Root, m.task, m.agent, func() error {
		var err error
		line.Outcome, err = p.upSession(ctx, a, b, m, dry)
		return err
	})
	if err != nil {
		line.Outcome, line.Failed = UpFailed+err.Error(), true
	}
	return line
}

// upSession is the work that [Project.upMember] does under the lock.
func (p *Project) upSession(ctx context.Context, a Actor, b Backend, m upMember, dry bool) (string, error) {
	s, err := p.State()
	if err != nil {
		return "", err
	}
	var (
		plan   SpawnPlan
		events = projectEvents(s.Events)
		t      *Task
	)
	if m.task != "" {
		if t, err = s.Task(m.task); err != nil {
			return "", err
		}
		events = t.Events
	}
	d := p.decide(events, m.agent)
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
		return withReason(UpResumed, d.Reason), nil
	}
	reason := res.Note
	if reason == "" {
		reason = p.freshReason(d)
	}
	return UpFresh + reason, nil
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

// upWake types message into the live session of m, which the backend resumed and
// nobody woke, and waits for the turn that it starts.
func (p *Project) upWake(ctx context.Context, b Backend, m upMember, t *Task, d sessionDecision, message string) (string, error) {
	place := p.projectPlace(m.agent)
	if t != nil {
		place = taskPlace(t, m.agent)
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
	if err := p.startDashboard(ctx, b, d); err != nil {
		line.Outcome, line.Failed = UpFailed+err.Error(), true
		return line
	}
	line.Outcome = UpFresh + reason
	return line
}

func (p *Project) startDashboard(ctx context.Context, b Backend, d UpDashboard) error {
	place := p.projectPlace(DashboardAgent)
	if placer, ok := b.(Placer); ok {
		titled, err := placer.Titled(ctx, place)
		if err != nil {
			return fmt.Errorf("looking for the dashboard's window: %w", err)
		}
		for _, w := range titled {
			if _, err := b.Close(ctx, w.Ref, place); err != nil {
				return fmt.Errorf("closing the dashboard's window %s: %w", w.Ref, err)
			}
		}
	} else if ref, found, err := b.Find(ctx, place); err != nil {
		return fmt.Errorf("looking for the dashboard's window: %w", err)
	} else if found {
		if _, err := b.Close(ctx, ref, place); err != nil {
			return fmt.Errorf("closing the dashboard's window %s: %w", ref, err)
		}
	}

	s, err := p.State()
	if err != nil {
		return err
	}
	name := fmt.Sprintf("acs-%s-%s", p.Config.Name, DashboardAgent)
	script := filepath.Join(p.Root, PromptDir, name+".sh")
	body := fmt.Sprintf("#!/bin/sh\nexport ACS_BOARD=%s\nexec %s %s\n", shQuote(p.Root), shQuote(d.Command), DashboardAgent)
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	plan := SpawnPlan{Title: place.String(), Place: place, SessionName: name, Agent: DashboardAgent, Cwd: p.Root, ScriptFile: script}
	plan.Group, plan.Anchor, plan.GroupMembers = p.groupPlan(b, s)
	_, err = b.Start(ctx, plan)
	return err
}
