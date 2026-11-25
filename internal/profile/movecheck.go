package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// proseMovePattern matches an `acs move TASK STATUS` command in prose. TASK
// is $ACS_TASK (quoted or in braces), the bare word ID, or a task id such as
// ACS-12 or ACS-N. The pattern does not match a status that is a
// placeholder such as <status>.
var proseMovePattern = regexp.MustCompile(`acs move\s+(?:"?\$\{?ACS_TASK\}?"?|ID|[A-Z][A-Z0-9]*-(?:\d+|N))\s+([a-z][a-z0-9-]*)`)

// A ProseMoveError is one `acs move` command in a prose file whose status
// the role of that file cannot reach.
type ProseMoveError struct {
	// Path is the prose file.
	Path string
	// Line is the line of the command in Path, from 1.
	Line int
	// Role is the actor that the file speaks to.
	Role string
	// Status is the status that the command names.
	Status string
	// From is the status of the note file, or empty for an agent file.
	From string
	// Reachable lists the statuses that Role may move to, in sorted order:
	// from From for a note file, from any status for an agent file.
	Reachable []string
}

// Error describes e in one line.
func (e ProseMoveError) Error() string {
	where := "it may move to"
	if e.From != "" {
		where = fmt.Sprintf("from %s it may move to", e.From)
	}
	reach := "nothing"
	if len(e.Reachable) > 0 {
		reach = strings.Join(e.Reachable, ", ")
	}
	return fmt.Sprintf("%s:%d: acs move … %s: the %s has no transition to %s; %s %s", e.Path, e.Line, e.Status, e.Role, e.Status, where, reach)
}

// proseFile is one prose file that a prompt is composed from.
type proseFile struct {
	path string
	role string
	from string
}

// CheckProseMoves reads every prose file that a composed prompt can
// include, and reports each `acs move TASK STATUS` command whose status the
// role of the file cannot reach. The files are the agent file of each level
// of each agent type, and the note files notes/STATUS/ROLE.md of each
// level. A role may reach a status if a transition that it may run leads
// to it; a human may run every declared transition. A transition that
// fires on a trigger counts for no role except the human. The built-in
// prose is not read.
func (p *Profile) CheckProseMoves() ([]ProseMoveError, error) {
	var errs []ProseMoveError
	for _, f := range p.proseFiles() {
		data, err := os.ReadFile(f.path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, m := range proseMovePattern.FindAllStringSubmatch(line, -1) {
				if p.roleMayMove(f.role, f.from, m[1]) {
					continue
				}
				errs = append(errs, ProseMoveError{
					Path: f.path, Line: i + 1, Role: f.role, Status: m[1], From: f.from,
					Reachable: p.roleTargets(f.role, f.from),
				})
			}
		}
	}
	return errs, nil
}

// proseFiles returns the prose files that a composed prompt includes,
// without a duplicate: for each agent type, its agent files from the last
// level that sets prompt_mode: replace; for each status and role, the
// nearest note file, or, for the owner of the status, its activity file
// when no level has a note file.
func (p *Profile) proseFiles() []proseFile {
	seen := map[string]bool{}
	var out []proseFile
	add := func(f proseFile) {
		if isBuiltinPath(f.path) || seen[f.path] {
			return
		}
		seen[f.path] = true
		out = append(out, f)
	}
	for _, name := range p.AgentNames() {
		levels := p.agentLevelRefs(name)
		for i := len(levels) - 1; i >= 0; i-- {
			if levels[i].mode == PromptModeReplace {
				levels = levels[i:]
				break
			}
		}
		for _, lvl := range levels {
			ref := lvl.prompt
			if ref == "" {
				ref = filepath.Join("agents", name+".md")
			}
			add(proseFile{path: resolveInDir(lvl.dir, ref), role: name})
		}
	}
	noted := map[string]bool{}
	for i := len(p.levels) - 1; i >= 0; i-- {
		matches, _ := filepath.Glob(filepath.Join(profileDir(p.levels[i].path), "notes", "*", "*.md"))
		sort.Strings(matches)
		for _, m := range matches {
			role := strings.TrimSuffix(filepath.Base(m), ".md")
			status := filepath.Base(filepath.Dir(m))
			key := status + "/" + role
			if noted[key] {
				continue
			}
			noted[key] = true
			add(proseFile{path: m, role: role, from: status})
		}
	}
	wnames := make([]string, 0, len(p.Workflows))
	for wname := range p.Workflows {
		wnames = append(wnames, wname)
	}
	sort.Strings(wnames)
	for _, wname := range wnames {
		w := p.Workflows[wname]
		if w == nil {
			continue
		}
		for _, sname := range w.Order {
			st := w.Statuses[sname]
			if st.Owner == "" || noted[sname+"/"+st.Owner] {
				continue
			}
			path, _ := p.ActivityPath(sname, st)
			add(proseFile{path: path, role: st.Owner, from: sname})
		}
	}
	return out
}

// roleMayMove reports whether role may move a task to status, from the
// status from if from is not empty.
func (p *Profile) roleMayMove(role, from, status string) bool {
	return slices.Contains(p.roleTargets(role, from), status)
}

// roleTargets returns, sorted, the statuses that role may move a task to,
// from the status from if from is not empty.
func (p *Profile) roleTargets(role, from string) []string {
	set := map[string]bool{}
	for _, w := range p.Workflows {
		if w == nil {
			continue
		}
		for _, t := range w.AllTransitions() {
			if from != "" && t.From != from {
				continue
			}
			if role == ActorHuman || (t.On == "" && slices.Contains(t.Restrict, role)) {
				set[t.To] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}
