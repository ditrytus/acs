package board

import (
	"context"
	"errors"
	"testing"
)

// fakeFocusBackend is a [fakeBackend] that also implements [Focuser], for
// the tests below that need a backend [Project.Focus] can actually run.
type fakeFocusBackend struct {
	fakeBackend
	focusCalled bool
	focusRef    string
	focusTitle  string
	focusErr    error
}

func (f *fakeFocusBackend) Focus(_ context.Context, ref string, place Place) error {
	f.focusCalled, f.focusRef, f.focusTitle = true, ref, place.Legacy
	return f.focusErr
}

func taskFromState(t *testing.T, p *Project, id string) *Task {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestFocusRunsTheBackendsFocusOperation(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")

	fb := &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}
	p.backendByName = func(name string) (Backend, error) {
		if name != "fake" {
			t.Fatalf("resolveBackend asked for %q, want %q", name, "fake")
		}
		return fb, nil
	}

	if err := p.Focus(context.Background(), taskFromState(t, p, task.ID), "developer"); err != nil {
		t.Fatal(err)
	}
	if !fb.focusCalled || fb.focusRef != "ref-dev" {
		t.Errorf("Focus was not run with the session's own ref: called=%v ref=%q", fb.focusCalled, fb.focusRef)
	}
	if fb.focusTitle != sessionTitle(task.ID, "developer") {
		t.Errorf("Focus was not run with the session's own title: title=%q, want %q", fb.focusTitle, sessionTitle(task.ID, "developer"))
	}
}

func TestFocusRefusesABackendThatCannotFocus(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")

	fb := &fakeBackend{name: "fake"} // no Focus method: cannot focus
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	err := p.Focus(context.Background(), taskFromState(t, p, task.ID), "developer")
	if !errors.Is(err, ErrCannotFocus) {
		t.Errorf("err = %v, want ErrCannotFocus", err)
	}
}

func TestFocusRefusesWithNoLiveSession(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")

	err := p.Focus(context.Background(), taskFromState(t, p, task.ID), "developer")
	if !errors.Is(err, ErrNoLiveSession) {
		t.Errorf("err = %v, want ErrNoLiveSession (no session at all)", err)
	}

	err = p.Focus(context.Background(), taskFromState(t, p, task.ID), "no-such-agent")
	if !errors.Is(err, ErrNoLiveSession) {
		t.Errorf("err = %v, want ErrNoLiveSession (unknown agent)", err)
	}
}

// TestOnlyCmuxBackendImplementsFocuser checks the "optional part of the
// Backend interface" itself: [TerminalBackend] and [NoneBackend] have no way
// to bring a window to the front by reference, so neither must satisfy
// [Focuser] — the fact [Project.CanFocus] turns into "the button is not
// shown" for a session on either of them.
func TestOnlyCmuxBackendImplementsFocuser(t *testing.T) {
	t.Parallel()
	if _, ok := any(NewTerminalBackend()).(Focuser); ok {
		t.Error("TerminalBackend must not implement Focuser")
	}
	if _, ok := any(NewNoneBackend()).(Focuser); ok {
		t.Error("NoneBackend must not implement Focuser")
	}
	if _, ok := any(NewCmuxBackend()).(Focuser); !ok {
		t.Error("CmuxBackend must implement Focuser")
	}
}

// TestOnlyCmuxBackendImplementsWaker is [TestOnlyCmuxBackendImplementsFocuser]'s
// own analogue for [Waker] (ACS-140): [TerminalBackend] has no way to type
// into a window it does not still hold open, and [NoneBackend] never has a
// real session to type into at all, so agent.spawn's own reused-session
// path falls back to recording that neither backend could wake it.
func TestOnlyCmuxBackendImplementsWaker(t *testing.T) {
	t.Parallel()
	if _, ok := any(NewTerminalBackend()).(Waker); ok {
		t.Error("TerminalBackend must not implement Waker")
	}
	if _, ok := any(NewNoneBackend()).(Waker); ok {
		t.Error("NoneBackend must not implement Waker")
	}
	if _, ok := any(NewCmuxBackend()).(Waker); !ok {
		t.Error("CmuxBackend must implement Waker")
	}
}

func TestCanFocusReflectsTheBackend(t *testing.T) {
	t.Parallel()
	p := closeProject(t)

	if p.CanFocus("") {
		t.Error(`CanFocus("") = true, want false`)
	}
	if p.CanFocus("no-such-backend") {
		t.Error("CanFocus of an unknown backend = true, want false")
	}

	p.backendByName = func(string) (Backend, error) { return &fakeBackend{name: "fake"}, nil }
	if p.CanFocus("fake") {
		t.Error("CanFocus = true for a backend with no Focus method")
	}

	p.backendByName = func(string) (Backend, error) { return &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}, nil }
	if !p.CanFocus("fake") {
		t.Error("CanFocus = false for a backend that implements Focuser")
	}
}

func TestTaskViewSetsSessionCanFocus(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")

	p.backendByName = func(string) (Backend, error) { return &fakeBackend{name: "fake"}, nil }
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustTaskView(t, p, s, s.Tasks[task.ID], nil)
	if len(v.Sessions) != 1 || v.Sessions[0].CanFocus {
		t.Errorf("Sessions = %+v, want one session with CanFocus false", v.Sessions)
	}

	p.backendByName = func(string) (Backend, error) { return &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}, nil }
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	v = mustTaskView(t, p, s, s.Tasks[task.ID], nil)
	if len(v.Sessions) != 1 || !v.Sessions[0].CanFocus {
		t.Errorf("Sessions = %+v, want one session with CanFocus true", v.Sessions)
	}
}
