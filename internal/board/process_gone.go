package board

import (
	"errors"
	"syscall"
	"time"
)

// A SessionProcess is the harness process that a session recorded at its
// start: its pid, and the start time the OS recorded for it, in Unix
// nanoseconds. The zero value stands for a session with no recorded
// process.
type SessionProcess struct {
	PID     int
	Started int64
}

func sessionProcess(pid int, started time.Time) SessionProcess {
	if pid <= 0 || started.IsZero() {
		return SessionProcess{}
	}
	return SessionProcess{PID: pid, Started: started.UnixNano()}
}

// ProcessGone reports whether proc no longer runs. It is false for the zero
// [SessionProcess], and when the lookup itself fails.
//
// seenAlive says that an earlier call answered false for proc. ProcessGone
// then only asks whether the pid still exists, which costs microseconds.
// Without it, ProcessGone also compares the start time of the process, to
// tell it apart from a later process with the same pid; on darwin that
// runs ps.
func (p *Project) ProcessGone(proc SessionProcess, seenAlive bool) bool {
	if proc.PID <= 0 {
		return false
	}
	if seenAlive {
		return !p.processExists(proc.PID)
	}
	return p.harnessGone(&hookSession{pid: proc.PID, pidStarted: time.Unix(0, proc.Started)})
}

// processExists reports whether a process with pid exists. A signal 0 is
// not delivered; it only checks the pid, and EPERM means that the process
// belongs to another user.
func (p *Project) processExists(pid int) bool {
	if p.processStartTimeFunc != nil {
		_, ok, err := p.processStartTime(pid)
		return ok || err != nil
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// LiveSessionProcesses returns the recorded process of each session of s
// that [Project.TaskView] or [Project.ProjectSessions] shows as live, each
// process once. A session with no recorded process has none in the result.
//
// The error is the error of [State.Events].
func (p *Project) LiveSessionProcesses(s *State) ([]SessionProcess, error) {
	var views []SessionView
	for _, id := range s.Order {
		own, err := sessionViews(s.Tasks[id])
		if err != nil {
			return nil, err
		}
		views = append(views, own...)
	}
	project, err := p.shownProjectSessions(s)
	if err != nil {
		return nil, err
	}
	views = append(views, project...)

	open := views[:0]
	for _, v := range views {
		if v.State != "closed" && v.Process != (SessionProcess{}) {
			open = append(open, v)
		}
	}
	p.applyHeartbeats(open)

	var out []SessionProcess
	seen := map[SessionProcess]bool{}
	for _, v := range open {
		if SessionIsLive(v.State) && !seen[v.Process] {
			seen[v.Process] = true
			out = append(out, v.Process)
		}
	}
	return out, nil
}

// MarkGoneProcesses sets [SessionView.ProcessGone] on each live session of
// views whose recorded process no longer runs.
func (p *Project) MarkGoneProcesses(views []SessionView) {
	for i := range views {
		v := &views[i]
		if SessionIsLive(v.State) && p.ProcessGone(v.Process, false) {
			v.MarkGone(time.Time{})
		}
	}
}
