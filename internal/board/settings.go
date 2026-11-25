package board

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ditrytus/acs/internal/profile"
)

const acsSettingPrefix = "ACS_SETTING_"

// Settings is the `settings` key of acs.yaml: the values that the profile
// chain declares under its own `settings` key. A value is a scalar; the
// text of the value is what a script and a prompt receive. A string value
// that starts with `~/` is expanded to the home directory when the file is
// read, as [expandHome] does for `workdir`.
type Settings map[string]string

// UnmarshalYAML accepts a map of [profile.SettingNamePattern] names to
// scalar values.
func (s *Settings) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: settings must be a map of names to values", n.Line)
	}
	out := Settings{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !profile.SettingNamePattern.MatchString(k.Value) {
			return fmt.Errorf("line %d: settings.%s: the name must match %s", k.Line, k.Value, profile.SettingNamePattern)
		}
		if v.Kind != yaml.ScalarNode || v.ShortTag() == "!!null" {
			return fmt.Errorf("line %d: settings.%s: the value must be a string, a number or a boolean", v.Line, k.Value)
		}
		val := v.Value
		if v.ShortTag() == "!!str" && strings.HasPrefix(val, "~/") {
			var err error
			if val, err = expandHome(val); err != nil {
				return fmt.Errorf("line %d: settings.%s: %w", v.Line, k.Value, err)
			}
		}
		out[k.Value] = val
	}
	*s = out
	return nil
}

// settingEnv returns ACS_SETTING_<NAME>=value for each supplied setting,
// sorted by name.
func (p *Project) settingEnv() []string {
	names := make([]string, 0, len(p.Config.Settings))
	for n := range p.Config.Settings {
		names = append(names, n)
	}
	sort.Strings(names)
	env := make([]string, 0, len(names))
	for _, n := range names {
		env = append(env, acsSettingPrefix+strings.ToUpper(n)+"="+p.Config.Settings[n])
	}
	return env
}

// SettingProblems compares the settings that the profile declares with the
// values that acs.yaml supplies. missing has one line for each declared
// setting without a value; undeclared has one line for each value without a
// declaration.
func (p *Project) SettingProblems() (missing, undeclared []string) {
	cfg := filepath.Join(p.Root, ConfigFile)
	for _, d := range p.Profile.SettingDeclarations() {
		if _, ok := p.Config.Settings[d.Name]; !ok {
			missing = append(missing, fmt.Sprintf("setting %q (%s) is declared in %s, and %s supplies no value for it", d.Name, d.Description, d.File, cfg))
		}
	}
	names := make([]string, 0, len(p.Config.Settings))
	for n := range p.Config.Settings {
		if _, ok := p.Profile.Settings[n]; !ok {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		undeclared = append(undeclared, fmt.Sprintf("%s: setting %q has no declaration in any profile of the chain", cfg, n))
	}
	return missing, undeclared
}
