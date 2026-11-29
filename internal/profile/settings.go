package profile

import (
	"os"
	"regexp"
	"sort"
)

// SettingNamePattern is the shape of a setting name: lower-case letters,
// digits and underscores, starting with a letter. The same name is the
// prose token {{setting.NAME}} and, upper-cased, the environment variable
// ACS_SETTING_NAME.
var SettingNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// SettingDeclaration is one setting that a profile chain declares.
type SettingDeclaration struct {
	// Name is the setting name.
	Name string
	// Description is the one-line description of the setting.
	Description string
	// File is the profile file of the chain that last declared the setting.
	File string
}

// SettingDeclarations returns the settings of p, sorted by name.
func (p *Profile) SettingDeclarations() []SettingDeclaration {
	out := make([]SettingDeclaration, 0, len(p.Settings))
	for name, desc := range p.Settings {
		file := p.Path
		if o, ok := p.origin["settings."+name]; ok {
			file = o
		}
		out = append(out, SettingDeclaration{Name: name, Description: desc, File: file})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ProseFiles returns the prose files of the project and its libraries that
// a composed prompt includes, without a duplicate. The built-in prose is not
// among them.
func (p *Profile) ProseFiles() []string {
	var out []string
	for _, f := range p.proseFiles() {
		out = append(out, f.path)
	}
	return out
}

// ProseFilesNaming returns the prose files that a composed prompt includes
// and that hold a match of pattern whose first group is
// exactly key, in the order [Profile.CheckProseMoves] reads them.
func (p *Profile) ProseFilesNaming(pattern *regexp.Regexp, key string) []string {
	var out []string
	for _, f := range p.proseFiles() {
		data, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		for _, m := range pattern.FindAllStringSubmatch(string(data), -1) {
			if m[1] == key {
				out = append(out, f.path)
				break
			}
		}
	}
	return out
}
