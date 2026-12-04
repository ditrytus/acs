package profile

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/ditrytus/acs/internal/shellcommand"
)

// A ForbiddenCommand is one entry of forbidden_commands: Pattern is a regular
// expression that matches one command as [shellcommand.Commands] writes it,
// and Message tells the agent why the command is refused and what to do.
type ForbiddenCommand struct {
	Pattern string `yaml:"pattern"`
	Message string `yaml:"message"`
}

// Forbidding returns the first entry, in name order, whose pattern matches a
// command of the shell text, with its name. ok is false when no entry does.
func (p *Profile) Forbidding(text string) (name string, entry ForbiddenCommand, ok bool) {
	if len(p.ForbiddenCommands) == 0 {
		return "", ForbiddenCommand{}, false
	}
	lines := shellcommand.Commands(text)
	for _, name := range slices.Sorted(maps.Keys(p.ForbiddenCommands)) {
		entry := p.ForbiddenCommands[name]
		re, err := regexp.Compile(entry.Pattern)
		if err == nil && slices.ContainsFunc(lines, re.MatchString) {
			return name, entry, true
		}
	}
	return "", ForbiddenCommand{}, false
}

func (p *Profile) validateForbiddenCommands() []error {
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(p.ForbiddenCommands)) {
		entry := p.ForbiddenCommands[name]
		fail := func(format string, args ...any) {
			errs = append(errs, fmt.Errorf("forbidden command %s: "+format, append([]any{name}, args...)...))
		}
		if entry.Pattern == "" {
			fail("pattern is empty")
		} else if _, err := regexp.Compile(entry.Pattern); err != nil {
			fail("pattern %q does not compile: %w", entry.Pattern, err)
		}
		if entry.Message == "" {
			fail("message is empty")
		}
	}
	return errs
}
