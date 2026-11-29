package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

const scriptsProfile = `
profile: scripts
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:   {category: todo,   owner: human}
      doing: {category: active, owner: human}
      done:  {category: done,   final: true}
    transitions:
      start:  {from: new, to: doing, restrict: human, validate: [{check: make check}, {check: ./tools/in-workdir.sh --fast}]}
      finish: {from: doing, to: done, restrict: human, validate: [{repo-check: true}]}
`

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func initScriptsProject(t *testing.T, cfg board.Config) string {
	t.Helper()
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"profile.yaml": scriptsProfile})
	cfg.Name, cfg.Prefix, cfg.Profile = "s", "S", "profile.yaml"
	cfg.Checkpoint, cfg.Fixture = board.CheckpointOff, true
	if _, err := board.Init(root, cfg, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCheckReportsAMissingRepositoryCheck(t *testing.T) {
	root := initScriptsProject(t, board.Config{
		Workdir: "code",
		Check:   "scripts/own.sh --all",
		Repos:   map[string]board.RepoConfig{"web": {Workdir: "web", Check: "scripts/web.sh"}},
	})
	writeFiles(t, root, map[string]string{"code/tools/in-workdir.sh": ""})

	out, err := captureStdout(t, func() error { return runCheck(root, nil) })
	if err == nil {
		t.Fatal("runCheck = nil error, want an error for the missing scripts")
	}
	for _, want := range []string{
		"check of acs.yaml: check scripts/own.sh not found at " + filepath.Join(root, "scripts", "own.sh") + "\n",
		"repository web of acs.yaml: check scripts/web.sh not found at " + filepath.Join(root, "scripts", "web.sh") + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "transition ") {
		t.Errorf("a shell command and a script of the workdir are not missing:\n%s", out)
	}
}

func TestCheckFindsAScriptBesideAcsYAMLOrInTheWorkdir(t *testing.T) {
	root := initScriptsProject(t, board.Config{
		Workdir: "code",
		Check:   "scripts/beside-config.sh",
		Repos:   map[string]board.RepoConfig{"web": {Workdir: "web", Check: "scripts/in-web.sh"}},
	})
	writeFiles(t, root, map[string]string{
		"code/tools/in-workdir.sh": "",
		"scripts/beside-config.sh": "",
		"web/scripts/in-web.sh":    "",
	})

	if out, err := captureStdout(t, func() error { return runCheck(root, nil) }); err != nil {
		t.Fatalf("runCheck: %v\n%s", err, out)
	}
}

func TestCheckReportsADirectoryAndAnUnusedTriggerAsMissingScripts(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"tools/in-workdir.sh/keep": "",
		"profile.yaml":             scriptsProfile + "triggers:\n  unused: {probe: triggers/unused.sh}\n",
	})

	out, err := captureStdout(t, func() error { return runCheck("", []string{filepath.Join(root, "profile.yaml")}) })
	if err == nil {
		t.Fatal("runCheck = nil error, want an error for the missing scripts")
	}
	for _, want := range []string{
		"transition start of workflow w: check ./tools/in-workdir.sh not a readable file at " + filepath.Join(root, "tools", "in-workdir.sh") + "\n",
		"trigger unused: probe triggers/unused.sh not found at " + filepath.Join(root, "triggers", "unused.sh") + "\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCheckOfAProfileFileDoesNotReportAScriptThatAWorkdirCanHold(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"profile.yaml": scriptsProfile})

	out, err := captureStdout(t, func() error { return runCheck("", []string{filepath.Join(root, "profile.yaml")}) })
	if err != nil {
		t.Fatalf("runCheck: %v\n%s", err, out)
	}
}

func TestCheckLooksInTheWorkdirWhenTheStatBesideTheProfileFails(t *testing.T) {
	root := initScriptsProject(t, board.Config{Workdir: "code"})
	writeFiles(t, root, map[string]string{
		"tools":                    "a file where the profile's folder has no folder",
		"code/tools/in-workdir.sh": "",
	})

	if out, err := captureStdout(t, func() error { return runCheck(root, nil) }); err != nil {
		t.Fatalf("runCheck: %v\n%s", err, out)
	}
}
