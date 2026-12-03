package board

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// An Actor is who does an operation.
// Name is an agent type from the profile, or one of the actor types that the
// engine knows. Session is the harness session ID, if there is one.
type Actor struct {
	Name    string
	Session string
}

// IsHuman reports whether the actor is a human.
func (a Actor) IsHuman() bool { return a.Name == profile.ActorHuman }

// String returns the actor name. It adds the session ID if the actor is a
// human in a harness session, because that is unusual and the board must
// show it.
func (a Actor) String() string {
	if a.IsHuman() && a.Session != "" {
		return a.Name + " (from session " + shortSession(a.Session) + ")"
	}
	return a.Name
}

// DetectActor returns the actor of the current process, from the environment.
//
// ACS_AGENT names the actor. If it is not set, the actor is a human.
// This is permitted only in a shell that no registered harness started: a
// harness that recognizes one of its own sessions in the environment, with
// no ACS_AGENT set, is an agent that did not name its type, which is an
// error.
//
// The environment is a convention, not a security boundary.
func DetectActor(p *profile.Profile, getenv func(string) string) (Actor, error) {
	a := Actor{Name: getenv("ACS_AGENT")}
	h, session, found := harness.Detect(getenv)
	if found {
		a.Session = session
	}
	if a.Name == "" {
		if found {
			return Actor{}, fmt.Errorf("this command runs in a %s session, but ACS_AGENT is not set; set it to your agent type (%s)", h.Name(), knownActors(p))
		}
		a.Name = profile.ActorHuman
		return a, nil
	}
	if a.Name == profile.ActorSystem {
		return Actor{}, fmt.Errorf("ACS_AGENT cannot be %q, because only the engine acts as the system", profile.ActorSystem)
	}
	if !p.IsActor(a.Name) {
		return Actor{}, fmt.Errorf("ACS_AGENT %q is not known (known: %s)", a.Name, knownActors(p))
	}
	return a, nil
}

// DetectActorOrRecord returns the same [Actor] as [DetectActor], unless
// ACS_AGENT is empty and the environment that getenv reads belongs to a
// harness session ([harness.Detect]) that has a [SessionRecord] on p: then
// the actor is the agent of that record and fromRecord is true. See
// [DetectIdentity].
func DetectActorOrRecord(p *Project, getenv func(string) string) (a Actor, fromRecord bool, err error) {
	id, err := DetectIdentity(p, getenv)
	return id.Actor, id.FromRecord, err
}

// An Identity is who a command acts as and for which task.
type Identity struct {
	Actor Actor
	// Task is ACS_TASK, or the task of the session's record when ACS_TASK is
	// empty and the record names the actor. It is empty for a project
	// session.
	Task string
	// FromRecord is true when the actor comes from the session's record.
	FromRecord bool
	// TaskFromRecord is true when Task comes from the session's record.
	TaskFromRecord bool
}

// DetectIdentity returns the [Identity] of the current process, with at most
// one look at the session's record. The record is the [SessionRecord] on p of
// the harness session that getenv belongs to, written while the session
// still had its variables. When ACS_AGENT is empty, the actor is the
// record's agent; else the actor is [DetectActor]'s. The task is ACS_TASK if
// it is set, else the task of a record that names the same agent. A harness
// session with no record and no ACS_AGENT is refused, as [DetectActor]
// refuses it.
func DetectIdentity(p *Project, getenv func(string) string) (Identity, error) {
	agent, task := getenv("ACS_AGENT"), getenv("ACS_TASK")
	var rec SessionRecord
	var found bool
	_, session, inHarness := harness.Detect(getenv)
	if inHarness && session != "" && (agent == "" || task == "") {
		r, ok, err := readSessionRecord(p.Root, session)
		if err == nil && ok && (agent == "" || agent == r.Agent) {
			rec, found = r, true
		}
	}
	id := Identity{Task: task}
	if found && task == "" {
		id.Task, id.TaskFromRecord = rec.Task, rec.Task != ""
	}
	if found && agent == "" {
		id.Actor, id.FromRecord = Actor{Name: rec.Agent, Session: session}, true
		return id, nil
	}
	a, err := DetectActor(p.Profile, getenv)
	id.Actor = a
	return id, err
}

func knownActors(p *profile.Profile) string {
	names := []string{profile.ActorHuman, profile.ActorCoordinator}
	for n := range p.Agents {
		if n != profile.ActorCoordinator {
			names = append(names, n)
		}
	}
	sort.Strings(names[2:])
	return strings.Join(names, ", ")
}

func shortSession(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
