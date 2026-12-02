package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const settingsProfileYAML = `
profile: lib
settings:
  review_team: the team that reviews a PR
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
      finish: {from: new, to: done, restrict: [dev, human], validate: [check: "printf 'T=%s\n' \"$ACS_SETTING_REVIEW_TEAM\""]}
`

func settingsProject(t *testing.T, values Settings) *Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "notes", "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(settingsProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	p.Config.Settings = values
	return p
}

func TestSettingsConfigAcceptsScalars(t *testing.T) {
	t.Parallel()
	var c Config
	if err := yaml.Unmarshal([]byte("settings:\n  review_team: platform\n  retries: 3\n  strict: true\n"), &c); err != nil {
		t.Fatal(err)
	}
	if c.Settings["review_team"] != "platform" || c.Settings["retries"] != "3" || c.Settings["strict"] != "true" {
		t.Errorf("Settings = %v", c.Settings)
	}
}

func TestSettingsConfigRefusesWhatIsNotAScalarOrAName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ yaml, key string }{
		{"settings:\n  review_team: [a, b]\n", "settings.review_team"},
		{"settings:\n  review_team: {a: b}\n", "settings.review_team"},
		{"settings:\n  review_team:\n", "settings.review_team"},
		{"settings:\n  Review-Team: x\n", "settings.Review-Team"},
		{"settings:\n  1team: x\n", "settings.1team"},
	} {
		var c Config
		err := yaml.Unmarshal([]byte(tc.yaml), &c)
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%q: error = %v, want it to name %s", tc.yaml, err, tc.key)
		}
	}
}

func TestSettingProblems(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, nil)
	missing, undeclared := p.SettingProblems()
	if len(undeclared) != 0 || len(missing) != 1 {
		t.Fatalf("missing = %v, undeclared = %v", missing, undeclared)
	}
	for _, want := range []string{`"review_team"`, "the team that reviews a PR", p.Profile.Path, filepath.Join(p.Root, ConfigFile)} {
		if !strings.Contains(missing[0], want) {
			t.Errorf("missing line %q lacks %q", missing[0], want)
		}
	}

	p.Config.Settings = Settings{"review_team": "platform", "other": "x"}
	missing, undeclared = p.SettingProblems()
	if len(missing) != 0 || len(undeclared) != 1 || !strings.Contains(undeclared[0], `"other"`) {
		t.Errorf("missing = %v, undeclared = %v, want one warning that names other", missing, undeclared)
	}
}

func TestProbeEnvCarriesEachSetting(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, Settings{"review_team": "platform", "max_retries": "3"})
	task := mustCreate(t, p, "work")
	env := strings.Join(p.probeEnv(task), "\n")
	for _, want := range []string{"ACS_SETTING_REVIEW_TEAM=platform", "ACS_SETTING_MAX_RETRIES=3"} {
		if !strings.Contains(env, want) {
			t.Errorf("probeEnv lacks %s:\n%s", want, env)
		}
	}
}

func TestProbeEnvOfAProjectWithoutSettingsHasNone(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_SETTING_REVIEW_TEAM", "leaked")
	p := settingsProject(t, nil)
	task := mustCreate(t, p, "work")
	for _, kv := range append(callerEnviron(), p.probeEnv(task)...) {
		if strings.HasPrefix(kv, acsSettingPrefix) {
			t.Errorf("environment carries %s", kv)
		}
	}
}

func TestCheckSeesTheSetting(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, Settings{"review_team": "platform"})
	task := mustCreate(t, p, "work")
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if got, want := checkRanEvent(t, p, task.ID).Output, "T=platform"; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}

func TestComposeFillsASettingInANoteAndAnAgentFile(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, Settings{"review_team": "platform"})
	dir := filepath.Dir(p.Profile.Path)
	write := func(rel, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("agents/dev.md", "agent asks the {{setting.review_team}} team")
	write("notes/new/dev.md", "note asks the {{ setting.review_team }} team")
	c, err := p.ComposePrompt("dev", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"agent asks the platform team", "note asks the platform team"} {
		if !strings.Contains(c.Text, want) {
			t.Errorf("composed prompt lacks %q:\n%s", want, c.Text)
		}
	}
}

func TestComposeFailsOnASettingWithNoValue(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, nil)
	dir := filepath.Dir(p.Profile.Path)
	file := filepath.Join(dir, "agents", "dev.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("ask the {{setting.review_team}} team\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := p.ComposePrompt("dev", "", nil)
	if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "review_team") {
		t.Errorf("error = %v, want it to name %s and review_team", err, file)
	}
}

func TestExampleProjectSuppliesTheSettingsOfItsLibrary(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../examples/settings/acs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, "../../examples/settings/profile.yaml")
	p.Config.Settings = c.Settings
	if missing, undeclared := p.SettingProblems(); len(missing)+len(undeclared) != 0 {
		t.Errorf("missing = %v, undeclared = %v", missing, undeclared)
	}
}

func TestComposeNamesTheFileOfASpacedSettingWithNoValue(t *testing.T) {
	t.Parallel()
	p := settingsProject(t, nil)
	dir := filepath.Dir(p.Profile.Path)
	other := filepath.Join(dir, "notes", "new", "dev.md")
	spaced := filepath.Join(dir, "agents", "dev.md")
	if err := os.MkdirAll(filepath.Dir(spaced), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spaced, []byte("ask the {{ setting.review }} team\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("ask the {{setting.review_team}} team\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.Config.Settings = Settings{"review_team": "platform"}
	_, err := p.ComposePrompt("dev", "", nil)
	if err == nil || !strings.Contains(err.Error(), spaced) || strings.Contains(err.Error(), other) {
		t.Errorf("error = %v, want it to name only %s", err, spaced)
	}
}

func TestSettingsConfigExpandsALeadingTildeOfAString(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := "settings:\n  wiki: ~/notes\n  quoted: \"~/a\"\n  plain: /x/~/y\n  other: ~user/x\n  num: 3\n  flag: true\n"
	var c Config
	if err := yaml.Unmarshal([]byte(src), &c); err != nil {
		t.Fatal(err)
	}
	want := Settings{
		"wiki":   filepath.Join(home, "notes"),
		"quoted": filepath.Join(home, "a"),
		"plain":  "/x/~/y",
		"other":  "~user/x",
		"num":    "3",
		"flag":   "true",
	}
	for k, v := range want {
		if c.Settings[k] != v {
			t.Errorf("Settings[%q] = %q, want %q", k, c.Settings[k], v)
		}
	}
}
