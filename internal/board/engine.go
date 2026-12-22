package board

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// ErrNotImplemented identifies a profile feature that the engine parses but
// cannot do at this time. The engine refuses the operation. It does not skip
// the feature, because a skipped check looks the same as a correct check.
var ErrNotImplemented = errors.New("not implemented yet")

// State returns the current state of the project. After [Project.KeepState],
// it reads the log again only if the log changed since the state that the
// project kept.
func (p *Project) State() (*State, error) {
	if p.kept == nil {
		return p.read()
	}
	// The version comes before the read, so an event added between the two
	// makes the kept state out of date, never wrongly current.
	v, err := p.Log.Version()
	if err != nil {
		return nil, p.explain(err)
	}
	if s := p.kept.current(v); s != nil {
		return s, nil
	}
	s, err := p.read()
	if err != nil {
		return nil, err
	}
	p.kept.set(s, v)
	return s, nil
}

// read returns the state of the log as it is now. It starts from the saved
// state and reads only the events after it, when the file and the log agree
// ([Project.savedToStartFrom]), and reads the whole log otherwise. After the
// read, with no lock held, a project that reads the saved state writes a new
// one when it is due ([Project.saveState]). `acs check` does not, so that a
// read does not write over the file that it is about to compare.
func (p *Project) read() (*State, error) {
	saved := p.savedToStartFrom()
	if saved.state != nil {
		tail, cover, fits, err := p.Log.ReadFrom(saved.cover)
		if err == nil && fits {
			if s, err := p.advance(saved.state, tail); err == nil {
				p.saveState(s, cover, false)
				return s, nil
			}
		}
	}
	events, cover, _, err := p.Log.ReadFrom(eventlog.Cover{})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.fold(events)
	if err != nil {
		return nil, err
	}
	if p.fromSaved && len(events) > 0 {
		p.saveState(s, cover, saved.unusable || saved.state != nil)
	}
	return s, nil
}

// fold returns the state that the events make. It also makes sure that the
// workflow and the status of each task are in the profile, because a profile
// edit can remove them.
func (p *Project) fold(events []eventlog.Event) (*State, error) {
	if p.onFold != nil {
		p.onFold()
	}
	s, err := Fold(events)
	if err != nil {
		return nil, p.explainFold(err)
	}
	if err := p.settleTasks(s, s.Order); err != nil {
		return nil, err
	}
	return s, nil
}

// settleTasks runs [Project.settle] on the tasks of s that ids name, and
// returns one error for all that the profile does not agree with. An ID that
// names no task is passed over.
func (p *Project) settleTasks(s *State, ids []string) error {
	var errs []error
	for _, id := range ids {
		t := s.Tasks[id]
		if t == nil {
			continue
		}
		if err := p.settle(t); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("the log does not agree with the profile: %w", errors.Join(errs...))
	}
	return nil
}

// settle gives t the current name of its workflow and the spawn statuses that
// its sessions need, and returns an error when the profile has no such
// workflow, or the workflow has no such status. It gives the same result when
// it runs again on a task that it settled.
func (p *Project) settle(t *Task) error {
	current, ok := p.Profile.CurrentWorkflow(t.Workflow)
	if !ok {
		return fmt.Errorf("task %s uses workflow %q, which profile %s does not have", t.ID, t.Workflow, p.Profile.Name)
	}
	t.Workflow = current
	w := p.Profile.Workflows[current]
	ownSpawnStatuses(t, w)
	if _, ok := w.Statuses[t.Status]; !ok {
		return fmt.Errorf("task %s is in status %q, which workflow %s does not have", t.ID, t.Status, t.Workflow)
	}
	return nil
}

// ownSpawnStatuses makes the SpawnStatus of each session of t a status that
// its agent owns in w, or "", from the status that the log recorded. It does
// not read the SpawnStatus that an earlier call set, so a change of w gives
// the same result as a fold under w. [Project.Up] resumes or replaces a session
// while another role has the task, and the log then records that role's
// status. Such a session takes the SpawnStatus of the session of its agent
// before it.
func ownSpawnStatuses(t *Task, w *profile.Workflow) {
	latest := map[string]string{}
	for i := range t.Sessions {
		s := &t.Sessions[i]
		s.SpawnStatus = s.recordedSpawnStatus
		if w.Statuses[s.SpawnStatus].Owner != s.Agent {
			s.SpawnStatus = latest[s.Agent]
		}
		latest[s.Agent] = s.SpawnStatus
	}
}

// explainFold adds the physical BOARD.log line number to a [*FoldError]
// that [Fold] returned, by looking up its Seq, so a human can jump straight
// to the line that broke the fold instead of only reading its sequence
// number. It returns err unchanged if it is not a [*FoldError], or if the
// line number cannot be found: the sequence and the type it already names
// still say why.
func (p *Project) explainFold(err error) error {
	var fe *FoldError
	if !errors.As(err, &fe) {
		return err
	}
	line, lerr := p.Log.LineNumber(fe.Seq)
	if lerr != nil {
		return err
	}
	return fmt.Errorf("%w (BOARD.log line %d)", err, line)
}

// explain adds the command that fixes a missing log.
func (p *Project) explain(err error) error {
	if errors.Is(err, eventlog.ErrNoLog) {
		return fmt.Errorf("%w; use acs init to start a project, or acs restore to get its log", err)
	}
	return err
}

// transact is [Project.transactTimeout] with no time limit.
func (p *Project) transact(fn func(s *State) ([]eventlog.Event, error)) ([]eventlog.Event, error) {
	return p.transactTimeout(0, fn)
}

// transactTimeout wraps [eventlog.Log.TransactFrom]: it makes the state of the
// log, from the saved state and the events after it ([Project.advance]) or else
// with [Project.fold], and calls fn with that state, so fn does not
// fold the same events again. Once fn returns the events to append, it applies
// each of them, in order, to that same state — the same check [Fold] would make
// once BOARD.log held the line, run before the line exists — and refuses to
// write anything that does not agree with it. This is the one place that
// guarantee lives: every write in this package goes through transactTimeout or
// [Project.transact], so no acs command can put a line into the log that the
// same binary's fold would refuse. For a state from the saved state, the
// guarantee holds while the saved state equals the fold of the log: `acs
// check`, and the witness of the wait and of the dashboard, compare the two.
// It also calls [Project.checkLiveBoard] ahead of the fold, so a development
// build refuses the write before it even reads the log.
//
// A project that [Load] loaded starts from the saved state when the file and
// the log agree. The log gives only the events after the file, under the same
// lock. When they do not agree, the transaction reads the whole log and writes
// a new saved state.
//
// A positive timeout gives up with [eventlog.ErrLockTimeout] instead of
// waiting forever for the log's exclusive lock: [Project.RecordHook] and
// [Project.RecordUnwatched] use it, so a slow writer elsewhere cannot hang
// the session a hook runs in. A timeout of zero or less waits with no limit.
//
// After [Project.KeepState], the state with the appended events is the state
// that the project keeps.
func (p *Project) transactTimeout(timeout time.Duration, fn func(s *State) ([]eventlog.Event, error)) ([]eventlog.Event, error) {
	if err := p.checkLiveBoard(); err != nil {
		return nil, err
	}
	saved := p.savedToStartFrom()
	var s *State
	var cover eventlog.Cover
	var covered, usedSaved bool
	added, err := p.Log.TransactFrom(timeout, saved.cover, func(events []eventlog.Event, fromCover bool) ([]eventlog.Event, error) {
		var err error
		usedSaved = false
		switch {
		case fromCover && saved.state == nil:
			return nil, eventlog.ErrReadWhole
		case fromCover:
			if s, err = p.advance(saved.state, events); err != nil {
				return nil, fmt.Errorf("%w: %v", eventlog.ErrReadWhole, err)
			}
			usedSaved = true
		default:
			if s, err = p.fold(events); err != nil {
				return nil, err
			}
		}
		release := s.markLogLocked()
		defer release()
		added, err := fn(s)
		if err != nil || len(added) == 0 {
			return added, err
		}
		stampWorkflow(s, added)
		return added, nil
	}, eventlog.Observer{
		Stamped: func(added []eventlog.Event) error { return p.checkAppend(s, added) },
		Done: func(v eventlog.Version) {
			if p.kept != nil {
				p.kept.set(s, v)
			}
		},
		Covered: func(c eventlog.Cover) { cover, covered = c, true },
	})
	if err == nil && covered {
		p.saveState(s, cover, saved.unusable || (saved.state != nil && !usedSaved))
	}
	return added, err
}

// stampWorkflow sets the current workflow name on the first event that a
// write adds for a task that the log records under a former name. Older
// events keep the old name; on replay the newest name wins.
func stampWorkflow(s *State, added []eventlog.Event) {
	for i := range added {
		t := s.Tasks[added[i].Subject]
		if t == nil || t.recordedWorkflow == t.Workflow {
			continue
		}
		added[i].Workflow = t.Workflow
		t.recordedWorkflow = t.Workflow
	}
}

// nextID returns the next free task ID: the project prefix and a number that
// is one more than the highest number in use.
func (p *Project) nextID(s *State) string {
	prefix := p.Config.Prefix + "-"
	highest := 0
	for id := range s.Tasks {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			if n, err := strconv.Atoi(rest); err == nil && n > highest {
				highest = n
			}
		}
	}
	return prefix + strconv.Itoa(highest+1)
}

// A NewTask is the input to [Project.CreateTask]. Priority is nil if the
// task gets no priority. Labels is the task's initial labels, by name, from
// `acs create --label` (repeatable); nil or empty means none.
type NewTask struct {
	ID        string
	Title     string
	Type      string
	BlockedBy []string
	After     []string
	StackedOn string
	Body      string
	Priority  *int
	Labels    map[string]string
}

// CreateTask records a new task in the initial status of its workflow.
// Each actor can make a task. If nt.ID is empty, the task gets the next
// free ID: the project prefix and a number. If nt.Priority is set, it must
// be 1 or more. If nt.Labels is set, it records a task.labeled event right
// after task.created; see [Project.EditTask] for the label rules.
func (p *Project) CreateTask(a Actor, nt NewTask) (*Task, error) {
	if strings.TrimSpace(nt.Title) == "" {
		return nil, errors.New("the title is empty")
	}
	if nt.Priority != nil && *nt.Priority < 1 {
		return nil, errors.New("priority must be 1 or more")
	}
	for name, value := range nt.Labels {
		if err := validateLabel(name, value); err != nil {
			return nil, err
		}
	}
	if nt.Type == "" {
		names := p.Profile.TaskTypeNames()
		if len(names) != 1 {
			return nil, fmt.Errorf("give a task type (known: %s)", strings.Join(names, ", "))
		}
		nt.Type = names[0]
	}
	w, err := p.Profile.Workflow(nt.Type)
	if err != nil {
		return nil, err
	}
	var id string
	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		id = nt.ID
		if id == "" {
			id = p.nextID(s)
		}
		if _, dup := s.Tasks[id]; dup {
			return nil, fmt.Errorf("task %s already exists", id)
		}
		if err := p.validateBlockedBy(s, id, nt.BlockedBy); err != nil {
			return nil, err
		}
		if err := p.validateAfter(s, id, nt.After); err != nil {
			return nil, err
		}
		if nt.StackedOn != "" {
			if err := p.validateStackedOn(s, id, p.Profile.WorkflowName(w), nt.Labels, nt.StackedOn); err != nil {
				return nil, err
			}
		}
		if err := dependencyCycle(s, id, nt.BlockedBy, nt.After, nt.StackedOn); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskCreated, id, TaskCreated{
			ID: id, Title: nt.Title, Type: nt.Type, Workflow: p.Profile.WorkflowName(w),
			Status: w.Initial, BlockedBy: nt.BlockedBy, After: nt.After, StackedOn: nt.StackedOn, Body: nt.Body, Priority: nt.Priority,
		})
		if err != nil {
			return nil, err
		}
		events := []eventlog.Event{e}
		if len(nt.Labels) > 0 {
			le, err := p.event(a, TypeTaskLabeled, id, TaskLabeled{Labels: nt.Labels})
			if err != nil {
				return nil, err
			}
			events = append(events, le)
		}
		return events, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.latest()
	if err != nil {
		return nil, err
	}
	return s.Task(id)
}

// A Move is the input to [Project.MoveTask].
// Transition, On and Evidence are set only by [Project.Poll]: the name of
// the transition whose probe fired, the trigger that fired it, and the
// evidence the probe printed. A caller other than Poll leaves them empty,
// and MoveTask picks the transition itself; see [Project.MoveTask].
type Move struct {
	ID         string
	To         string
	Note       string
	Force      bool
	Transition string
	On         string
	Evidence   string
	// IfSince, when set, is the SinceSeq of the task that the caller read.
	// The move is refused when the task moved after that.
	IfSince int
	// Cut, when given, lets the caller stop the checks and the scripts of
	// this move.
	Cut *Cut
	// read, when set, gives the move the state that it judges, the state that
	// it returns, and the states of the deferred returns after it. The checks
	// and the actions of the move read the board themselves.
	read stateReader
}

// errTaskMoved refuses a move whose [Move.IfSince] is out of date.
var errTaskMoved = errors.New("the task moved after the caller read it")

// MoveTask does the transition of task m.ID to status m.To.
//
// With m.Transition set, MoveTask uses exactly that transition, and refuses
// it when it does not move the task's status to m.To. Only the system can
// name a transition that has an On: [Project.Poll] names the one whose probe
// it found true. Otherwise the move is manual, and MoveTask picks among the
// transitions from the task's status to m.To that have no On — a triggered
// transition is never used for a manual move, whatever its restrict says,
// because only a poll of its trigger can make that move. None of them: the
// refusal names the transition that does fire there, and its trigger. One:
// it is used. More than one: the first, by name, whose restrict admits a;
// if none does, the refusal is the first one's.
//
// The actor must be in the restrict list of the chosen transition. A human
// can do each declared transition. If the restrict list does not name the
// human, the event records an override. Each validator must find no
// problem, except the work-in-progress limit, which never refuses a
// human's move. Only a human can set m.Force. It skips the validators, which
// are the conditions and the checks of the move. It also goes past each
// feature that the engine does not do at this time. The actions of the
// transition still run.
//
// MoveTask runs each check validator's command, then each action, before it
// takes the log lock, so a long check or action does not stop other agents
// from working. If the task's status changes while a check or an action
// runs, MoveTask refuses the move and writes nothing. If a check or an
// action fails, MoveTask still records how it ran, but refuses the move. A
// move that a trigger fires ([Move.On]) records a failed action only when its
// action or output differs from the last failure of that move since the task
// entered its status; it then writes no event of a check, and none of a passed
// action that changed nothing on the task (see [Task.changedBy]). The error
// is returned either way.
//
// A move into a done-category status also returns each task that waits on
// m.ID through a [profile.InterruptTask] interrupt, running agent.spawn for
// the status each one returns to first ([Project.planReturns]), the same as
// a transition into it would (ACS-140); the same before-the-lock timing
// applies, so a failure to spawn one waiting task's own owner never stops
// this move.
func (p *Project) MoveTask(a Actor, m Move) (*Task, error) {
	if m.Force && !a.IsHuman() {
		return nil, errors.New("only a human can force a transition")
	}
	read, latest := p.State, p.latest
	if m.read != nil {
		read, latest = m.read, m.read
	}
	s, err := read()
	if err != nil {
		return nil, p.explain(err)
	}
	t, err := s.Task(m.ID)
	if err != nil {
		return nil, err
	}
	if m.IfSince != 0 && t.SinceSeq != m.IfSince {
		return nil, fmt.Errorf("%s: %w", t.ID, errTaskMoved)
	}
	w := p.Profile.Workflows[t.Workflow]
	tr, err := p.selectTransition(w, t, m, a)
	if err != nil {
		return nil, err
	}
	override, err := checkRestrict(a, tr)
	if err != nil {
		return nil, err
	}
	var ran []CheckRan
	var failed *CheckRan
	var actionsRan []ActionRan
	var actionExtras []actionExtra
	var actionFailed *ActionRan
	var actionErr error
	if !m.Force {
		if err := p.checkTransition(s, t, tr, w.Statuses[tr.To], a); err != nil {
			return nil, err
		}
		ran, failed, err = p.runChecks(a, t, tr, m.Cut)
		if err != nil {
			return nil, err
		}
	}
	if failed == nil {
		run := tr
		if m.Force {
			run.Actions = p.knownActions(tr.Actions)
		}
		actionsRan, actionExtras, actionFailed, actionErr = p.runActions(a, t, run, m.Cut)
		if m.On != "" && !errors.Is(actionErr, ErrInterrupted) {
			for i := range actionsRan {
				actionsRan[i].On, actionsRan[i].To, actionsRan[i].Transition = m.On, m.To, tr.Name
			}
		}
	}
	var returns []returnSpawn
	if failed == nil && actionFailed == nil && w.Statuses[m.To].Category == profile.CategoryDone {
		returns = p.planReturns(s, t.ID)
	}
	sinceSeq := t.SinceSeq
	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(m.ID)
		if err != nil {
			return nil, err
		}
		if t.SinceSeq != sinceSeq {
			return nil, fmt.Errorf("%s moved to %s while a check or an action ran; the move is refused, try again", t.ID, t.Status)
		}
		repeat := m.On != "" && actionFailed != nil && t.repeatsFailure(*actionFailed)
		var added []eventlog.Event
		for _, r := range ran {
			if repeat {
				break
			}
			e, err := p.event(a, TypeCheckRan, t.ID, r)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		for _, ex := range actionExtras {
			e, err := p.event(a, ex.Type, t.ID, ex.Data)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		for i, r := range actionsRan {
			if repeat && (i == len(actionsRan)-1 || !t.changedBy(r)) {
				continue
			}
			e, err := p.event(a, TypeActionRan, t.ID, r)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		if failed != nil || actionFailed != nil {
			return added, nil
		}
		e, err := p.event(a, TypeTaskMoved, t.ID, TaskMoved{
			From: t.Status, To: m.To, Transition: tr.Name, Note: m.Note, Override: override, Forced: m.Force,
			On: m.On, Evidence: m.Evidence,
		})
		if err != nil {
			return nil, err
		}
		added = append(added, e)
		if len(returns) > 0 {
			events, err := p.appendReturns(s, returns)
			if err != nil {
				return nil, err
			}
			added = append(added, events...)
		}
		if w.Statuses[m.To].Category == profile.CategoryDone {
			sys := Actor{Name: profile.ActorSystem}
			for _, id := range s.StackedBy(t.ID) {
				if p.isDone(s, id) {
					continue
				}
				ne, err := p.event(sys, TypeTaskNoted, id, TaskNoted{Text: fmt.Sprintf("base %s reached %s", t.ID, m.To)})
				if err != nil {
					return nil, err
				}
				added = append(added, ne)
			}
			for _, id := range s.AwaitedBy(t.ID) {
				if p.isDone(s, id) || s.Tasks[id].StackedOn == t.ID {
					continue
				}
				done, remaining := p.afterProgress(s, s.Tasks[id], t.ID)
				text := fmt.Sprintf("%s reached %s; this task's after list: %d done, %d remaining", t.ID, m.To, len(done), len(remaining))
				if len(remaining) > 0 {
					text += " (" + strings.Join(remaining, ", ") + ")"
				}
				ne, err := p.event(sys, TypeTaskNoted, id, TaskNoted{Text: text})
				if err != nil {
					return nil, err
				}
				added = append(added, ne)
			}
		}
		return added, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	if failed != nil {
		return nil, checkFailedError(*failed)
	}
	if actionErr != nil {
		return nil, actionErr
	}
	if p.leavesLimit(t.Workflow, t.Status, m.To) {
		p.runDeferredReturns(read)
	}
	s, err = latest()
	if err != nil {
		return nil, err
	}
	return s.Task(m.ID)
}

// selectTransition resolves the transition that move m does from task t's
// current status, for actor a; see [Project.MoveTask].
func (p *Project) selectTransition(w *profile.Workflow, t *Task, m Move, a Actor) (profile.Transition, error) {
	if m.Transition != "" {
		tr, ok := w.Transitions.ByName[m.Transition]
		if !ok || tr.From != t.Status || tr.To != m.To {
			return profile.Transition{}, fmt.Errorf("%s: transition %q does not move %s to %s", t.ID, m.Transition, t.Status, m.To)
		}
		if tr.On != "" && a.Name != profile.ActorSystem {
			return profile.Transition{}, fmt.Errorf("%s is in %s: %s", t.ID, t.Status, triggerOnlyReason(tr))
		}
		return tr, nil
	}
	candidates := w.ManualFrom(t.Status, m.To)
	if len(candidates) == 0 {
		if triggered := triggeredBetween(w, t.Status, m.To); len(triggered) > 0 {
			return profile.Transition{}, fmt.Errorf("%s is in %s: %s", t.ID, t.Status, triggerOnlyReason(triggered[0]))
		}
		if hint := InterruptHint(w, t); hint != "" {
			return profile.Transition{}, fmt.Errorf("%s %s", t.ID, hint)
		}
		return profile.Transition{}, fmt.Errorf("%s is in %s, and the workflow has no transition to %s (possible: %s)",
			t.ID, t.Status, m.To, strings.Join(targets(w.From(t.Status)), ", "))
	}
	var firstErr error
	for _, tr := range candidates {
		if _, err := checkRestrict(a, tr); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return tr, nil
	}
	return profile.Transition{}, firstErr
}

// InterruptHint says how a task in a decision or task interrupt leaves it,
// to follow the task's ID in a sentence. It returns "" for a task in any
// other status.
func InterruptHint(w *profile.Workflow, t *Task) string {
	st, ok := w.Statuses[t.Status]
	if !ok {
		return ""
	}
	switch st.Interrupt {
	case profile.InterruptDecision:
		return fmt.Sprintf("is waiting on a decision (%s): answer it first with acs answer %s \"<text>\", which returns the task to %s; then move it.",
			t.Status, t.ID, t.ReturnTo)
	case profile.InterruptTask:
		return fmt.Sprintf("is waiting on %s to finish (%s); it returns on its own.", t.WaitingOn, t.Status)
	}
	return ""
}

// triggeredBetween returns the transitions from status from to status to
// that fire on a trigger, in [profile.Workflow.TriggeredFrom]'s priority
// order.
func triggeredBetween(w *profile.Workflow, from, to string) []profile.Transition {
	var out []profile.Transition
	for _, tr := range w.TriggeredFrom(from) {
		if tr.To == to {
			out = append(out, tr)
		}
	}
	return out
}

// triggerOnlyReason explains that tr, which fires on a trigger, is not a
// move that `acs move` can make: only a poll of the trigger, through
// [Project.Poll], makes it. tr is always profile-declared here, so it
// always has a Name (unlike the synthetic ask/answer options; see
// [checkRestrict]).
func triggerOnlyReason(tr profile.Transition) string {
	return fmt.Sprintf("%s (move to %s) fires by trigger %s; only a poll of that trigger makes this move, not acs move", tr.Name, tr.To, tr.On)
}

// A returnSpawn is one waiting task's own pre-computed agent.spawn result,
// from [Project.planReturns]: [Project.MoveTask] attaches it, under the
// log's own lock, once [Project.appendReturns] re-confirms the task is still
// exactly as planReturns found it.
type returnSpawn struct {
	taskID   string
	sinceSeq int
	ran      ActionRan
	extras   []actionExtra

	// deferReason is the limit's refusal, if the return cannot run now:
	// then no agent.spawn ran, and [Project.appendReturns] records a
	// [TaskReturnDeferred].
	deferReason string
}

// planReturns finds every task in state s that waits on blocker through a
// [profile.InterruptTask] interrupt, and runs agent.spawn for the status
// each one would return to (ACS-140): a task's automatic return from
// awaiting-task must start or wake that status's owner exactly as a
// transition into it would, the same as [Project.AnswerTask] already does
// for an explicit answer. planReturns runs before [Project.MoveTask] ever
// takes the log's own lock, because agent.spawn can be slow — a real spawn,
// not just a fold — and must never run while that lock is held; a failed
// attempt is kept on the result rather than returned as an error, so one
// waiting task's own failure never stops blocker's own move, or any other
// waiting task's own return.
func (p *Project) planReturns(s *State, blocker string) []returnSpawn {
	sys := Actor{Name: profile.ActorSystem}
	var out []returnSpawn
	for _, id := range s.Order {
		t := s.Tasks[id]
		if t.WaitingOn != blocker || t.Deferred != nil {
			continue
		}
		if err := p.wipLimit(s, t, t.ReturnTo); err != nil {
			out = append(out, returnSpawn{taskID: t.ID, sinceSeq: t.SinceSeq, deferReason: err.Error()})
			continue
		}
		ran, extras, _ := p.runAction(sys, t, "agent.spawn", profile.Transition{To: t.ReturnTo, Return: true}, nil)
		out = append(out, returnSpawn{taskID: t.ID, sinceSeq: t.SinceSeq, ran: ran, extras: extras})
		if ran.Pass {
			s = returned(s, t.ID)
		}
	}
	return out
}

// appendReturns turns each of returns into the events [Project.MoveTask]
// appends alongside its own move, once it holds the log's lock: the
// action's own action.ran (and any extra events alongside it), then, only
// once the action passed, the waiting task's own task.answered. rs.sinceSeq
// guards each one against s, the state of the log under the lock: a
// waiting task that moved on its own between [Project.planReturns] and the
// lock (a concurrent acs answer, for example) is left alone rather than
// answered on a now-stale decision — MoveTask's own triggering move is not
// refused over it, and a human or the coordinator can always retry with acs
// answer. A failed action is still recorded, so a human or the coordinator
// sees why the task is still waiting, but its own task.answered is skipped,
// the same reason a failed action refuses [Project.MoveTask]'s own primary
// move.
func (p *Project) appendReturns(s *State, returns []returnSpawn) ([]eventlog.Event, error) {
	sys := Actor{Name: profile.ActorSystem}
	var out []eventlog.Event
	for _, rs := range returns {
		wt, ok := s.Tasks[rs.taskID]
		if !ok || wt.SinceSeq != rs.sinceSeq {
			continue
		}
		if rs.deferReason != "" {
			e, err := p.event(sys, TypeTaskReturnDeferred, rs.taskID, TaskReturnDeferred{
				From: wt.Status, To: wt.ReturnTo, Reason: rs.deferReason, Auto: true,
			})
			if err != nil {
				return nil, err
			}
			out = append(out, e)
			continue
		}
		for _, ex := range rs.extras {
			e, err := p.event(sys, ex.Type, rs.taskID, ex.Data)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		e, err := p.event(sys, TypeActionRan, rs.taskID, rs.ran)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
		if !rs.ran.Pass {
			continue
		}
		e, err = p.event(sys, TypeTaskAnswered, rs.taskID, TaskAnswered{
			From: wt.Status, To: wt.ReturnTo, Auto: true,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// NoteTask records a note on a task. Each actor can add a note.
func (p *Project) NoteTask(a Actor, id, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the note is empty")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskNoted, id, TaskNoted{Text: text})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// An Edit is the input to [Project.EditTask]. Give a value for one field
// or more, or EditTask refuses the edit.
//
// SetTitle and SetBody, when set, give Title and Body as the new values.
// SetBlockedBy replaces the full blocker list with BlockedBy. An empty
// slice clears it. AddBlockedBy adds IDs to the current list, and
// RemoveBlockedBy removes IDs from it. You can set AddBlockedBy and
// RemoveBlockedBy at the same time, but not together with SetBlockedBy.
// SetAfter, AddAfter and RemoveAfter work on the after list the way the
// three blocker fields work on the blocker list.
// SetStackedOn, when set, gives StackedOn as the base task; an empty value
// clears it. SetPriority, when set, gives Priority as the new value; nil
// clears it. Label gives labels to set, by name, from `acs edit --label` (repeatable);
// Unlabel names labels to remove, from `acs edit --unlabel` (repeatable). A
// name cannot be in both.
type Edit struct {
	ID              string
	Title           string
	SetTitle        bool
	Body            string
	SetBody         bool
	BlockedBy       []string
	SetBlockedBy    bool
	AddBlockedBy    []string
	RemoveBlockedBy []string
	After           []string
	SetAfter        bool
	AddAfter        []string
	RemoveAfter     []string
	StackedOn       string
	SetStackedOn    bool
	Priority        *int
	SetPriority     bool
	Label           map[string]string
	Unlabel         []string
}

// EditTask changes the title, the body, the blockers, the priority or the
// labels of task e.ID. A change of the title, the body or the blockers
// records a task.edited event with the old and the new value of each field
// that changed; it is a content event ([isContentEvent]). A change of the
// labels records a task.labeled event carrying the task's full label map
// after the change ([TaskLabeled]); like a priority change alone, it is not
// a content event, so it does not make an approval stale. A single call to
// EditTask can record both events, or just one, depending on what changed.
//
// Any actor can edit a task in any status except one in the done category,
// which no edit changes. An edit by an actor that is not the owner of the
// status, a human included, records an override; it is the audit, not a
// gate. EditTask examines the new blockers
// the same as [Project.CreateTask] does: each must name a task, the task
// cannot be its own blocker, and no chain of blockers can return to it. If
// e.Priority is set, it must be 1 or more. Each name in e.Label or
// e.Unlabel must match [labelNamePattern], and each value in e.Label must
// have no whitespace.
func (p *Project) EditTask(a Actor, e Edit) (*Task, error) {
	touchesLabels := len(e.Label) > 0 || len(e.Unlabel) > 0
	if !e.SetTitle && !e.SetBody && !e.SetBlockedBy && len(e.AddBlockedBy) == 0 && len(e.RemoveBlockedBy) == 0 && !e.SetAfter && len(e.AddAfter) == 0 && len(e.RemoveAfter) == 0 && !e.SetStackedOn && !e.SetPriority && !touchesLabels {
		return nil, errors.New("give at least one of the title, the body, the blockers, the after list, the base task, the priority or the labels to edit")
	}
	if e.SetAfter && (len(e.AddAfter) > 0 || len(e.RemoveAfter) > 0) {
		return nil, errors.New("--after replaces the list; it cannot be combined with --add-after or --remove-after")
	}
	if e.SetBlockedBy && (len(e.AddBlockedBy) > 0 || len(e.RemoveBlockedBy) > 0) {
		return nil, errors.New("--blocked-by replaces the list; it cannot be combined with --add-blocker or --remove-blocker")
	}
	if e.SetTitle && strings.TrimSpace(e.Title) == "" {
		return nil, errors.New("the title is empty")
	}
	if e.SetPriority && e.Priority != nil && *e.Priority < 1 {
		return nil, errors.New("priority must be 1 or more")
	}
	for name, value := range e.Label {
		if err := validateLabel(name, value); err != nil {
			return nil, err
		}
	}
	for _, name := range e.Unlabel {
		if !labelNamePattern.MatchString(name) {
			return nil, fmt.Errorf("label name %q must be a lower-case word matching %s", name, labelNamePattern)
		}
		if _, dup := e.Label[name]; dup {
			return nil, fmt.Errorf("label %q is both set and unlabeled", name)
		}
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(e.ID)
		if err != nil {
			return nil, err
		}
		w := p.Profile.Workflows[t.Workflow]
		st := w.Statuses[t.Status]
		if st.Category == profile.CategoryDone {
			return nil, fmt.Errorf("%s is done; a done task is not edited", t.ID)
		}
		override := a.Name != st.Owner

		var events []eventlog.Event
		d := TaskEdited{Override: override}
		if e.SetTitle && e.Title != t.Title {
			d.Title = &TaskEditText{From: t.Title, To: e.Title}
		}
		if e.SetBody && e.Body != t.Body {
			d.Body = &TaskEditText{From: t.Body, To: e.Body}
		}
		if e.SetBlockedBy || len(e.AddBlockedBy) > 0 || len(e.RemoveBlockedBy) > 0 {
			want := e.BlockedBy
			if !e.SetBlockedBy {
				want = applyBlockerDelta(t.BlockedBy, e.AddBlockedBy, e.RemoveBlockedBy)
			}
			if err := p.validateBlockedBy(s, t.ID, want); err != nil {
				return nil, err
			}
			if !slices.Equal(want, t.BlockedBy) {
				d.BlockedBy = &TaskEditBlockedBy{From: slices.Clone(t.BlockedBy), To: slices.Clone(want)}
			}
		}
		wantAfter := t.After
		if e.SetAfter || len(e.AddAfter) > 0 || len(e.RemoveAfter) > 0 {
			wantAfter = e.After
			if !e.SetAfter {
				wantAfter = applyBlockerDelta(t.After, e.AddAfter, e.RemoveAfter)
			}
			if err := p.validateAfter(s, t.ID, wantAfter); err != nil {
				return nil, err
			}
			if !slices.Equal(wantAfter, t.After) {
				d.After = &TaskEditBlockedBy{From: slices.Clone(t.After), To: slices.Clone(wantAfter)}
			}
		}
		if e.SetStackedOn && e.StackedOn != t.StackedOn {
			if e.StackedOn != "" {
				labels := maps.Clone(t.Labels)
				if labels == nil {
					labels = map[string]string{}
				}
				maps.Copy(labels, e.Label)
				for _, name := range e.Unlabel {
					delete(labels, name)
				}
				if err := p.validateStackedOn(s, t.ID, t.Workflow, labels, e.StackedOn); err != nil {
					return nil, err
				}
			}
			d.StackedOn = &TaskEditText{From: t.StackedOn, To: e.StackedOn}
		}
		wantBlockers, wantBase := t.BlockedBy, t.StackedOn
		if d.BlockedBy != nil {
			wantBlockers = d.BlockedBy.To
		}
		if e.SetStackedOn {
			wantBase = e.StackedOn
		}
		if d.BlockedBy != nil || d.After != nil || (e.SetStackedOn && wantBase != "") {
			if err := dependencyCycle(s, t.ID, wantBlockers, wantAfter, wantBase); err != nil {
				return nil, err
			}
		}
		if e.SetPriority && !equalPriority(t.Priority, e.Priority) {
			d.Priority = &TaskEditPriority{From: t.Priority, To: e.Priority}
		}
		if d.Title != nil || d.Body != nil || d.BlockedBy != nil || d.After != nil || d.StackedOn != nil || d.Priority != nil {
			ev, err := p.event(a, TypeTaskEdited, t.ID, d)
			if err != nil {
				return nil, err
			}
			events = append(events, ev)
		}

		if touchesLabels {
			labels := maps.Clone(t.Labels)
			if labels == nil {
				labels = map[string]string{}
			}
			maps.Copy(labels, e.Label)
			for _, name := range e.Unlabel {
				delete(labels, name)
			}
			if !maps.Equal(labels, t.Labels) {
				lv, err := p.event(a, TypeTaskLabeled, t.ID, TaskLabeled{Labels: labels, Override: override})
				if err != nil {
					return nil, err
				}
				events = append(events, lv)
			}
		}

		if len(events) == 0 {
			return nil, errors.New("the edit changes nothing")
		}
		return events, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.latest()
	if err != nil {
		return nil, err
	}
	return s.Task(e.ID)
}

// validateStackedOn examines a candidate base task for task id, the same
// for [Project.CreateTask] and [Project.EditTask]: the base must exist, must
// not be id, must be in the same workflow and resolve to the same
// repository as the task (labels are the labels the task has, or gets),
// must not be in a done status, and no chain of bases can return to id.
func (p *Project) validateStackedOn(s *State, id, workflow string, labels map[string]string, base string) error {
	if base == id {
		return errors.New("a task cannot be stacked on itself")
	}
	b, err := s.Task(base)
	if err != nil {
		return fmt.Errorf("stacked on: %w", err)
	}
	if b.Workflow != workflow {
		return fmt.Errorf("stacked on: %s is in workflow %s, and %s is in %s; a stack stays in one workflow", base, b.Workflow, id, workflow)
	}
	if p.isDone(s, base) {
		return fmt.Errorf("stacked on: %s is already %s; a stack on a finished task is a stack on nothing, so use the default branch", base, b.Status)
	}
	mine, err := p.ResolveRepo(&Task{ID: id, Labels: labels})
	if err != nil {
		return err
	}
	theirs, err := p.ResolveRepo(b)
	if err != nil {
		return err
	}
	if mine.Workdir != theirs.Workdir {
		return fmt.Errorf("stacked on: %s works in another repository than %s; a stack stays in one repository", base, id)
	}
	chain := []string{id}
	for cur := base; cur != ""; cur = s.Tasks[cur].StackedOn {
		chain = append(chain, cur)
		if cur == id {
			return fmt.Errorf("stacked on: a cycle: %s", strings.Join(chain, " -> "))
		}
		if len(chain) > len(s.Tasks)+1 {
			break
		}
	}
	return nil
}

// equalPriority reports whether a and b name the same priority: both nil,
// or both set to the same number.
func equalPriority(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// applyBlockerDelta returns current with each ID in add appended, and then
// each ID in remove removed.
func applyBlockerDelta(current, add, remove []string) []string {
	out := slices.Clone(current)
	for _, id := range add {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return slices.DeleteFunc(out, func(id string) bool { return slices.Contains(remove, id) })
}

// validateBlockedBy examines a candidate blocker list for task id, the same
// as [Project.CreateTask] does: each blocker must name a task, id must not
// be in the list, and no chain of blockers can return to id.
func (p *Project) validateBlockedBy(s *State, id string, want []string) error {
	var errs []error
	for _, b := range want {
		if b == id {
			errs = append(errs, errors.New("a task cannot block on itself"))
			continue
		}
		if _, err := s.Task(b); err != nil {
			errs = append(errs, fmt.Errorf("blocked by: %w", err))
		}
	}
	if len(errs) == 0 {
		if chain, ok := blockerCycle(s, id, want); ok {
			errs = append(errs, fmt.Errorf("blocked by: a cycle: %s", strings.Join(chain, " -> ")))
		}
	}
	return errors.Join(errs...)
}

// blockerCycle follows the chain of "blocked by" edges that starts at want
// (the candidate blocker list for task id), and reports if the chain
// returns to id. ok is false if it does not. chain then names id first and
// last.
func blockerCycle(s *State, id string, want []string) (chain []string, ok bool) {
	visited := map[string]bool{}
	var walk func(cur string, chain []string) ([]string, bool)
	walk = func(cur string, chain []string) ([]string, bool) {
		chain = append(chain, cur)
		if cur == id && len(chain) > 1 {
			return chain, true
		}
		if visited[cur] {
			return nil, false
		}
		visited[cur] = true
		blockers := want
		if cur != id {
			if t, ok := s.Tasks[cur]; ok {
				blockers = t.BlockedBy
			} else {
				blockers = nil
			}
		}
		for _, b := range blockers {
			if got, found := walk(b, chain); found {
				return got, true
			}
		}
		return nil, false
	}
	return walk(id, nil)
}

// validateAfter examines a candidate after list for task id: each entry
// must name a task, and id must not be in the list.
func (p *Project) validateAfter(s *State, id string, want []string) error {
	var errs []error
	for _, a := range want {
		if a == id {
			errs = append(errs, errors.New("a task cannot finish after itself"))
			continue
		}
		if _, err := s.Task(a); err != nil {
			errs = append(errs, fmt.Errorf("after: %w", err))
		}
	}
	return errors.Join(errs...)
}

// dependencyCycle reports a cycle through the three relations that point at
// the task that must progress first: blocked_by, after and stacked_on. The
// candidate edges of task id are blockedBy, after and base; the other tasks
// keep theirs. The error names the chain with the kind of each edge.
func dependencyCycle(s *State, id string, blockedBy, after []string, base string) error {
	type edge struct{ kind, to string }
	edgesOf := func(cur string) []edge {
		var bs, as []string
		var st string
		if cur == id {
			bs, as, st = blockedBy, after, base
		} else if t, ok := s.Tasks[cur]; ok {
			bs, as, st = t.BlockedBy, t.After, t.StackedOn
		}
		var out []edge
		for _, b := range bs {
			out = append(out, edge{"blocked by", b})
		}
		for _, a := range as {
			out = append(out, edge{"after", a})
		}
		if st != "" {
			out = append(out, edge{"stacked on", st})
		}
		return out
	}
	visited := map[string]bool{}
	var walk func(cur string, chain []string) []string
	walk = func(cur string, chain []string) []string {
		for _, e := range edgesOf(cur) {
			next := append(slices.Clone(chain), "-"+e.kind+"->", e.to)
			if e.to == id {
				return next
			}
			if visited[e.to] {
				continue
			}
			visited[e.to] = true
			if got := walk(e.to, next); got != nil {
				return got
			}
		}
		return nil
	}
	if chain := walk(id, []string{id}); chain != nil {
		return fmt.Errorf("a cycle: %s", strings.Join(chain, " "))
	}
	return nil
}

// linkKindPattern accepts a link kind: a lower-case word, for example "pr".
var linkKindPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// labelNamePattern accepts a label name: a lower-case word of letters,
// digits and hyphens, for example "initiative".
var labelNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// validateLabel checks a label's name and value against the label rules:
// name is a lower-case word of letters, digits and hyphens, and value is
// free text with no whitespace.
func validateLabel(name, value string) error {
	if !labelNamePattern.MatchString(name) {
		return fmt.Errorf("label name %q must be a lower-case word matching %s", name, labelNamePattern)
	}
	if value == "" {
		return fmt.Errorf("label %q has no value", name)
	}
	if strings.IndexFunc(value, unicode.IsSpace) >= 0 {
		return fmt.Errorf("label %q: value %q must not contain whitespace", name, value)
	}
	return nil
}

// LinkTask records an outside reference of task id, for example its pull
// request: a task.linked event. kind is a free lower-case word; the engine
// gives it no meaning of its own, but probes read it (as ACS_LINK_<KIND>,
// see [Project.Poll]). A later link of the same kind replaces the earlier
// one. A link is not a content event: it does not make an approval stale.
func (p *Project) LinkTask(a Actor, id, kind, url string) error {
	if !linkKindPattern.MatchString(kind) {
		return fmt.Errorf("link kind %q must be a lower-case word matching %s", kind, linkKindPattern)
	}
	if strings.TrimSpace(url) == "" {
		return errors.New("the link has no URL")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskLinked, id, TaskLinked{Kind: kind, URL: url})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// An Ask is the input to [Project.AskTask].
// With BlockedBy empty, the task asks about a [profile.InterruptDecision],
// and Text is the question. With BlockedBy set, the task asks about a
// [profile.InterruptTask], and it waits for the task BlockedBy.
// Text is then an optional note.
type Ask struct {
	ID        string
	Text      string
	BlockedBy string
}

// AskTask moves task ak.ID from its current active status to the
// interrupt status of the workflow, of the asked kind. It records the
// question.
//
// The task can ask only from an active status. Only the owner of that
// status can ask. A human can always ask, and then the event records an
// override. [Project.AnswerTask] returns the task to the status that it
// asked from. The engine also does this by itself, when ak.BlockedBy is
// done.
func (p *Project) AskTask(a Actor, ak Ask) (*Task, error) {
	kind := profile.InterruptDecision
	if ak.BlockedBy != "" {
		kind = profile.InterruptTask
	}
	if kind == profile.InterruptDecision && strings.TrimSpace(ak.Text) == "" {
		return nil, errors.New("a decision needs a question")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(ak.ID)
		if err != nil {
			return nil, err
		}
		w := p.Profile.Workflows[t.Workflow]
		from := w.Statuses[t.Status]
		if from.Category != profile.CategoryActive {
			return nil, fmt.Errorf("%s is in %s, which is not active; only an active status can ask", t.ID, t.Status)
		}
		to, ok := w.Interrupt(kind)
		if !ok {
			return nil, fmt.Errorf("workflow %s has no interrupt status of kind %q", p.Profile.WorkflowName(w), kind)
		}
		override, err := checkRestrict(a, profile.Transition{To: to, Restrict: profile.Actors{from.Owner}})
		if err != nil {
			return nil, err
		}
		if kind == profile.InterruptTask {
			if ak.BlockedBy == t.ID {
				return nil, errors.New("a task cannot block on itself")
			}
			if _, err := s.Task(ak.BlockedBy); err != nil {
				return nil, fmt.Errorf("blocked by: %w", err)
			}
			if p.isDone(s, ak.BlockedBy) {
				return nil, fmt.Errorf("blocked by: %s is already done; there is nothing to wait for", ak.BlockedBy)
			}
		}
		e, err := p.event(a, TypeTaskAsked, t.ID, TaskAsked{
			Kind: kind, From: t.Status, To: to, Question: ak.Text, BlockedBy: ak.BlockedBy, Override: override,
		})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return nil, p.explain(err)
	}
	p.runDeferredReturns(p.State)
	s, err := p.latest()
	if err != nil {
		return nil, err
	}
	return s.Task(ak.ID)
}

// ErrQuestionClosed is the refusal of an answer that names a question which
// is not the open question of its task.
var ErrQuestionClosed = errors.New("that question was already answered")

// An Answer names the task that [Project.AnswerTask] answers and gives the
// text. Question, when not zero, names the question that the text answers, by
// the sequence number of the event that asked it ([Task.AskSequence]).
type Answer struct {
	ID       string
	Text     string
	Question int
}

func checkQuestion(t *Task, question int) error {
	open := t.AskSequence()
	switch {
	case question == 0 || question == open:
		return nil
	case open == 0:
		return ErrQuestionClosed
	default:
		return fmt.Errorf("%w; the task now asks another", ErrQuestionClosed)
	}
}

// AnswerTask records the answer to the question of task ans.ID. It returns the
// task from its interrupt status to the status that it asked from, running
// that status's own agent.spawn first — starting or waking its owner
// exactly as a transition into it would (ACS-140), the same as the engine's
// own automatic return already does ([Project.planReturns]). Like
// [Project.MoveTask]'s own actions, the spawn runs before AnswerTask ever
// takes the log's lock, and a stale-state guard (SinceSeq) refuses the
// answer, without retrying, if the task moved while it ran. A failed spawn
// still refuses the answer, the same as a failed action refuses MoveTask's
// own move, but its action.ran is recorded regardless, so a human or the
// coordinator sees why; a human or the coordinator can retry.
//
// The task must wait for an answer. Only the coordinator can answer.
// A human can always answer, and then the event records an override.
//
// When ans.Question is given and is not the open question of the task, the
// answer is refused with [ErrQuestionClosed] and nothing is written. A
// question whose answer is recorded and whose return is deferred is still
// open here, although the views of "Needs you" do not list it.
func (p *Project) AnswerTask(a Actor, ans Answer) (*Task, error) {
	id, text, question := ans.ID, ans.Text, ans.Question
	s, err := p.State()
	if err != nil {
		return nil, p.explain(err)
	}
	t, err := s.Task(id)
	if err != nil {
		return nil, err
	}
	if err := checkQuestion(t, question); err != nil {
		return nil, err
	}
	if t.ReturnTo == "" {
		return nil, fmt.Errorf("%s is not waiting for an answer", t.ID)
	}
	override, err := checkRestrict(a, profile.Transition{To: t.ReturnTo, Restrict: profile.Actors{profile.ActorCoordinator}})
	if err != nil {
		return nil, err
	}

	if !a.IsHuman() {
		if limitErr := p.wipLimit(s, t, t.ReturnTo); limitErr != nil {
			return p.deferReturn(a, t, text, question, limitErr)
		}
	}

	ran, extras, actionErr := p.runAction(a, t, "agent.spawn", profile.Transition{To: t.ReturnTo, Return: true}, nil)

	sinceSeq := t.SinceSeq
	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		if err := checkQuestion(t, question); err != nil {
			return nil, err
		}
		if t.SinceSeq != sinceSeq {
			return nil, fmt.Errorf("%s moved to %s while its own agent.spawn ran; the answer is refused, try again", t.ID, t.Status)
		}
		var added []eventlog.Event
		for _, ex := range extras {
			e, err := p.event(a, ex.Type, t.ID, ex.Data)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		e, err := p.event(a, TypeActionRan, t.ID, ran)
		if err != nil {
			return nil, err
		}
		added = append(added, e)
		if actionErr != nil {
			return added, nil
		}
		e, err = p.event(a, TypeTaskAnswered, t.ID, TaskAnswered{
			From: t.Status, To: t.ReturnTo, Answer: text, Override: override,
		})
		if err != nil {
			return nil, err
		}
		added = append(added, e)
		return added, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	if actionErr != nil {
		return nil, actionErr
	}
	s, err = p.latest()
	if err != nil {
		return nil, err
	}
	return s.Task(id)
}

// deferReturn records that the limit refused the return of task t, which a
// non-human actor answered with text: the answer is on the board, and the task
// stays in its interrupt until [Project.runDeferredReturns] returns it.
func (p *Project) deferReturn(a Actor, t *Task, text string, question int, limitErr error) (*Task, error) {
	sinceSeq := t.SinceSeq
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		cur, err := s.Task(t.ID)
		if err != nil {
			return nil, err
		}
		if err := checkQuestion(cur, question); err != nil {
			return nil, err
		}
		if cur.SinceSeq != sinceSeq {
			return nil, fmt.Errorf("%s moved to %s while the answer ran; the answer is refused, try again", cur.ID, cur.Status)
		}
		e, err := p.event(a, TypeTaskReturnDeferred, cur.ID, TaskReturnDeferred{
			From: cur.Status, To: cur.ReturnTo, Reason: limitErr.Error(), Answer: text,
		})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.latest()
	if err != nil {
		return nil, err
	}
	return s.Task(t.ID)
}

// runDeferredReturns runs, in deferral order, each return that a limit
// refused earlier ([TaskReturnDeferred]) and that the limit now lets
// through: agent.spawn of the status it returns to first, as
// [Project.AnswerTask] does, then the ordinary task.answered, with a note
// that names the deferral. A return that a limit refuses stays deferred, and
// so does each later return that enters the same full limit, which keeps
// their order. It is best effort: a failed spawn is recorded, and the task stays
// deferred for the next run. It runs after a command commits, never under
// the log's lock.
func (p *Project) runDeferredReturns(read stateReader) {
	s, err := read()
	if err != nil {
		return
	}
	var ids []string
	for _, id := range s.Order {
		if s.Tasks[id].Deferred != nil {
			ids = append(ids, id)
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return s.Tasks[ids[i]].Deferred.Seq < s.Tasks[ids[j]].Deferred.Seq })
	sys := Actor{Name: profile.ActorSystem}
	full := map[string]bool{}
	key := func(l workLimit) string { return fmt.Sprint(l.agent, l.name) }
	for _, id := range ids {
		s, err := read()
		if err != nil {
			return
		}
		t, err := s.Task(id)
		if err != nil || t.Deferred == nil {
			continue
		}
		if slices.ContainsFunc(p.entered(t, t.ReturnTo), func(l workLimit) bool { return full[key(l)] }) {
			continue
		}
		if refusing := p.full(s, t, t.ReturnTo); len(refusing) > 0 {
			for _, l := range refusing {
				full[key(l)] = true
			}
			continue
		}
		ran, extras, actionErr := p.runAction(sys, t, "agent.spawn", profile.Transition{To: t.ReturnTo, Return: true}, nil)
		sinceSeq, d := t.SinceSeq, *t.Deferred
		_, _ = p.transact(func(s *State) ([]eventlog.Event, error) {
			t, err := s.Task(id)
			if err != nil || t.SinceSeq != sinceSeq || t.Deferred == nil {
				return nil, err
			}
			if p.wipLimit(s, t, t.ReturnTo) != nil {
				return nil, nil
			}
			var added []eventlog.Event
			for _, ex := range extras {
				e, err := p.event(sys, ex.Type, id, ex.Data)
				if err != nil {
					return nil, err
				}
				added = append(added, e)
			}
			e, err := p.event(sys, TypeActionRan, id, ran)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
			if actionErr != nil {
				return added, nil
			}
			e, err = p.event(sys, TypeTaskAnswered, id, TaskAnswered{
				From: t.Status, To: t.ReturnTo, Answer: d.Answer, Auto: d.Auto,
				Note: fmt.Sprintf("returned after the deferral at #%d; a slot freed", d.Seq),
			})
			if err != nil {
				return nil, err
			}
			return append(added, e), nil
		})
	}
}

// AssumeTask records a task.assumed event: an actor met a question with a
// safe default, took it, and continued, instead of stopping to ask. Any
// actor that can note can assume, the same as [Project.NoteTask]. Unlike a
// note, an assumption is not a content event for [Task.staleApprovals]: it
// changes nothing that the task says, so it does not cancel an approval.
func (p *Project) AssumeTask(a Actor, id, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the assumption is empty")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskAssumed, id, TaskAssumed{Text: text})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// AckTask records a task.assumption-acked event: the human has seen the
// assumptions of a task named by seqs. With seqs empty, it acknowledges
// every open assumption of the task. Only a human can acknowledge.
func (p *Project) AckTask(a Actor, id string, seqs []int) error {
	if !a.IsHuman() {
		return fmt.Errorf("only a human can acknowledge an assumption; you are %s", a.Name)
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		open := map[int]bool{}
		for _, oa := range t.OpenAssumptions() {
			open[oa.Seq] = true
		}
		want := seqs
		if len(want) == 0 {
			for _, oa := range t.OpenAssumptions() {
				want = append(want, oa.Seq)
			}
		}
		if len(want) == 0 {
			return nil, fmt.Errorf("%s has no open assumption", t.ID)
		}
		for _, seq := range want {
			if !open[seq] {
				return nil, fmt.Errorf("%s has no open assumption #%d", t.ID, seq)
			}
		}
		e, err := p.event(a, TypeTaskAssumptionAcked, t.ID, TaskAssumptionAcked{Sequences: want})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// RejectAssumption records a task.assumption-rejected event: the human
// refuses the open assumption seq of a task, with a note that says why. It
// closes the assumption and moves nothing; the coordinator decides what
// follows. Only a human can reject, on a task in any status.
func (p *Project) RejectAssumption(a Actor, id string, seq int, note string) error {
	if !a.IsHuman() {
		return fmt.Errorf("only a human can reject an assumption; you are %s", a.Name)
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return errors.New("the rejection needs a note that says why")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		open := false
		for _, oa := range t.OpenAssumptions() {
			open = open || oa.Seq == seq
		}
		if !open {
			return nil, fmt.Errorf("%s has no open assumption #%d", t.ID, seq)
		}
		e, err := p.event(a, TypeTaskAssumptionRejected, t.ID, TaskAssumptionRejected{Sequence: seq, Note: note})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// WithdrawAssumption records a task.assumption-withdrawn event: the open
// assumption seq of a task no longer holds, and note says why. The human can
// withdraw, and so can the agent type that recorded the assumption, from a
// session on that task or for the project. session is the task of the caller's
// session, empty for a project session.
func (p *Project) WithdrawAssumption(a Actor, session, id string, seq int, note string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return errors.New("the withdrawal needs a note that says why")
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		as := t.Assumption(seq)
		if as == nil {
			return nil, fmt.Errorf("%s has no assumption #%d", t.ID, seq)
		}
		if !a.IsHuman() && (a.Name != as.Actor || (session != "" && session != t.ID)) {
			caller := a.Name
			if session != "" {
				caller += " on " + session
			}
			may := "a human"
			if as.Actor != profile.ActorHuman {
				may = fmt.Sprintf("%s session on %s or for the project, or a human,", withArticle(as.Actor), t.ID)
			}
			return nil, fmt.Errorf("only %s can withdraw assumption #%d; you are %s", may, seq, caller)
		}
		if state := as.State(); state != AssumptionOpen {
			return nil, fmt.Errorf("assumption #%d of %s is not open: it was %s", seq, t.ID, state)
		}
		e, err := p.event(a, TypeTaskAssumptionWithdrawn, t.ID, TaskAssumptionWithdrawn{Sequence: seq, Note: note})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

func withArticle(noun string) string {
	if noun != "" && strings.ContainsRune("aeiou", rune(noun[0])) {
		return "an " + noun
	}
	return "a " + noun
}

// ApproveTask records an approval.given event for a task, with the actor as
// the approval kind. Each actor can give an approval, but an `approval: kind`
// validator counts only the approvals whose actor is kind.
func (p *Project) ApproveTask(a Actor, id, note string) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeApprovalGiven, id, ApprovalGiven{Note: note})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// An Option is one transition that a task can do from its current status,
// with the causes that stop the actor at this time. Verb names the command
// that does the transition: empty for `acs move`, or "ask" or "answer".
// Info names conditions that neither block nor pass in advance, such as a
// check validator, whose command only runs at the time of the move.
type Option struct {
	Transition profile.Transition
	Blocked    []string
	Info       []string
	Verb       string
}

// Options returns the transitions from the current status of task t, and for
// each one the causes that stop actor a at this time. A triggered
// transition (On set) is always blocked, for every actor: it names the
// trigger that makes the move, since a poll of that trigger is the only way
// this move happens, never `acs move` ([Project.selectTransition]). It also
// names each full limit that holds the move back. Options
// also returns the [Project.AskTask] and [Project.AnswerTask] options for
// that status, which the workflow does not declare as transitions.
func (p *Project) Options(s *State, t *Task, a Actor) []Option {
	w := p.Profile.Workflows[t.Workflow]
	var out []Option
	for _, tr := range w.From(t.Status) {
		if tr.On != "" {
			// A poll makes the move as system, so the limits apply whoever asks.
			blocked := []string{triggerOnlyReason(tr)}
			for _, err := range refusals(s, p.full(s, t, tr.To)) {
				blocked = append(blocked, err.Error())
			}
			out = append(out, Option{Transition: tr, Blocked: blocked})
			continue
		}
		o := Option{Transition: tr}
		if _, err := checkRestrict(a, tr); err != nil {
			o.Blocked = append(o.Blocked, err.Error())
		}
		if err := p.checkTransition(s, t, tr, w.Statuses[tr.To], a); err != nil {
			for _, e := range unjoin(err) {
				o.Blocked = append(o.Blocked, e.Error())
			}
		}
		for _, v := range tr.Validate {
			switch v.Kind() {
			case "check":
				o.Info = append(o.Info, fmt.Sprintf("check: %s runs at the time of the move", v.Check))
			case "repo-check":
				if cmd, err := p.repoCheckCommand(t); err == nil {
					o.Info = append(o.Info, fmt.Sprintf("repo-check: %s runs at the time of the move", cmd))
				}
			}
		}
		if len(tr.Actions) > 0 && p.allKnown(tr.Actions) {
			o.Info = append(o.Info, fmt.Sprintf("actions: %s run at the time of the move", strings.Join(tr.Actions, ", ")))
		}
		out = append(out, o)
	}
	return append(out, p.askOptions(w, t, a)...)
}

// askOptions returns the ask option of each interrupt kind for the status
// of t, and the answer option if t waits for one.
func (p *Project) askOptions(w *profile.Workflow, t *Task, a Actor) []Option {
	var out []Option
	if w.Statuses[t.Status].Category == profile.CategoryActive {
		owner := w.Statuses[t.Status].Owner
		for kind, verb := range map[string]string{profile.InterruptDecision: "ask", profile.InterruptTask: "ask --blocked-by"} {
			to, ok := w.Interrupt(kind)
			if !ok {
				continue
			}
			out = append(out, askOption(a, to, owner, verb))
		}
		slices.SortFunc(out, func(x, y Option) int { return strings.Compare(x.Transition.To, y.Transition.To) })
	}
	if t.ReturnTo != "" {
		out = append(out, askOption(a, t.ReturnTo, profile.ActorCoordinator, "answer"))
	}
	return out
}

func askOption(a Actor, to, restrictedTo, verb string) Option {
	tr := profile.Transition{To: to, Restrict: profile.Actors{restrictedTo}}
	o := Option{Transition: tr, Verb: verb}
	if _, err := checkRestrict(a, tr); err != nil {
		o.Blocked = append(o.Blocked, err.Error())
	}
	return o
}

// checkRestrict reports whether actor a may do transition tr, and whether
// doing it is an override: a human outside tr's restrict list.
//
// a is admitted when tr's restrict list names a, when a is the system
// doing a triggered transition ([Project.Poll] is the only caller that
// asks about one, after its trigger's probe found true — this is the
// transition's normal way to fire, not an override), or when a is human: a
// human can do each declared transition. [Project.selectTransition] never
// gives a triggered transition to a non-system actor, so a refusal here
// never needs to mention a trigger.
//
// tr.Name is empty for the synthetic ask/answer options ([askOption]),
// which are not profile-declared transitions and so have no name to give
// the refusal.
func checkRestrict(a Actor, tr profile.Transition) (override bool, err error) {
	if slices.Contains(tr.Restrict, a.Name) {
		return false, nil
	}
	if a.Name == profile.ActorSystem && tr.On != "" {
		return false, nil
	}
	if a.IsHuman() {
		return true, nil
	}
	if tr.Name == "" {
		return false, fmt.Errorf("only %s can move a task to %s; you are %s", strings.Join(tr.Restrict, " or "), tr.To, a.Name)
	}
	return false, fmt.Errorf("only %s can do %s (move to %s); you are %s", strings.Join(tr.Restrict, " or "), tr.Name, tr.To, a.Name)
}

// checkTransition does a check of each validator of tr, and refuses each
// action of tr that [Project.actionKnown] does not know: a built-in name
// [builtActions] does not implement (pr.create, pr.merge), never a
// profile-declared script action. It refuses the other features that the
// engine does not do at this time. It does not enforce the
// work-in-progress limits for a human actor: a limit applies to the
// coordinator, the system and the agent types, never to a human. The refusal
// is a [waitError] when limits are its only cause and one of them is a named
// limit.
func (p *Project) checkTransition(s *State, t *Task, tr profile.Transition, to profile.Status, a Actor) error {
	var errs []error
	for _, v := range tr.Validate {
		switch v.Kind() {
		case "blockers":
			for _, b := range t.BlockedBy {
				if !p.isDone(s, b) {
					errs = append(errs, fmt.Errorf("blocker %s is not done", b))
				}
			}
		case "stacked_on":
			if err := p.checkStackedOn(s, t, v.StackedOn); err != nil {
				errs = append(errs, err)
			}
		case "after":
			errs = append(errs, p.checkAfter(s, t)...)
		case "approval":
			if !t.ApprovedSince(v.Approval) {
				if given, stale, ok := t.StaleApproval(v.Approval); ok {
					errs = append(errs, fmt.Errorf("the approval from %s (#%d) is stale: %s %s on %s after it (#%d); approve again",
						v.Approval, given.Seq(), stale.Actor, contentEventVerbs[stale.ShortType()], t.ID, stale.Seq()))
				} else {
					errs = append(errs, fmt.Errorf("no %s approval since the task entered %s; use acs approve", v.Approval, t.Status))
				}
			}
		case "check", "repo-check":
			// [Project.runChecks] runs it, outside the log lock.
		default:
			errs = append(errs, fmt.Errorf("validator %q: %w", v.Kind(), ErrNotImplemented))
		}
	}
	for _, name := range tr.Actions {
		if !p.actionKnown(name) {
			errs = append(errs, fmt.Errorf("action %q: %w", name, ErrNotImplemented))
		}
	}
	var full []workLimit
	if !a.IsHuman() {
		full = p.full(s, t, tr.To)
	}
	if len(to.Holds) > 0 {
		errs = append(errs, fmt.Errorf("status %s holds %s, and leases are %w", tr.To, strings.Join(to.Holds, ", "), ErrNotImplemented))
	}
	if to.Interrupt != "" {
		errs = append(errs, fmt.Errorf("status %s is an interrupt, and interrupts are %w", tr.To, ErrNotImplemented))
	}
	if len(errs) == 0 && slices.ContainsFunc(full, func(l workLimit) bool { return !l.agent }) {
		return waitError{refusals(s, full)}
	}
	return errors.Join(append(errs, refusals(s, full)...)...)
}

// checkStackedOn judges the stacked_on validator named kind for task t:
// "branched" passes when t has no base, the base has a branch, or the base
// is in a done status (its branch field is cleared when it finishes); "done" is
// the after: done check.
func (p *Project) checkStackedOn(s *State, t *Task, kind string) error {
	switch kind {
	case "branched":
		if t.StackedOn == "" {
			return nil
		}
		if base, ok := s.Tasks[t.StackedOn]; ok && base.Branch == "" && !p.isDone(s, base.ID) {
			return fmt.Errorf("base %s has no branch yet", t.StackedOn)
		}
	case "done":
		return errors.Join(p.checkAfter(s, t)...)
	}
	return nil
}

// checkAfter judges the after: done validator for task t: it refuses each
// task in t's after list, and the base task, that is not in a done status.
// A task in a done category counts as done, a dropped one included.
func (p *Project) checkAfter(s *State, t *Task) []error {
	var errs []error
	for _, id := range afterIDs(t) {
		if p.isDone(s, id) {
			continue
		}
		if id == t.StackedOn && !slices.Contains(t.After, id) {
			errs = append(errs, fmt.Errorf("base %s is not done", id))
		} else {
			errs = append(errs, fmt.Errorf("%s is not done; %s finishes after it", id, t.ID))
		}
	}
	return errs
}

// afterIDs returns the tasks that t finishes after: its after list and its
// base task, with no repeats.
func afterIDs(t *Task) []string {
	ids := slices.Clone(t.After)
	if t.StackedOn != "" && !slices.Contains(ids, t.StackedOn) {
		ids = append(ids, t.StackedOn)
	}
	return ids
}

// afterProgress splits the tasks that t finishes after into the done ones
// and the remaining ones. The task named ending counts as done: its move
// is not in s yet.
func (p *Project) afterProgress(s *State, t *Task, ending string) (done, remaining []string) {
	for _, id := range afterIDs(t) {
		if id == ending || p.isDone(s, id) {
			done = append(done, id)
		} else {
			remaining = append(remaining, id)
		}
	}
	return done, remaining
}

func (p *Project) isDone(s *State, id string) bool {
	t, ok := s.Tasks[id]
	if !ok {
		return false
	}
	return p.Profile.Workflows[t.Workflow].Statuses[t.Status].Category == profile.CategoryDone
}

func (p *Project) event(a Actor, t, subject string, data any) (eventlog.Event, error) {
	e, err := eventlog.New(t, subject, data)
	if err != nil {
		return eventlog.Event{}, err
	}
	e.Source = p.Source()
	e.Actor = a.Name
	e.ActorSession = a.Session
	return e, nil
}

func targets(ts []profile.Transition) []string {
	if len(ts) == 0 {
		return []string{"none"}
	}
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.To
	}
	return out
}

func unjoin(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

// Repair removes a partial last line from the log ([eventlog.Log.Repair]) and
// returns the bytes that it removed. A development build on a board that is not
// a fixture returns [ErrLiveBoard] and changes nothing.
func (p *Project) Repair() ([]byte, error) {
	if err := p.checkLiveBoard(); err != nil {
		return nil, err
	}
	return p.Log.Repair()
}
