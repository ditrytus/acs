package board

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// RepoLabel is the name of the label that selects a task's repository from
// [Config.Repos]: a task labeled repo=NAME works in that entry instead of
// the project's own [Config.Workdir]/[Config.Worktrees]. See
// [Project.ResolveRepo].
const RepoLabel = "repo"

// A ResolvedRepo is one task's own repository, resolved once by
// [Project.ResolveRepo]. Name is the repo label's own value, empty when
// the task carries no such label and the project's own
// [Config.Workdir]/[Config.Worktrees] apply instead. Workdir and
// Worktrees are already resolved against the project root.
type ResolvedRepo struct {
	Name      string
	Workdir   string
	Worktrees string
}

// ResolveRepo resolves task t's own repository: the entry of
// [Config.Repos] that t's [RepoLabel] label names, or the project's own
// [Config.Workdir]/[Config.Worktrees] when t carries no such label. A
// label that names no entry is an error naming the label's value and the
// repository names the project does know, so branch.create,
// worktree.create, a check's own directory, and cwd: task, which all call
// this, refuse the move the same clear way.
func (p *Project) ResolveRepo(t *Task) (ResolvedRepo, error) {
	name := t.Labels[RepoLabel]
	if name == "" {
		return ResolvedRepo{Workdir: p.workdirOrRoot(), Worktrees: p.WorktreesDir()}, nil
	}
	r, ok := p.Config.Repos[name]
	if !ok {
		known := "none"
		if names := slices.Sorted(maps.Keys(p.Config.Repos)); len(names) > 0 {
			known = strings.Join(names, ", ")
		}
		return ResolvedRepo{}, fmt.Errorf("%s: label repo=%s names no repository in acs.yaml (known: %s)", t.ID, name, known)
	}
	return ResolvedRepo{Name: name, Workdir: r.workdirResolved(p.Root), Worktrees: r.worktreesResolved(p.Root)}, nil
}
