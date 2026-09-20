package profile

import (
	"fmt"
	"regexp"
)

// PlaceholderPattern matches a "<<FILL: ...>>" marker: the form acs init
// leaves in a project's own prose for a blank it could not fill from a
// flag, and a human can leave the same way as a plain TODO. acs check
// reports every one it finds under a project root; a composed prompt
// refuses instead, for the one file it actually needs.
var PlaceholderPattern = regexp.MustCompile(`<<FILL:[^<>]*>>`)

// checkFilled returns an error naming path if text still carries a
// [PlaceholderPattern] marker: [Profile.AgentProse] and [Profile.Note] call
// it on every file they read, so that a composed prompt refuses rather than
// hand a session prose that still says what to fill in instead of the fact
// itself.
func checkFilled(path, text string) error {
	if m := PlaceholderPattern.FindString(text); m != "" {
		return fmt.Errorf("%s still has a placeholder left: %s (fill it in, or see what acs check reports)", path, m)
	}
	return nil
}
