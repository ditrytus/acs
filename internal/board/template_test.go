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
	c, err := p.ComposePrompt("dev", "", task)
	if err != nil {
		t.Fatal(err)
	}
	return c.Text
}

func TestTemplateLabelAndLinkOfAMissingNameAreEmpty(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	p, _ := templateProject(t, nil, `[{{task.type}} {{task.workflow}} {{task.repo}}] {{with task}}{{.id}}{{end}}`)
	p.Config.Repos = map[string]RepoConfig{"tool": {Workdir: "."}}
	task := &Task{ID: "T-1", Type: "bug", Workflow: "delivery", Labels: map[string]string{"repo": "tool"}}
	if got, want := composeFor(t, p, task), "[bug delivery tool] T-1"; !strings.Contains(got, want) {
		t.Errorf("prompt = %q, want it to hold %q", got, want)
	}
}

func TestTemplateCompositionIsSharedByTasksThatReadTheSameFacts(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	p, _ := templateProject(t, nil, `task {{task.id}}`)
	composeFor(t, p, &Task{ID: "T-1"})
	if got := composeFor(t, p, &Task{ID: "T-2"}); !strings.Contains(got, "task T-2") {
		t.Errorf("prompt = %q, want task T-2", got)
	}
}

func TestTemplateSettingWithNoValueNamesTheFilesEvenInACondition(t *testing.T) {
	t.Parallel()
	p, file := templateProject(t, nil, "{{if eq setting.review_team \"x\"}}x{{end}}\n")
	note := filepath.Join(filepath.Dir(p.Profile.Path), "notes", "new", "dev.md")
	writeText(t, note, "ask {{setting.review_team}}\n")
	_, err := p.ComposePrompt("dev", "", nil)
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
	t.Parallel()
	for name, tc := range map[string]struct {
		prose string
		line  int
	}{
		"unknown function":          {"one\n{{no.such.fact}}\n", 2},
		"unknown field":             {"{{project.nope}}\n", 1},
		"after a frontmatter block": {"---\ntitle: x\n---\n\none\n{{task.nope \n", 7},
	} {
		p, file := templateProject(t, nil, tc.prose)
		_, err := p.ComposePrompt("dev", "", nil)
		var te *TemplateError
		if !errors.As(err, &te) || te.File != file || te.Line != tc.line {
			t.Errorf("%s: error = %v, want %s line %d", name, err, file, tc.line)
		}
	}
}

func TestCheckProseTemplatesReportsEachFileThatFails(t *testing.T) {
	t.Parallel()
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

// A generated entry quotes strings of the profile's YAML, such as a check
// command, which are not templates.
func TestTemplateGeneratedEntryTakesTheStringsOfTheProfileAsTheyAre(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	writeText(t, path, `
profile: p
agents:
  dev: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    initial: new
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: [dev], validate: [check: "docker inspect --format '{{json .State}}' {{project.name}}"]}
`)
	writeText(t, filepath.Join(filepath.Dir(path), "agents", "dev.md"), "You are the dev.\n")
	p := newProject(t, path)
	c, err := p.ComposePrompt("dev", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "--format '{{json .State}}' " + p.Config.Name; !strings.Contains(c.Text, want) {
		t.Errorf("prompt = %q, want it to hold %q", c.Text, want)
	}
}

func TestCheckProseTemplatesLeavesADeclaredSettingToTheSettingCheck(t *testing.T) {
	t.Parallel()
	p, file := templateProject(t, nil, "ask {{setting.review_team}}\n")
	note := filepath.Join(filepath.Dir(p.Profile.Path), "notes", "new", "dev.md")
	writeText(t, note, "ask {{setting.review_team}}\n")
	if errs := p.CheckProseTemplates(); len(errs) != 0 {
		t.Errorf("errors = %v, want none: the setting is declared and missing", errs)
	}

	writeText(t, file, "ask {{setting.other}}\n")
	writeText(t, note, "ask {{setting.other}}\n")
	errs := p.CheckProseTemplates()
	if len(errs) != 1 {
		t.Fatalf("errors = %v, want one for the setting that no profile declares", errs)
	}
	for _, want := range []string{file, note, "names setting other"} {
		if !strings.Contains(errs[0].Error(), want) {
			t.Errorf("error = %q, want it to hold %q", errs[0], want)
		}
	}
}

// A template runs with no data, so an action that reads the dot there would
// print <no value> or <nil> into the prompt.
func TestCheckProseTemplatesRefusesAnActionThatReadsNoValue(t *testing.T) {
	t.Parallel()
	for _, prose := range []string{
		"{{.}}\n", "{{$}}\n", "{{print .}}\n", `{{printf "%s" .}}` + "\n",
		`{{define "a"}}A{{.}}{{end}}{{template "a"}}` + "\n",
		`{{if label "x"}}{{.}}{{end}}` + "\n",
		`{{with label "x"}}{{$}}{{end}}` + "\n",
		`{{with label "x"}}a{{else}}{{.}}{{end}}` + "\n",
	} {
		p, file := templateProject(t, nil, prose)
		errs := p.CheckProseTemplates()
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), file+":1") {
			t.Errorf("%q: errors = %v, want one for %s line 1", prose, errs, file)
		}
		if _, err := p.ComposePrompt("dev", "", nil); err == nil {
			t.Errorf("%q: composed, want a refusal", prose)
		}
	}
}

func TestTemplateDotThatABlockSetsIsRead(t *testing.T) {
	t.Parallel()
	p, _ := templateProject(t, nil, `{{with label "repo"}}in {{.}}{{end}} {{range len "ab"}}{{.}}{{end}}`+
		` {{define "a"}}[{{.}}{{$}}]{{end}}{{template "a" "x"}}`)
	task := &Task{ID: "T-1", Labels: map[string]string{"repo": "tool"}}
	if got, want := composeFor(t, p, task), "in tool 01 [xx]"; !strings.Contains(got, want) {
		t.Errorf("prompt = %q, want it to hold %q", got, want)
	}
}
