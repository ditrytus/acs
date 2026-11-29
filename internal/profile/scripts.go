package profile

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// shellSyntax holds the characters that make the first word of a check command
// shell syntax: the engine cannot tell which file the shell reads for it.
const shellSyntax = "$`'\"\\*?[](){};|&<>=~!#"

// A MissingScript is a script that a profile or acs.yaml names and that is not
// a file that acs can read.
type MissingScript struct {
	// NamedBy says what names the script, for example "trigger pr-merged".
	NamedBy string
	// Kind is the key that names the script: "check", "probe" or "script".
	Kind string
	// Script is the path as the file that names it spells it.
	Script string
	// Path is where the engine looks for the script.
	Path string

	exists bool
}

// String returns the line that acs check prints for s.
func (s MissingScript) String() string {
	problem := "not found"
	if s.exists {
		problem = "not a readable file"
	}
	return fmt.Sprintf("%s: %s %s %s at %s", s.NamedBy, s.Kind, s.Script, problem, s.Path)
}

// MissingScripts returns each script that p names and that is not a file that
// acs can read: the check validators of the transitions, the probes of the triggers and
// the scripts of the actions, whether or not a transition uses them.
// workdirs holds the directories that a check can run in, for
// [MissingCheckScript].
func (p *Profile) MissingScripts(workdirs []string) []MissingScript {
	var missing []MissingScript
	for _, wname := range slices.Sorted(maps.Keys(p.Workflows)) {
		for _, t := range p.Workflows[wname].AllTransitions() {
			for _, v := range t.Validate {
				namedBy := fmt.Sprintf("transition %s of workflow %s", t.Name, wname)
				if s, ok := MissingCheckScript(namedBy, t.dir, v.Check, workdirs); ok {
					missing = append(missing, s)
				}
			}
		}
	}
	for _, name := range p.TriggerNames() {
		tr := p.Triggers[name]
		if s, ok := missingFile("trigger "+name, "probe", tr.dir, tr.Probe); ok {
			missing = append(missing, s)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Actions)) {
		act := p.Actions[name]
		if s, ok := missingFile("action "+name, "script", act.dir, act.Run); ok {
			missing = append(missing, s)
		}
	}
	return missing
}

// MissingCheckScript reports whether the first word of command names a script
// that is not a file that acs can read.
// It looks for the script as the engine does when it runs the check.
// It looks first in dir, the directory of the file that names the command.
// If a stat of that path fails, it looks where the shell looks.
// For a relative path with a "/", that is workdirs, the directories that the
// check can run in. For a word with no "/", that is PATH.
// With no workdirs, it cannot judge a relative path with a "/", and does not
// report it.
// A command such as "make check" names no script.
// The Path of the result is always the path in dir.
func MissingCheckScript(namedBy, dir, command string, workdirs []string) (MissingScript, bool) {
	script, _ := cutFirstWord(command)
	if script == "" || strings.HasPrefix(script, "-") || strings.ContainsAny(script, shellSyntax) {
		return MissingScript{}, false
	}
	hasPath := strings.Contains(script, "/")
	if !hasPath && !strings.HasSuffix(script, ".sh") {
		return MissingScript{}, false
	}
	s, missing := missingFile(namedBy, "check", dir, script)
	if _, err := os.Stat(s.Path); !missing || err == nil {
		return s, missing
	}
	if !hasPath {
		_, err := exec.LookPath(script)
		return s, err != nil
	}
	if filepath.IsAbs(script) {
		return s, true
	}
	for _, workdir := range workdirs {
		if _, missing := missingFile(namedBy, "check", workdir, script); !missing {
			return MissingScript{}, false
		}
	}
	return s, len(workdirs) > 0
}

// missingFile reports whether ref, resolved against dir, is not a regular file
// that acs can read. An empty ref names no file.
func missingFile(namedBy, kind, dir, ref string) (MissingScript, bool) {
	if ref == "" {
		return MissingScript{}, false
	}
	s := MissingScript{NamedBy: namedBy, Kind: kind, Script: ref, Path: resolveInDir(dir, ref)}
	info, err := os.Stat(s.Path)
	if err != nil {
		s.exists = !errors.Is(err, fs.ErrNotExist)
		return s, true
	}
	s.exists = true
	if !info.Mode().IsRegular() {
		return s, true
	}
	f, err := os.Open(s.Path)
	if err != nil {
		return s, true
	}
	_ = f.Close()
	return MissingScript{}, false
}
