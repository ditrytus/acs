// Package harness abstracts the program that runs an agent session: the
// coding-agent program itself, as opposed to the backend, which is where the
// session's window opens. Any harness can run in any backend.
//
// A [Harness] builds the argv that launches a session, validates the model
// and permission-mode vocabulary a profile can use, and detects whether the
// current process runs inside one of its sessions. A harness implementation
// lives in its own package and registers itself with [Register] or
// [SetDefault]; a profile then selects a harness by the name it registered
// under.
package harness

import (
	"fmt"
	"sort"
	"strings"
)

// A LaunchPlan is what [Harness.Launch] needs to build the command line that
// starts a session. The caller writes the launcher script, exports the
// session's environment, and quotes each word before writing it into the
// script; Launch returns only the argv.
type LaunchPlan struct {
	SessionName    string
	Title          string
	Cwd            string
	Model          string
	PermissionMode string
	PromptFile     string
	Message        string
}

// An Arg is one word of the argv that [Harness.Launch] returns. Literal is
// true for a word that is always safe to write into a shell script as-is,
// such as a flag name or the program name; otherwise the word is a value
// that the caller must quote before writing it.
type Arg struct {
	Value   string
	Literal bool
}

// A Harness is the program that runs an agent session, hidden behind the
// operations the engine performs on it.
type Harness interface {
	// Name returns the name this harness is registered under.
	Name() string
	// Launch returns the argv that starts the session that plan describes.
	Launch(plan LaunchPlan) ([]Arg, error)
	// ValidateModel reports whether model is a name this harness accepts.
	// An empty model is always valid.
	ValidateModel(model string) error
	// PermissionModes lists the permission modes this harness accepts.
	PermissionModes() []string
	// DefaultPermissionMode returns the permission mode that Launch uses
	// when the caller chooses none.
	DefaultPermissionMode() string
	// ValidatePermissionMode reports whether mode is one of the modes
	// [Harness.PermissionModes] lists.
	ValidatePermissionMode(mode string) error
	// DetectSession reports whether the environment that getenv reads
	// belongs to a session of this harness, and that session's ID.
	DetectSession(getenv func(string) string) (sessionID string, found bool)
}

var (
	registry    = map[string]Harness{}
	defaultName string
)

// Register adds h to the registry under name.
func Register(name string, h Harness) {
	registry[name] = h
}

// SetDefault registers h under name, and makes name the harness that a
// profile uses when it names none.
func SetDefault(name string, h Harness) {
	Register(name, h)
	defaultName = name
}

// DefaultName returns the harness name that a profile uses when it names
// none.
func DefaultName() string { return defaultName }

// Names returns the registered harness names, in sorted order.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Get returns the harness registered under name. An empty name resolves to
// [DefaultName].
func Get(name string) (Harness, error) {
	if name == "" {
		name = defaultName
	}
	h, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("harness %q is not known (known: %s)", name, strings.Join(Names(), ", "))
	}
	return h, nil
}

// Detect asks every registered harness, in name order, whether the
// environment that getenv reads belongs to one of its sessions. It returns
// the first harness that recognizes the environment, and the session ID it
// reports; found is false if no registered harness recognizes it.
func Detect(getenv func(string) string) (h Harness, sessionID string, found bool) {
	for _, name := range Names() {
		cand := registry[name]
		if id, ok := cand.DetectSession(getenv); ok {
			return cand, id, true
		}
	}
	return nil, "", false
}
