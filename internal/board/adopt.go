package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/version"
)

// AdoptedVersion returns the version this project last adopted: the most
// recent project.adopted event's own Version, or, with none, the
// project.created event's own Version — the version of the binary that
// ran [Init], which counts as adopted until a later [Project.Adopt]
// replaces it. It is "" for a project that predates both fields: nothing
// to compare against, which [Project.CheckVersion] and `acs check` both
// read as nothing to warn about.
func (s *State) AdoptedVersion() string {
	adopted := ""
	for _, e := range s.Events {
		switch e.ShortType() {
		case TypeProjectCreated:
			var d ProjectCreated
			if err := e.DecodeData(&d); err == nil {
				adopted = d.Version
			}
		case TypeProjectAdopted:
			var d ProjectAdopted
			if err := e.DecodeData(&d); err == nil {
				adopted = d.Version
			}
		}
	}
	return adopted
}

// Adopt records that this project now adopts ver as a project.adopted
// event with no task subject, a as its actor, and returns ver. With ver
// empty, it adopts the running binary's own [version.Version]. Anyone may
// run it.
func (p *Project) Adopt(a Actor, ver string) (string, error) {
	if ver == "" {
		ver = version.Version
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeProjectAdopted, "", ProjectAdopted{Version: ver})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return "", p.explain(err)
	}
	return ver, nil
}

// A VersionNotice is what [Project.CheckVersion] found for the calling
// session. Stale is true when the running binary's own version differs
// from the version this project last adopted. Message is set only the
// first time a given session's own CheckVersion finds Stale true — never
// again for that same session, once [versionNoticeMarkerPath] records it.
type VersionNotice struct {
	Stale   bool
	Message string
}

// versionNoticeMessage is [VersionNotice.Message]'s own text, running the
// binary's own version and adopted the project's own [State.AdoptedVersion].
func versionNoticeMessage(running, adopted string) string {
	return fmt.Sprintf("acs is %s; this project adopted %s. Read docs/CHANGELOG.md from %s, then acs adopt.", running, adopted, adopted)
}

// versionNoticeMarkerPath returns the marker file [Project.CheckVersion]
// writes once it has shown its notice for the session whose own prompt
// reference lives at promptFile: promptFile with its extension replaced,
// right beside it under [PromptDir], the same convention [promptRefPath]
// uses for the stale-prompt notice.
func versionNoticeMarkerPath(promptFile string) string {
	return strings.TrimSuffix(promptFile, filepath.Ext(promptFile)) + ".version-notice-shown"
}

// versionNoticeShown reports whether path already exists: [Project.CheckVersion]
// already showed its notice once this session.
func versionNoticeShown(path string) (bool, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}

// recordVersionNoticeShown creates the empty marker at path: its mere
// existence is the record that [Project.CheckVersion] needs.
func recordVersionNoticeShown(path string) error {
	return os.WriteFile(path, nil, 0o644)
}

// CheckVersion reports whether the running binary's own [version.Version]
// differs from the version this project last adopted
// ([State.AdoptedVersion]), and gives the stderr notice that `acs`'s own
// runCommand prints for the first command of an agent's session, never
// again for that same session.
//
// getenv's own ACS_AGENT names the session; a human's own shell, which
// sets none, gets no notice this way — `acs check` warns a human every
// time instead. ACS_PROMPT_FILE, the same variable [promptSessionEnv]
// reads, names the session's own prompt reference, whose
// [versionNoticeMarkerPath] records that this session has already been
// told; a session with no ACS_PROMPT_FILE (started by hand, with no
// prompt reference to keep a marker beside) gets Stale with no Message,
// since there is nowhere to remember "told once" for it.
//
// It never returns an error a caller must act on: any problem reading the
// project's state or the marker file means CheckVersion gives up quietly
// and reports nothing stale, the restraint [Project.CheckStalePrompt]
// already keeps. A project with no adopted version recorded at all — one
// from before this feature, that has also never run `acs adopt` — gets an
// empty result too: nothing to compare against.
func (p *Project) CheckVersion(getenv func(string) string) VersionNotice {
	if getenv("ACS_AGENT") == "" {
		return VersionNotice{}
	}
	s, err := p.State()
	if err != nil {
		return VersionNotice{}
	}
	adopted := s.AdoptedVersion()
	if adopted == "" || adopted == version.Version {
		return VersionNotice{}
	}

	promptFile := getenv("ACS_PROMPT_FILE")
	if promptFile == "" {
		return VersionNotice{Stale: true}
	}
	marker := versionNoticeMarkerPath(promptFile)
	shown, err := versionNoticeShown(marker)
	if err != nil || shown {
		return VersionNotice{Stale: true}
	}
	if err := recordVersionNoticeShown(marker); err != nil {
		return VersionNotice{Stale: true}
	}
	return VersionNotice{Stale: true, Message: versionNoticeMessage(version.Version, adopted)}
}
