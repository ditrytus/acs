package board

import (
	"maps"
	"slices"

	"github.com/ditrytus/acs/internal/profile"
)

// MissingScripts returns each script that the profile of p or its acs.yaml
// names and that is not a file that acs can read.
func (p *Project) MissingScripts() []profile.MissingScript {
	names := slices.Sorted(maps.Keys(p.Config.Repos))
	workdirs := []string{p.workdirOrRoot()}
	for _, name := range names {
		workdirs = append(workdirs, p.Config.Repos[name].workdirResolved(p.Root))
	}
	missing := p.Profile.MissingScripts(workdirs)
	add := func(namedBy string, command CheckCommand, workdir string) {
		if s, ok := profile.MissingCheckScript(namedBy, p.Root, string(command), []string{workdir}); ok {
			missing = append(missing, s)
		}
	}
	add("check of "+ConfigFile, p.Config.Check, p.workdirOrRoot())
	for _, name := range names {
		repo := p.Config.Repos[name]
		add("repository "+name+" of "+ConfigFile, repo.Check, repo.workdirResolved(p.Root))
	}
	return missing
}
