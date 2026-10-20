package board

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
)

// The states that [HookScriptState] and [HookLink] report.
const (
	HookMissing   = "missing"   // nothing is there
	HookInstalled = "installed" // an acs-managed script, or a link to root's own hook, is there
	HookOutdated  = "outdated"  // an acs-managed script is there, but not the one HookScript writes today
	HookForeign   = "foreign"   // something else is there; acs leaves it alone
)

// A HookScriptState is what `acs hooks status` finds for one hook kind's
// drop-in script, and what install or uninstall leaves behind.
type HookScriptState struct {
	Kind     harness.HookKind
	EventDir string // the harness's own event name, for example "SessionStart"
	Path     string
	State    string // one of [HookMissing], [HookInstalled], [HookOutdated], [HookForeign]
	Links    []HookLink
}

// A HookLink is one project hook drop-in, under one hook kind's directory:
// a link that `acs hooks install` makes, or that status or uninstall finds.
type HookLink struct {
	Name   string
	Target string // the project's own script that the link should point to
	State  string // one of [HookMissing], [HookInstalled], [HookForeign]
}

// ScanHooks reports the current state of the harness's drop-ins under dir,
// the hook dispatcher's install directory. If root is not empty, it also
// reports the project's own hook links under dir, from root's own hooks
// directory; root is empty when no project root is available.
func ScanHooks(h harness.Harness, dir, root string) ([]HookScriptState, error) {
	var states []HookScriptState
	for _, kind := range harness.HookKinds() {
		eventDir, err := h.HookDir(kind)
		if err != nil {
			return nil, err
		}
		scriptPath := filepath.Join(dir, eventDir+".d", h.HookScriptName())
		scriptState, err := scanScript(h, kind, scriptPath)
		if err != nil {
			return nil, err
		}
		state := HookScriptState{Kind: kind, EventDir: eventDir, Path: scriptPath, State: scriptState}
		if root != "" {
			links, err := scanLinks(dir, root, eventDir)
			if err != nil {
				return nil, err
			}
			state.Links = links
		}
		states = append(states, state)
	}
	return states, nil
}

// InstallHooks writes the harness's own drop-in script into dir's event
// directories, and links each executable under root's own hooks directory
// next to them, when root is not empty. It rewrites a script that is
// missing or [HookOutdated] — an earlier version of acs installed it — the
// same as one already current, so a project's drop-ins always end up on
// today's shape; it never touches a file or link that is neither an
// acs-managed script nor a link into root's hooks directory. It refuses if
// dir does not exist: dir belongs to the existing hook dispatcher, and
// install does not create it.
func InstallHooks(h harness.Harness, dir, root string) ([]HookScriptState, error) {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("the hook directory %s does not exist; it belongs to the hook dispatcher, so create it there first", dir)
	}
	for _, kind := range harness.HookKinds() {
		eventDir, err := h.HookDir(kind)
		if err != nil {
			return nil, err
		}
		eventPath := filepath.Join(dir, eventDir+".d")
		if err := os.MkdirAll(eventPath, 0o755); err != nil {
			return nil, err
		}
		scriptPath := filepath.Join(eventPath, h.HookScriptName())
		scriptState, err := scanScript(h, kind, scriptPath)
		if err != nil {
			return nil, err
		}
		if scriptState != HookForeign {
			content, err := h.HookScript(kind)
			if err != nil {
				return nil, err
			}
			if err := os.WriteFile(scriptPath, content, 0o755); err != nil {
				return nil, err
			}
		}
		if root == "" {
			continue
		}
		links, err := scanLinks(dir, root, eventDir)
		if err != nil {
			return nil, err
		}
		for _, link := range links {
			if link.State == HookInstalled || link.State == HookForeign {
				continue
			}
			linkPath := filepath.Join(eventPath, link.Name)
			_ = os.Remove(linkPath) // clears a stale link into root's hooks; a no-op if there is none
			if err := os.Symlink(link.Target, linkPath); err != nil {
				return nil, err
			}
		}
	}
	return ScanHooks(h, dir, root)
}

// UninstallHooks removes the harness's own drop-in script from dir's event
// directories — [HookInstalled] or [HookOutdated] alike — and the project
// hook links next to them when root is not empty. Like [InstallHooks], it
// never touches a foreign file or link.
func UninstallHooks(h harness.Harness, dir, root string) ([]HookScriptState, error) {
	for _, kind := range harness.HookKinds() {
		eventDir, err := h.HookDir(kind)
		if err != nil {
			return nil, err
		}
		eventPath := filepath.Join(dir, eventDir+".d")
		scriptPath := filepath.Join(eventPath, h.HookScriptName())
		scriptState, err := scanScript(h, kind, scriptPath)
		if err != nil {
			return nil, err
		}
		if scriptState == HookInstalled || scriptState == HookOutdated {
			if err := os.Remove(scriptPath); err != nil {
				return nil, err
			}
		}
		if root == "" {
			continue
		}
		links, err := scanLinks(dir, root, eventDir)
		if err != nil {
			return nil, err
		}
		for _, link := range links {
			if link.State != HookInstalled {
				continue
			}
			_ = os.Remove(filepath.Join(eventPath, link.Name))
		}
	}
	return ScanHooks(h, dir, root)
}

// scanScript reports the state of the drop-in script at path, for kind:
// [HookMissing] if nothing is there, [HookForeign] if it is a symlink or
// content that [harness.Harness.IsHookScript] does not recognize as this
// harness's own, [HookOutdated] if it does recognize it but its exact bytes
// are not what [harness.Harness.HookScript] writes for kind today (an
// earlier version of acs installed it), and [HookInstalled] otherwise.
func scanScript(h harness.Harness, kind harness.HookKind, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return HookMissing, nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return HookForeign, nil
	}
	data, err := os.ReadFile(path)
	if err != nil || !h.IsHookScript(data) {
		return HookForeign, nil
	}
	want, err := h.HookScript(kind)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(data, want) {
		return HookOutdated, nil
	}
	return HookInstalled, nil
}

// scanLinks reports, for each executable file in root's own hooks directory
// for eventDir, whether dir's own event directory already links to it.
func scanLinks(dir, root, eventDir string) ([]HookLink, error) {
	projectDir := filepath.Join(root, "hooks", eventDir+".d")
	names, err := executableNames(projectDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	linkDir := filepath.Join(dir, eventDir+".d")
	hooksRoot := filepath.Join(root, "hooks")
	links := make([]HookLink, 0, len(names))
	for _, name := range names {
		target := filepath.Join(projectDir, name)
		link := HookLink{Name: name, Target: target, State: HookMissing}
		linkPath := filepath.Join(linkDir, name)
		if info, err := os.Lstat(linkPath); err == nil {
			switch {
			case info.Mode()&os.ModeSymlink == 0:
				link.State = HookForeign
			case pointsInto(linkPath, hooksRoot):
				link.State = HookInstalled
			default:
				link.State = HookForeign
			}
		}
		links = append(links, link)
	}
	return links, nil
}

// pointsInto reports whether the symlink at linkPath resolves to a path
// under base.
func pointsInto(linkPath, base string) bool {
	target, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		return false
	}
	base, err = filepath.EvalSymlinks(base)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// executableNames returns the names of the executable regular files in dir,
// sorted, the drop-ins that a project's own hooks directory holds.
func executableNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Mode()&0o111 == 0 {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	return names, nil
}
