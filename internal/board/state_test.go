package board

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// TestFoldAcceptsAnEmptySubjectPromptAck proves acceptance criterion 1: a
// session.prompt-acked event with no subject, the shape a project-scope
// session's own `acs prompt --ack` writes, folds with no error and renders
// as a sensible line, instead of killing every later fold the way it did
// before state.go's TypeSessionPromptAcked case gained its own
// `if e.Subject == "" { break }` guard.
func TestFoldAcceptsAnEmptySubjectPromptAck(t *testing.T) {
	t.Parallel()
	e, err := eventlog.New(TypeSessionPromptAcked, "", SessionPromptAcked{
		Agent: "coordinator", OldHash: "aaa", NewHash: "bbb",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = "coordinator"

	if _, err := Fold([]eventlog.Event{e}); err != nil {
		t.Fatalf("Fold of an empty-subject session.prompt-acked event: %v, want no error", err)
	}

	line := Describe(e)
	if !strings.Contains(line, "for the project") {
		t.Errorf("Describe = %q, want it to say the ack was for the project", line)
	}
	if strings.Contains(line, "****") {
		t.Errorf("Describe = %q, want no malformed empty-subject markup", line)
	}
}

// eventTypeSubjectRule is one row of eventTypeSubjectRules: whether a
// project-scope session can legitimately write an event of this type with
// no task subject, and if so, a minimal, valid data payload for one.
type eventTypeSubjectRule struct {
	// needsSubject is true for an event type that always names a task: a
	// project-scope session never writes one, and State.apply looks up
	// e.Subject unconditionally, so this test does not build one.
	needsSubject bool

	// data is a minimal, valid payload for an event of this type with an
	// empty subject, used only when needsSubject is false.
	data any
}

// eventTypeSubjectRules names, for every event type constant in state.go,
// whether a project-scope session can write it with an empty subject. The
// companion test [TestEveryEventTypeTakesASideOnSubject] parses state.go's
// own const block and fails if a type constant is missing here, so a new
// event type must take a side in this table.
var eventTypeSubjectRules = map[string]eventTypeSubjectRule{
	// Task events always name the task they belong to; a project-scope
	// session never writes one.
	TypeTaskCreated:             {needsSubject: true},
	TypeTaskMoved:               {needsSubject: true},
	TypeTaskNoted:               {needsSubject: true},
	TypeTaskAsked:               {needsSubject: true},
	TypeTaskAnswered:            {needsSubject: true},
	TypeTaskReturnDeferred:      {needsSubject: true},
	TypeTaskEdited:              {needsSubject: true},
	TypeTaskAssumed:             {needsSubject: true},
	TypeTaskAssumptionAcked:     {needsSubject: true},
	TypeTaskAssumptionRejected:  {needsSubject: true},
	TypeTaskAssumptionWithdrawn: {needsSubject: true},
	TypeItemOpened:              {needsSubject: true},
	TypeItemClosed:              {needsSubject: true},
	TypeItemDelivered:           {needsSubject: true},
	TypeApprovalGiven:           {needsSubject: true},
	TypeCheckRan:                {needsSubject: true},
	TypeActionRan:               {needsSubject: true},
	TypeTaskLinked:              {needsSubject: true},
	TypeTaskLabeled:             {needsSubject: true},

	// project.created, project.adopted, project.state-differed and
	// session.unwatched have no case in State.apply at all, so any subject folds.
	TypeProjectCreated:       {data: ProjectCreated{Name: "test", Profile: "test"}},
	TypeProjectAdopted:       {data: ProjectAdopted{Version: "v1"}},
	TypeProjectStateDiffered: {data: StateDiffered{Version: "v", Event: 1, Field: "Order"}},
	TypeSessionUnwatched:     {data: nil},

	// The remaining session.* events are a project-scope session's own
	// hooks and lifecycle: each has its own `if e.Subject == "" { break }`
	// guard in State.apply.
	TypeSessionSpawned:        {data: SessionSpawned{Agent: "coordinator", Name: "s", Backend: "b", Ref: "r"}},
	TypeSessionClosed:         {data: SessionClosed{Backend: "b", Ref: "r", Result: CloseClosed}},
	TypeSessionStarted:        {data: SessionStarted{}},
	TypeSessionTurnStarted:    {data: SessionTurnStarted{}},
	TypeSessionPromptQueued:   {data: SessionPromptQueued{}},
	TypeSessionStopped:        {data: SessionStopped{}},
	TypeSessionEnded:          {data: SessionEnded{}},
	TypeSessionWaiting:        {data: SessionWaiting{Message: "waiting"}},
	TypeSessionCommandRefused: {data: SessionCommandRefused{Name: "pkill", Command: "pkill x"}},
	TypeSessionPromptAcked:    {data: SessionPromptAcked{Agent: "coordinator", OldHash: "aaa", NewHash: "bbb"}},
}

// TestEmptySubjectEventsFoldForEveryProjectScopeType proves acceptance
// criterion 2: for every event type a project-scope session can write
// (eventTypeSubjectRules[type].needsSubject == false), an event of that
// type with an empty subject folds with no error.
func TestEmptySubjectEventsFoldForEveryProjectScopeType(t *testing.T) {
	t.Parallel()
	for typ, rule := range eventTypeSubjectRules {
		if rule.needsSubject {
			continue
		}
		t.Run(typ, func(t *testing.T) {
			e, err := eventlog.New(typ, "", rule.data)
			if err != nil {
				t.Fatal(err)
			}
			e.Actor = "coordinator"
			if _, err := Fold([]eventlog.Event{e}); err != nil {
				t.Errorf("Fold of an empty-subject %s event: %v, want no error", typ, err)
			}
		})
	}
}

// TestEveryEventTypeTakesASideOnSubject parses state.go's own const block
// for its Type* event type constants, and fails if any of their string
// values is missing from eventTypeSubjectRules: a new event type must take
// a side on whether a project-scope session can write it with an empty
// subject before this test passes.
func TestEveryEventTypeTakesASideOnSubject(t *testing.T) {
	t.Parallel()
	declared := declaredEventTypes(t)
	if len(declared) == 0 {
		t.Fatal("found no Type* event type constants in state.go; is the parser looking at the right block?")
	}
	for _, typ := range declared {
		if _, ok := eventTypeSubjectRules[typ]; !ok {
			t.Errorf("event type %q has no entry in eventTypeSubjectRules: a new event type must take a side on whether a project-scope session can write it with an empty subject", typ)
		}
	}
	for typ := range eventTypeSubjectRules {
		if !slices.Contains(declared, typ) {
			t.Errorf("eventTypeSubjectRules names %q, which is not a Type* constant in state.go anymore", typ)
		}
	}
}

// declaredEventTypes parses state.go and returns the string value of every
// constant whose name starts with "Type": the event type constants
// State.apply switches on. It fails the test rather than return an error,
// since a parse failure means the test itself cannot do its job.
func declaredEventTypes(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "state.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing state.go: %v", err)
	}

	var out []string
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if !strings.HasPrefix(name.Name, "Type") {
					continue
				}
				if i >= len(vs.Values) {
					continue
				}
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				val, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquoting %s's value %s: %v", name.Name, lit.Value, err)
				}
				out = append(out, val)
			}
		}
	}
	return out
}
