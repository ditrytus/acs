package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"text/template/parse"

	"github.com/ditrytus/acs/internal/profile"
)

// The kinds of fact of a task that a template can read.
const (
	factTask  = "task"
	factLabel = "label"
	factLink  = "link"
)

// taskFieldNames are the names that {{task.NAME}} knows.
var taskFieldNames = []string{"id", "type", "workflow", "repo"}

type factKey struct{ kind, name string }

// factReads are the facts that the templates of one composition read, with
// the value that each had.
type factReads map[factKey]string

// taskFacts gives the facts of task t. With t nil, each fact is empty.
type taskFacts struct {
	p *Project
	t *Task
}

func (f taskFacts) value(k factKey) (string, error) {
	t := f.t
	if t == nil {
		return "", nil
	}
	switch k.kind {
	case factLabel:
		return t.Labels[k.name], nil
	case factLink:
		return t.Links[k.name], nil
	}
	switch k.name {
	case "id":
		return t.ID, nil
	case "type":
		return t.Type, nil
	case "workflow":
		return t.Workflow, nil
	case "repo":
		r, err := f.p.ResolveRepo(t)
		return r.Name, err
	}
	return "", nil
}

// match reports whether each fact of reads has the same value in f.
func (f taskFacts) match(reads factReads) bool {
	for k, want := range reads {
		if got, err := f.value(k); err != nil || got != want {
			return false
		}
	}
	return true
}

// A TemplateError reports a text of a prompt that does not parse or does not
// execute as a template.
type TemplateError struct {
	// File is the prose file, or what the text is when no file holds it.
	File string
	// Line is the line of the error in File, from 1, or 0 if not known.
	Line int
	// Msg says what is wrong.
	Msg string
}

// Error describes e in one line.
func (e *TemplateError) Error() string {
	where := e.File
	if e.Line > 0 {
		where = fmt.Sprintf("%s:%d", e.File, e.Line)
	}
	return fmt.Sprintf("prompt: %s: %s", where, e.Msg)
}

var (
	templateErrorPattern = regexp.MustCompile(`^(\d+):(?:\d+:)? (?:executing ".*?" )?(.*)$`)
	missingKey           = regexp.MustCompile(`map has no entry for key "([a-zA-Z0-9_]+)"`)
)

// templateError turns err, from the template of file, into a
// [TemplateError]. skipped is the number of lines of the file ahead of the
// template.
func templateError(file string, skipped int, err error) *TemplateError {
	msg := strings.TrimPrefix(err.Error(), "template: "+file+":")
	m := templateErrorPattern.FindStringSubmatch(msg)
	if m == nil {
		return &TemplateError{File: file, Msg: msg}
	}
	line, _ := strconv.Atoi(m[1])
	return &TemplateError{File: file, Line: line + skipped, Msg: m[2]}
}

// parseTemplate parses text as a template of the prose: the Go
// [text/template] language with the functions project, setting, task, label
// and link, and no other. No function reads the time, the environment or a
// file, so the output depends on the project and the facts only. reads
// receives each fact of facts that the template reads.
func (p *Project) parseTemplate(file, text string, facts taskFacts, reads factReads) (*template.Template, error) {
	read := func(k factKey) (string, error) {
		v, err := facts.value(k)
		if err == nil {
			reads[k] = v
		}
		return v, err
	}
	fields := map[string]bool{}
	tmpl, err := template.New(file).Option("missingkey=error").Funcs(template.FuncMap{
		"project": func() map[string]string {
			return map[string]string{"name": p.Config.Name, "prefix": p.Config.Prefix, "root": p.Root}
		},
		"setting": func() map[string]string {
			out := map[string]string{}
			for n, v := range p.Config.Settings {
				out[n] = v
			}
			return out
		},
		"task": func() (map[string]string, error) {
			out := map[string]string{}
			for _, n := range taskFieldNames {
				if !fields[n] {
					continue
				}
				v, err := read(factKey{factTask, n})
				if err != nil {
					return nil, err
				}
				out[n] = v
			}
			return out, nil
		},
		"label": func(name string) (string, error) { return read(factKey{factLabel, name}) },
		"link":  func(kind string) (string, error) { return read(factKey{factLink, kind}) },
	}).Parse(text)
	if err != nil {
		return nil, err
	}
	for _, t := range tmpl.Templates() {
		if t.Tree != nil {
			usedTaskFields(t.Root, fields)
		}
	}
	return tmpl, nil
}

// usedTaskFields adds to out each field of task that the tree of n names. A
// use of task as a whole adds all of them. It lets a composition that reads
// only {{task.type}} serve each task of that type.
func usedTaskFields(n parse.Node, out map[string]bool) {
	branch := func(b *parse.BranchNode) {
		usedTaskFields(b.Pipe, out)
		usedTaskFields(b.List, out)
		usedTaskFields(b.ElseList, out)
	}
	switch n := n.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}
		for _, c := range n.Nodes {
			usedTaskFields(c, out)
		}
	case *parse.PipeNode:
		if n == nil {
			return
		}
		for _, c := range n.Cmds {
			usedTaskFields(c, out)
		}
	case *parse.CommandNode:
		for _, a := range n.Args {
			usedTaskFields(a, out)
		}
	case *parse.ActionNode:
		usedTaskFields(n.Pipe, out)
	case *parse.TemplateNode:
		usedTaskFields(n.Pipe, out)
	case *parse.IfNode:
		branch(&n.BranchNode)
	case *parse.RangeNode:
		branch(&n.BranchNode)
	case *parse.WithNode:
		branch(&n.BranchNode)
	case *parse.ChainNode:
		if id, ok := n.Node.(*parse.IdentifierNode); ok && id.Ident == factTask && len(n.Field) > 0 {
			out[n.Field[0]] = true
			return
		}
		usedTaskFields(n.Node, out)
	case *parse.IdentifierNode:
		if n.Ident == factTask {
			for _, f := range taskFieldNames {
				out[f] = true
			}
		}
	}
}

// render executes text, the content of file after skipped lines, as a
// template over facts.
func (p *Project) render(file string, skipped int, text string, facts taskFacts, reads factReads) (string, error) {
	tmpl, err := p.parseTemplate(file, text, facts, reads)
	if err != nil {
		return "", templateError(file, skipped, err)
	}
	var b strings.Builder
	if err := tmpl.Execute(&b, nil); err != nil {
		return "", templateError(file, skipped, err)
	}
	return b.String(), nil
}

// renderer is [Project.render] for one composition.
func (p *Project) renderer(facts taskFacts, reads factReads) profile.Renderer {
	return func(file string, skipped int, text string) (string, error) {
		return p.render(file, skipped, text, facts, reads)
	}
}

// generatedName matches a {{ name }} of one dotted name.
var generatedName = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// fillGenerated fills the project and setting names of a generated entry.
// The entry quotes strings of the profile, such as a check command, which are
// not templates, so every other text stays as it is.
func (p *Project) fillGenerated(entry string) string {
	values := map[string]string{
		"project.name":   p.Config.Name,
		"project.prefix": p.Config.Prefix,
		"project.root":   p.Root,
	}
	for n, v := range p.Config.Settings {
		values["setting."+n] = v
	}
	return generatedName.ReplaceAllStringFunc(entry, func(m string) string {
		if v, ok := values[generatedName.FindStringSubmatch(m)[1]]; ok {
			return v
		}
		return m
	})
}

// settingNamed matches the name of a setting in an action of a template.
var settingNamed = regexp.MustCompile(`\{\{[^{}]*?\bsetting\.([a-zA-Z0-9_]+)`)

// unsetSetting returns the name of the setting with no value that made err,
// or "" if err is not such an error.
func (p *Project) unsetSetting(err error) string {
	var te *TemplateError
	if !errors.As(err, &te) {
		return ""
	}
	m := missingKey.FindStringSubmatch(te.Msg)
	if m == nil {
		return ""
	}
	if _, ok := p.Config.Settings[m[1]]; ok {
		return ""
	}
	if !slices.Contains(p.Profile.ProseFilesNaming(settingNamed, m[1]), te.File) {
		return ""
	}
	return m[1]
}

// explainSetting turns an error about a setting with no value into one that
// names the prose files that use the setting. Any other error returns
// unchanged.
func (p *Project) explainSetting(err error) error {
	name := p.unsetSetting(err)
	if name == "" {
		return err
	}
	files := p.Profile.ProseFilesNaming(settingNamed, name)
	return fmt.Errorf("prompt: %s names setting %s, and %s supplies no value for it", strings.Join(files, ", "), name, filepath.Join(p.Root, ConfigFile))
}

// CheckProseTemplates parses each prose file of the project's profile and
// executes it with no task. It returns one error for each file that fails,
// and one for all the files that use the same setting with no value. A
// declared setting with no value is not an error here, because
// [Project.SettingProblems] reports it.
func (p *Project) CheckProseTemplates() []error {
	errs := checkProse(p.Profile, func(file string, skipped int, text string) error {
		_, err := p.render(file, skipped, text, taskFacts{p: p}, factReads{})
		if name := p.unsetSetting(err); name != "" {
			if _, declared := p.Profile.Settings[name]; declared {
				return nil
			}
		}
		return p.explainSetting(err)
	})
	seen := map[string]bool{}
	return slices.DeleteFunc(errs, func(err error) bool {
		dup := seen[err.Error()]
		seen[err.Error()] = true
		return dup
	})
}

// ParseProseTemplates parses each prose file of prof, with no project to
// execute it in, and returns one error for each file that does not parse.
func ParseProseTemplates(prof *profile.Profile) []error {
	p := &Project{Profile: prof}
	return checkProse(prof, func(file string, skipped int, text string) error {
		if _, err := p.parseTemplate(file, text, taskFacts{p: p}, factReads{}); err != nil {
			return templateError(file, skipped, err)
		}
		return nil
	})
}

func checkProse(prof *profile.Profile, check func(file string, skipped int, text string) error) []error {
	var out []error
	for _, file := range prof.ProseFiles() {
		text, skipped, err := profile.ReadProseAt(file)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			err = check(file, skipped, text)
		}
		if err != nil {
			out = append(out, err)
		}
	}
	return out
}
