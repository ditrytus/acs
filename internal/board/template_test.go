package board

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templateProject is a [settingsProject] whose dev agent file holds prose.
func templateProject(t *testing.T, values Settings, prose string) (p *Project, file string) {
	t.Helper()
	p = settingsProject(t, values)
	file = filepath.Join(filepath.Dir(p.Profile.Path), "agents", "dev.md")
	writeText(t, file, prose)
	return p, file
}

func composeFor(t *testing.T, p *Project, task *Task) string {
	t.Helper()
	c, err := p.ComposeTaskPrompt("dev", "", task)
	if err != nil {
		t.Fatal(err)
	}
	return c.Text
}

func TestTemplateLabelAndLinkOfAMissingNameAreEmpty(t *testing.T) {
	p, _ := templateProject(t, nil, `label [{{label "repo"}}] link [{{link "pr"}}] id [{{task.id}}]`)
	for name, tc := range map[string]struct {
		task *Task
		want string
	}{
		"no task":      {nil, "label [] link [] id []"},
		"missing name": {&Task{ID: "T-1", Labels: map[string]string{"emoji": "x"}}, "label [] link [] id [T-1]"},
		"present": {
			&Task{ID: "T-2", Labels: map[string]string{"repo": "tool"}, Links: map[string]string{"pr": "https://example.com/1"}},
			"label [tool] link [https://example.com/1] id [T-2]",
		},
	} {
		if got := composeFor(t, p, tc.task); !strings.Contains(got, tc.want) {
			t.Errorf("%s: prompt = %q, want it to hold %q", name, got, tc.want)
		}
	}
}

func TestTemplateTaskFactsAreThoseOfTheTask(t *testing.T) {
	p, _ := templateProject(t, nil, `[{{task.type}} {{task.workflow}} {{task.repo}}] {{with task}}{{.id}}{{end}}`)
	p.Config.Repos = map[string]RepoConfig{"tool": {Workdir: "."}}
	task := &Task{ID: "T-1", Type: "bug", Workflow: "delivery", Labels: map[string]string{"repo": "tool"}}
	if got, want := composeFor(t, p, task), "[bug delivery tool] T-1"; !strings.Contains(got, want) {
		t.Errorf("prompt = %q, want it to hold %q", got, want)
	}
}

func TestTemplateCompositionIsSharedByTasksThatReadTheSameFacts(t *testing.T) {
	p, _ := templateProject(t, nil, `{{if label "repo"}}in a repo{{end}} {{if eq task.type "bug"}}a bug{{end}}`)
	composed := 0
	p.onCompose = func(string) { composed++ }
	first := composeFor(t, p, &Task{ID: "T-1", Type: "bug", Labels: map[string]string{"emoji": "x"}})
	if second := composeFor(t, p, &Task{ID: "T-2", Type: "bug"}); second != first || composed != 1 {
		t.Errorf("two tasks with the same facts: compositions = %d, want 1", composed)
	}
	third := composeFor(t, p, &Task{ID: "T-3", Type: "bug", Labels: map[string]string{"repo": "tool"}})
	if composed != 2 || !strings.Contains(third, "in a repo") {
		t.Errorf("a task with the label: compositions = %d, prompt = %q", composed, third)
	}
	if fourth := composeFor(t, p, &Task{ID: "T-4", Type: "feature"}); composed != 3 || strings.Contains(fourth, "a bug") {
		t.Errorf("a task of another type: compositions = %d, prompt = %q", composed, fourth)
	}
}

func TestTemplateTaskIDGivesEachTaskItsOwnComposition(t *testing.T) {
	p, _ := templateProject(t, nil, `task {{task.id}}`)
	composeFor(t, p, &Task{ID: "T-1"})
	if got := composeFor(t, p, &Task{ID: "T-2"}); !strings.Contains(got, "task T-2") {
		t.Errorf("prompt = %q, want task T-2", got)
	}
}

func TestTemplateSettingWithNoValueNamesTheFilesEvenInACondition(t *testing.T) {
	p, file := templateProject(t, nil, "{{if eq setting.review_team \"x\"}}x{{end}}\n")
	note := filepath.Join(filepath.Dir(p.Profile.Path), "notes", "new", "dev.md")
	writeText(t, note, "ask {{setting.review_team}}\n")
	_, err := p.ComposePrompt("dev", "")
	if err == nil {
		t.Fatal("a setting with no value composed")
	}
	for _, want := range []string{file, note, "names setting review_team"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to hold %q", err, want)
		}
	}
}

func TestTemplateErrorNamesTheLineOfTheFile(t *testing.T) {
	for name, tc := range map[string]struct {
		prose string
		line  int
	}{
		"unknown function":          {"one\n{{no.such.fact}}\n", 2},
		"unknown field":             {"{{project.nope}}\n", 1},
		"after a frontmatter block": {"---\ntitle: x\n---\n\none\n{{task.nope \n", 7},
	} {
		p, file := templateProject(t, nil, tc.prose)
		_, err := p.ComposePrompt("dev", "")
		var te *TemplateError
		if !errors.As(err, &te) || te.File != file || te.Line != tc.line {
			t.Errorf("%s: error = %v, want %s line %d", name, err, file, tc.line)
		}
	}
}

func TestCheckProseTemplatesReportsEachFileThatFails(t *testing.T) {
	p, file := templateProject(t, nil, "{{if}}\n")
	note := filepath.Join(filepath.Dir(p.Profile.Path), "notes", "new", "dev.md")
	writeText(t, note, "run ${{ matrix.os }}\n")
	var got []string
	for _, err := range p.CheckProseTemplates() {
		got = append(got, err.Error())
	}
	all := strings.Join(got, "\n")
	if len(got) != 2 || !strings.Contains(all, file+":1:") || !strings.Contains(all, note+":1:") {
		t.Errorf("errors = %q, want one for %s and one for %s", got, file, note)
	}
	writeText(t, file, `a literal {{"{{"}} stays`+"\n")
	if err := os.Remove(note); err != nil {
		t.Fatal(err)
	}
	if errs := p.CheckProseTemplates(); len(errs) != 0 {
		t.Errorf("errors = %v, want none for an escaped brace", errs)
	}
}
