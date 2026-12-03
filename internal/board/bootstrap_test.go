package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

// libraryProfilePath writes a small, complete library profile in a
// directory of its own, and returns its path: what a generated
// root/profile.yaml's extends: line names in these tests, standing in for
// a name the profile search path would otherwise resolve.
func libraryProfilePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	const body = `
profile: library
agents:
  coordinator: {model: opus, scope: project}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: coordinator}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBootstrapWritesAProfileThatExtendsRefAndPasses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ref := libraryProfilePath(t)

	wrote, err := Bootstrap(root, ref, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !wrote {
		t.Fatal("Bootstrap on an empty root must report wrote = true")
	}

	prof, err := profile.Load(filepath.Join(root, "profile.yaml"))
	if err != nil {
		t.Fatalf("the generated profile.yaml does not load: %v", err)
	}
	if prof.Name != "library" {
		t.Errorf("Name = %q, want the extended profile's own name", prof.Name)
	}

	data, err := os.ReadFile(filepath.Join(root, "agents", "coordinator.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, placeholder("where the code is")) {
		t.Error("with no --workdir, the coordinator's own prose must carry the code placeholder")
	}
	if !strings.Contains(text, placeholder("where the knowledge (design notes, decisions) lives")) {
		t.Error("with no --knowledge, the coordinator's own prose must carry the knowledge placeholder")
	}

	// AgentProse refuses while a placeholder is left in a file it needs:
	// the same rule that makes a composed prompt (acs prompt) refuse.
	if _, err := prof.AgentProse("coordinator", verbatim); err == nil {
		t.Error("AgentProse must refuse while agents/coordinator.md still has a placeholder")
	}
}

func TestBootstrapFillsFactsFromFlags(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ref := libraryProfilePath(t)

	if _, err := Bootstrap(root, ref, "/code/here", "/notes/here"); err != nil {
		t.Fatal(err)
	}

	prof, err := profile.Load(filepath.Join(root, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := prof.AgentProse("coordinator", verbatim)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "/code/here") || !strings.Contains(text, "/notes/here") {
		t.Errorf("prose = %q, want both facts filled in", text)
	}
	if profile.PlaceholderPattern.MatchString(text) {
		t.Error("with both flags given, no placeholder must be left")
	}
}

// TestComposedCoordinatorPromptHasProjectNameAndFacts is the acceptance
// criterion for `acs prompt --role coordinator` on a fresh project: the
// composed prompt names the project, from acs.yaml's own name, and
// carries the facts Bootstrap filled in from --workdir and --knowledge.
func TestComposedCoordinatorPromptHasProjectNameAndFacts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := Bootstrap(root, libraryProfilePath(t), "/code/here", "/notes/here"); err != nil {
		t.Fatal(err)
	}
	p, err := Init(root, Config{Name: "acme", Prefix: "AC", Profile: "profile.yaml", Checkpoint: CheckpointOff, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	c, err := p.ComposePrompt("coordinator", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.Text, "acme") {
		t.Errorf("composed prompt does not name the project %q: %q", "acme", c.Text)
	}
	if !strings.Contains(c.Text, "/code/here") || !strings.Contains(c.Text, "/notes/here") {
		t.Errorf("composed prompt does not carry both facts from the flags: %q", c.Text)
	}
}

func TestBootstrapNeverOverwritesAnExistingProfile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	existing := "profile: mine\nagents: {coordinator: {scope: project}}\ntask_types: {feature: delivery}\nworkflows: {delivery: {statuses: {new: {category: todo, owner: coordinator}}, transitions: []}}\n"
	if err := os.WriteFile(filepath.Join(root, "profile.yaml"), []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	wrote, err := Bootstrap(root, libraryProfilePath(t), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if wrote {
		t.Error("Bootstrap must not report wrote = true over an existing profile.yaml")
	}
	data, err := os.ReadFile(filepath.Join(root, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != existing {
		t.Error("Bootstrap must not touch an existing profile.yaml")
	}
	if _, err := os.Stat(filepath.Join(root, "agents", "coordinator.md")); !os.IsNotExist(err) {
		t.Error("Bootstrap must not write agents/coordinator.md either, when profile.yaml already exists")
	}
}

// TestBootstrapLeavesNothingBehindOnABadRef proves a human can simply fix
// a typo in --profile and run acs init again: a ref that does not resolve
// must not leave a stub profile.yaml in the way of a retry.
func TestBootstrapLeavesNothingBehindOnABadRef(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	_, err := Bootstrap(root, filepath.Join(t.TempDir(), "does-not-exist.yaml"), "", "")
	if err == nil {
		t.Fatal("a ref that does not resolve must be an error")
	}
	if _, err := os.Stat(filepath.Join(root, "profile.yaml")); !os.IsNotExist(err) {
		t.Error("Bootstrap must not leave profile.yaml behind after a bad ref")
	}
	if _, err := os.Stat(filepath.Join(root, "agents", "coordinator.md")); !os.IsNotExist(err) {
		t.Error("Bootstrap must not leave agents/coordinator.md behind after a bad ref")
	}
}

func TestScanPlaceholdersReportsFileAndLine(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := Bootstrap(root, libraryProfilePath(t), "", ""); err != nil {
		t.Fatal(err)
	}

	refs, err := ScanPlaceholders(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("ScanPlaceholders = %+v, want exactly the two facts Bootstrap left unfilled", refs)
	}
	for _, r := range refs {
		if r.Path != filepath.Join("agents", "coordinator.md") {
			t.Errorf("Path = %q, want agents/coordinator.md", r.Path)
		}
		if r.Line <= 0 {
			t.Errorf("Line = %d, want a positive line number", r.Line)
		}
	}
}

// TestScanPlaceholdersSkipsGeneratedFiles proves the walk never opens
// BOARD.log, BOARD.md or prompts/: a placeholder marker could never appear
// there, but they can be large or hold content ScanPlaceholders has no
// business reading.
func TestScanPlaceholdersSkipsGeneratedFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, LogFile), []byte(placeholder("x")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, BoardFile), []byte(placeholder("x")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, PromptDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, PromptDir, "p.md"), []byte(placeholder("x")), 0o644); err != nil {
		t.Fatal(err)
	}

	refs, err := ScanPlaceholders(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 0 {
		t.Errorf("ScanPlaceholders = %+v, want none: only generated files carry a marker here", refs)
	}
}

// verbatim renders a prose file as it is.
func verbatim(_ string, _ int, text string) (string, error) { return text, nil }

// TestInitKeepsTheHomeShorthandInAcsYaml proves that the check of a
// configuration does not expand the paths that [Init] writes.
func TestInitKeepsTheHomeShorthandInAcsYaml(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := Config{Name: "acme", Prefix: "AC", Profile: libraryProfilePath(t), Checkpoint: CheckpointOff, Fixture: true,
		Repos: map[string]RepoConfig{"other": {Workdir: "~/code"}}}
	if _, err := Init(root, cfg, noEnv); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "workdir: ~/code") {
		t.Errorf("acs.yaml = %q, want the workdir as it was given", data)
	}
}
