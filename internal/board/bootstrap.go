package board

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/ditrytus/acs/internal/profile"
)

// projectProfileHeader explains, in root/profile.yaml, what belongs in a
// project's own profile: [Bootstrap]'s comment block above its one
// extends: line.
const projectProfileHeader = `# This project's own profile.
#
# It extends a shared profile, named below, and adds only what this
# project itself needs:
#   - the project's own facts, such as where its code and its knowledge
#     base live (see agents/coordinator.md);
#   - the project's own rules, as plain text, anywhere in this file or
#     in a prose file it names;
#   - a change to the shared profile's own workflow: add, replace or
#     remove an agent type, a status or a transition.
#
# Run ` + "`acs check`" + ` to find a placeholder that is still left to fill in.

`

// placeholder returns label as a [profile.PlaceholderPattern] marker: the
// exact text [Bootstrap] leaves in a project's own prose for a fact it got
// no flag value for.
func placeholder(label string) string {
	return "<<FILL: " + label + ">>"
}

// projectFactsProse returns the content of a fresh root/agents/coordinator.md:
// the project's own facts, filled in from workdir and knowledge, or left as
// a [placeholder] for a human to fill in later.
func projectFactsProse(workdir, knowledge string) string {
	code := workdir
	if code == "" {
		code = placeholder("where the code is")
	}
	notes := knowledge
	if notes == "" {
		notes = placeholder("where the knowledge (design notes, decisions) lives")
	}
	return fmt.Sprintf("## Project facts\n\nThe code is in %s.\n\nDesign notes and decisions are in %s.\n", code, notes)
}

// bootstrapProfile returns the content of a fresh profile.yaml at path that
// extends ref, after it validates the profile that the content makes. It
// writes nothing.
func bootstrapProfile(path, ref string) ([]byte, error) {
	// agents.coordinator: {} declares the coordinator at this level with no
	// field of its own, so that [profile.Profile.AgentProse] treats this
	// file as one of the chain's own levels for it, and resolves
	// agents/coordinator.md against the project root, not only against
	// root and ref. Every other field it needs — scope, model, a limit —
	// still comes from ref through the one merge rule; this entry adds
	// nothing but the level's own presence.
	doc := struct {
		Extends string                       `yaml:"extends"`
		Agents  map[string]map[string]string `yaml:"agents"`
	}{Extends: ref, Agents: map[string]map[string]string{"coordinator": {}}}
	body, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	data := append([]byte(projectProfileHeader), body...)
	if _, err := profile.LoadWith(path, profile.Unwritten{Path: path, Data: data}); err != nil {
		return nil, fmt.Errorf("extends %q does not resolve: %w", ref, err)
	}
	return data, nil
}

// initProfile returns the profile at path as it is after [Bootstrap] with ref,
// also when path reaches the profile.yaml that [Bootstrap] is to write.
func initProfile(root, path, ref string) (*profile.Profile, error) {
	if ref == "" {
		return profile.Load(path)
	}
	own := filepath.Join(root, "profile.yaml")
	if _, err := os.Stat(own); !errors.Is(err, os.ErrNotExist) {
		return profile.Load(path)
	}
	data, err := bootstrapProfile(own, ref)
	if err != nil {
		return nil, err
	}
	return profile.LoadWith(path, profile.Unwritten{Path: own, Data: data})
}

// Bootstrap writes root's own profile.yaml, which extends ref, and
// agents/coordinator.md, with the project's facts filled in from workdir
// and knowledge, or left as a [placeholder] that [ScanPlaceholders] later
// reports. It is `acs init`'s own step from a bare directory to a project
// that a coordinator can start from.
//
// Bootstrap writes nothing, and reports wrote false, if root/profile.yaml
// already exists: a project with a profile file of its own, which acs init
// must never overwrite. It writes agents/coordinator.md only if that file,
// too, does not exist yet, for the same reason.
//
// If ref does not resolve, or the profile it names does not validate,
// Bootstrap writes nothing and returns the error: a human fixing a typo in
// --profile can simply run acs init again.
func Bootstrap(root, ref, workdir, knowledge string) (wrote bool, err error) {
	profilePath := filepath.Join(root, "profile.yaml")
	if _, err := os.Stat(profilePath); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	data, err := bootstrapProfile(profilePath, ref)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(profilePath, data, 0o644); err != nil {
		return false, err
	}

	agentsDir := filepath.Join(root, "agents")
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		return false, err
	}
	coordPath := filepath.Join(agentsDir, "coordinator.md")
	if _, err := os.Stat(coordPath); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(coordPath, []byte(projectFactsProse(workdir, knowledge)), 0o644); err != nil {
			return false, err
		}
	} else if err != nil {
		return false, err
	}
	return true, nil
}

// A PlaceholderRef names one [profile.PlaceholderPattern] marker left in a
// project's own prose: the file it is in, relative to the project root,
// the line, and the marker's own text. [ScanPlaceholders] finds them; `acs
// check` reports each one as a warning.
type PlaceholderRef struct {
	Path string
	Line int
	Text string
}

// ScanPlaceholders walks root for a [profile.PlaceholderPattern] marker
// that [Bootstrap] left, or a human added the same way as a plain TODO, in
// every regular file except the log, the board, [PromptDir] and version
// control's own directory. A file that is not valid UTF-8 is skipped: it is
// not prose.
func ScanPlaceholders(root string) ([]PlaceholderRef, error) {
	var refs []PlaceholderRef
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, rerr := filepath.Rel(root, path)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if rel == ".git" || rel == PromptDir {
				return fs.SkipDir
			}
			return nil
		}
		if rel == LogFile || rel == BoardFile {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !utf8.Valid(data) {
			return nil
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, m := range profile.PlaceholderPattern.FindAllString(line, -1) {
				refs = append(refs, PlaceholderRef{Path: filepath.ToSlash(rel), Line: i + 1, Text: m})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return refs, nil
}
