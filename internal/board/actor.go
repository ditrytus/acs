package board

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ditrytus/acs/internal/profile"
)

// An Actor is who does an operation.
// Name is an agent type from the profile, or one of the actor types that the
// engine knows. Session is the Claude Code session ID, if there is one.
type Actor struct {
	Name    string
	Session string
}

// IsHuman reports whether the actor is a human.
func (a Actor) IsHuman() bool { return a.Name == profile.ActorHuman }

// String returns the actor name. It adds the session ID if the actor is a
// human in a Claude Code session, because that is unusual and the board
// must show it.
func (a Actor) String() string {
	if a.IsHuman() && a.Session != "" {
		return a.Name + " (from session " + shortSession(a.Session) + ")"
	}
	return a.Name
}

// DetectActor returns the actor of the current process, from the environment.
//
// ACS_AGENT names the actor. If it is not set, the actor is a human.
// This is permitted only in a shell that Claude Code did not start.
// Claude Code sets CLAUDECODE in the shells of its agents, and an agent that
// does not name its type is an error.
//
// The environment is a convention, not a security boundary.
func DetectActor(p *profile.Profile, getenv func(string) string) (Actor, error) {
	a := Actor{Name: getenv("ACS_AGENT"), Session: getenv("CLAUDE_CODE_SESSION_ID")}
	if a.Name == "" {
		if getenv("CLAUDECODE") != "" {
			return Actor{}, fmt.Errorf("this command runs in a Claude Code session, but ACS_AGENT is not set; set it to your agent type (%s)", knownActors(p))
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
