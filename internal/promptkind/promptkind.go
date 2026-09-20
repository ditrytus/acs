// Package promptkind names the three kinds of role a composed prompt
// covers: the coordinator, a project-scope agent type that is not the
// coordinator, and a task-scope agent type. [internal/profile] decides an
// agent type's kind; [internal/harness] supplies each kind's own harness
// section. Both packages depend on this one, so it depends on neither.
package promptkind

// A Kind is one of the three roles a composed prompt covers.
type Kind string

// The three kinds a composed prompt covers.
const (
	Coordinator  Kind = "coordinator"
	ProjectAgent Kind = "project"
	TaskAgent    Kind = "task"
)
