package board

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/harness/claudecode"
)

func stateOf(states []HookScriptState, dir string) HookScriptState {
	for _, s := range states {
		if s.EventDir == dir {
			return s
		}
	}
	return HookScriptState{}
}

func linkStateOf(links []HookLink, name string) HookLink {
	for _, l := range links {
		if l.Name == name {
			return l
		}
	}
	return HookLink{}
}

func TestInstallWritesAScriptForEachKind(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()

	states, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(states) != 10 {
		t.Fatalf("got %d states, want 10", len(states))
	}
	for _, dirName := range []string{"SessionStart", "UserPromptSubmit", "Stop", "SessionEnd", "Notification", "PostToolUse", "PermissionRequest", "PreToolUse", "PostToolUseFailure", "StopFailure"} {
		s := stateOf(states, dirName)
		if s.State != HookInstalled {
			t.Errorf("%s: state = %q, want installed", dirName, s.State)
		}
		data, err := os.ReadFile(s.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !h.IsHookScript(data) {
			t.Errorf("%s: the written script is not recognized as ours", dirName)
		}
		info, err := os.Stat(s.Path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&0o111 == 0 {
			t.Errorf("%s: the script is not executable", dirName)
		}
	}
}

func TestInstallRefusesAMissingDir(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := InstallHooks(h, dir, ""); err == nil {
		t.Error("install must refuse a hook directory that does not exist")
	}
}

func TestInstallIsIdempotent(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()

	first, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("state changed: %+v vs %+v", first, second)
	}
}

// TestStatusReportsAnOutdatedScript covers the drop-ins `acs hooks install`
// wrote before the hook script stopped guarding on the environment itself
// (ACS-134): the marker is still there, so it is acs's own, but its exact
// bytes are not what [claudecode.claudeCode.HookScript] writes today.
func TestStatusReportsAnOutdatedScript(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()
	eventPath := filepath.Join(dir, "SessionStart.d")
	if err := os.MkdirAll(eventPath, 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(eventPath, h.HookScriptName())
	old := "#!/bin/sh\n# managed by acs hooks install; see acs hooks status and acs hooks uninstall.\nif [ -z \"$ACS_AGENT\" ] || [ -z \"$ACS_BOARD\" ]; then\n\tcat >/dev/null\n\texit 0\nfi\nacs hook session-start\nexit 0\n"
	if err := os.WriteFile(scriptPath, []byte(old), 0o755); err != nil {
		t.Fatal(err)
	}

	states, err := ScanHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if s := stateOf(states, "SessionStart"); s.State != HookOutdated {
		t.Errorf("state = %q, want outdated", s.State)
	}
}

// TestInstallRewritesAnOutdatedScript proves that `acs hooks install`
// treats [HookOutdated] the same as [HookMissing]: it overwrites the old
// drop-in with today's shape, rather than leaving it in place the way it
// leaves a genuinely foreign script.
func TestInstallRewritesAnOutdatedScript(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()
	eventPath := filepath.Join(dir, "SessionStart.d")
	if err := os.MkdirAll(eventPath, 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(eventPath, h.HookScriptName())
	old := "#!/bin/sh\n# managed by acs hooks install; see acs hooks status and acs hooks uninstall.\nif [ -z \"$ACS_AGENT\" ] || [ -z \"$ACS_BOARD\" ]; then\n\tcat >/dev/null\n\texit 0\nfi\nacs hook session-start\nexit 0\n"
	if err := os.WriteFile(scriptPath, []byte(old), 0o755); err != nil {
		t.Fatal(err)
	}

	states, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if s := stateOf(states, "SessionStart"); s.State != HookInstalled {
		t.Errorf("state = %q, want installed after install rewrites it", s.State)
	}
	got, err := os.ReadFile(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := h.HookScript(harness.HookSessionStart)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("install did not rewrite the outdated script:\n%s", got)
	}
}

func TestInstallLeavesAForeignScriptAlone(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()
	eventPath := filepath.Join(dir, "SessionStart.d")
	if err := os.MkdirAll(eventPath, 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(eventPath, h.HookScriptName())
	foreign := []byte("#!/bin/sh\necho not acs\n")
	if err := os.WriteFile(scriptPath, foreign, 0o755); err != nil {
		t.Fatal(err)
	}

	states, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if s := stateOf(states, "SessionStart"); s.State != HookForeign {
		t.Errorf("state = %q, want foreign", s.State)
	}
	got, err := os.ReadFile(scriptPath)
	if err != nil || string(got) != string(foreign) {
		t.Errorf("the foreign script was touched: %q", got)
	}
}

// setupProjectHook creates one executable drop-in under root's own hooks
// directory for eventDir, standing in for a hand-linked project hook such
// as this project's own SessionStart companion script.
func setupProjectHook(t *testing.T, root, eventDir, name, content string) string {
	t.Helper()
	dir := filepath.Join(root, "hooks", eventDir+".d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestInstallLinksProjectHooks(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir, root := t.TempDir(), t.TempDir()
	target := setupProjectHook(t, root, "SessionStart", "25-companion.sh", "#!/bin/sh\necho hi\n")

	states, err := InstallHooks(h, dir, root)
	if err != nil {
		t.Fatal(err)
	}
	link := linkStateOf(stateOf(states, "SessionStart").Links, "25-companion.sh")
	if link.State != HookInstalled {
		t.Fatalf("link state = %q, want installed", link.State)
	}
	linkPath := filepath.Join(dir, "SessionStart.d", "25-companion.sh")
	got, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("link resolves to %q, want %q", got, want)
	}
}

func TestInstallLeavesAForeignLinkAlone(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir, root := t.TempDir(), t.TempDir()
	setupProjectHook(t, root, "SessionStart", "25-companion.sh", "#!/bin/sh\necho hi\n")

	// Something else already owns this exact name: a real file, not one of
	// ours and not a link into root's hooks directory.
	eventPath := filepath.Join(dir, "SessionStart.d")
	if err := os.MkdirAll(eventPath, 0o755); err != nil {
		t.Fatal(err)
	}
	foreignPath := filepath.Join(eventPath, "25-companion.sh")
	foreign := []byte("#!/bin/sh\necho someone else's\n")
	if err := os.WriteFile(foreignPath, foreign, 0o755); err != nil {
		t.Fatal(err)
	}

	states, err := InstallHooks(h, dir, root)
	if err != nil {
		t.Fatal(err)
	}
	link := linkStateOf(stateOf(states, "SessionStart").Links, "25-companion.sh")
	if link.State != HookForeign {
		t.Errorf("link state = %q, want foreign", link.State)
	}
	got, err := os.ReadFile(foreignPath)
	if err != nil || string(got) != string(foreign) {
		t.Errorf("the foreign link path was touched: %q", got)
	}
}

func TestStatusReportsInstalledScriptsAndLinks(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir, root := t.TempDir(), t.TempDir()
	setupProjectHook(t, root, "SessionStart", "25-companion.sh", "#!/bin/sh\n")

	if _, err := InstallHooks(h, dir, root); err != nil {
		t.Fatal(err)
	}
	states, err := ScanHooks(h, dir, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, dirName := range []string{"SessionStart", "Stop", "SessionEnd", "Notification", "PostToolUse"} {
		if s := stateOf(states, dirName); s.State != HookInstalled {
			t.Errorf("%s: state = %q, want installed", dirName, s.State)
		}
	}
	if l := linkStateOf(stateOf(states, "SessionStart").Links, "25-companion.sh"); l.State != HookInstalled {
		t.Errorf("link state = %q, want installed", l.State)
	}
}

func TestUninstallRemovesOursAndLeavesForeign(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir, root := t.TempDir(), t.TempDir()
	setupProjectHook(t, root, "Stop", "25-companion.sh", "#!/bin/sh\n")

	if _, err := InstallHooks(h, dir, root); err != nil {
		t.Fatal(err)
	}

	// A foreign script and a foreign link share the install directory.
	foreignScript := filepath.Join(dir, "SessionEnd.d", "99-other.sh")
	if err := os.WriteFile(foreignScript, []byte("#!/bin/sh\necho mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.sh")
	if err := os.WriteFile(elsewhere, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	foreignLink := filepath.Join(dir, "SessionStart.d", "30-elsewhere.sh")
	if err := os.Symlink(elsewhere, foreignLink); err != nil {
		t.Fatal(err)
	}

	states, err := UninstallHooks(h, dir, root)
	if err != nil {
		t.Fatal(err)
	}
	for _, dirName := range []string{"SessionStart", "Stop", "SessionEnd", "Notification", "PostToolUse"} {
		if s := stateOf(states, dirName); s.State != HookMissing {
			t.Errorf("%s: state = %q, want missing after uninstall", dirName, s.State)
		}
	}
	if l := linkStateOf(stateOf(states, "Stop").Links, "25-companion.sh"); l.State != HookMissing {
		t.Errorf("project link state = %q, want missing after uninstall", l.State)
	}
	if _, err := os.Stat(foreignScript); err != nil {
		t.Errorf("uninstall removed a foreign script: %v", err)
	}
	if _, err := os.Lstat(foreignLink); err != nil {
		t.Errorf("uninstall removed a foreign link: %v", err)
	}

	// A second uninstall, with nothing left of ours, must not error.
	if _, err := UninstallHooks(h, dir, root); err != nil {
		t.Errorf("a second uninstall must be a no-op, not an error: %v", err)
	}
}

func TestStatusNamesTheMissingPermissionRequestScriptOfAnOlderInstall(t *testing.T) {
	t.Parallel()
	h := claudecode.New()
	dir := t.TempDir()
	states, err := InstallHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(stateOf(states, "PermissionRequest").Path); err != nil {
		t.Fatal(err)
	}

	states, err = ScanHooks(h, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range states {
		want := HookInstalled
		if s.EventDir == "PermissionRequest" {
			want = HookMissing
		}
		if s.State != want {
			t.Errorf("%s: state = %q, want %q", s.EventDir, s.State, want)
		}
	}
}
