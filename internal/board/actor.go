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
// harness session ([harness.Detect]): a session resumed by hand, outside
// the launcher that exports ACS_AGENT, for which [DetectActor] alone would
// only ever refuse. In that case it looks for p's own [SessionRecord] for
// the harness's session ID — the one a fresh start of the same session
// already wrote while its own environment was present — and, if it finds
// one, returns that record's own agent as the actor and fromRecord true,
// in place of the environment. With no such record, or with ACS_AGENT set,
// or no harness session at all, it defers to [DetectActor] entirely, and
// fromRecord is false.
func DetectActorOrRecord(p *Project, getenv func(string) string) (a Actor, fromRecord bool, err error) {
	if getenv("ACS_AGENT") == "" {
		if _, session, found := harness.Detect(getenv); found && session != "" {
			if rec, ok, err := readSessionRecord(p.Root, session); err == nil && ok {
				return Actor{Name: rec.Agent, Session: session}, true, nil
			}
		}
	}
	a, err = DetectActor(p.Profile, getenv)
	return a, false, err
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

// SessionTask returns the task that a command works on: ACS_TASK when it is
// set, else the task of the [SessionRecord] of p for the harness session that
// getenv belongs to, when ACS_AGENT is not set either. It returns "" when
// neither names a task.
func SessionTask(p *Project, getenv func(string) string) string {
	if task := getenv("ACS_TASK"); task != "" || getenv("ACS_AGENT") != "" {
		return task
	}
	if _, session, found := harness.Detect(getenv); found && session != "" {
		if rec, ok, err := readSessionRecord(p.Root, session); err == nil && ok {
			return rec.Task
		}
	}
	return ""
}
