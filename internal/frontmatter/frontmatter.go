// Package frontmatter strips the YAML frontmatter block that a prose file
// carries when it doubles as something else — a wiki page, or an Agent
// Skill's own SKILL.md — so that a composed prompt never carries it.
// [internal/profile] and each harness package call [Strip] wherever they
// read a prose file, so this package depends on neither of them.
package frontmatter

import (
	"fmt"
	"strings"
)

// fence is the line that opens and closes a frontmatter block.
const fence = "---"

// Strip removes text's own leading frontmatter block, if it has one. A
// first line that is exactly "---" opens the block; it runs through the
// next line that is exactly "---", plus any blank lines right after that
// closing line. Text whose first line is not "---" comes back unchanged.
// A "---" that is not the first line — a horizontal rule in the body — is
// never mistaken for the start of a block, since only the first line can
// open one.
//
// A block that opens but never closes is an error.
func Strip(text string) (string, error) {
	lines := strings.Split(text, "\n")
	if lines[0] != fence {
		return text, nil
	}

	end := -1
	for i := 1; i < len(lines); i++ {
		if lines[i] == fence {
			end = i
			break
		}
	}
	if end == -1 {
		return "", fmt.Errorf("frontmatter: the block opening on line 1 has no closing %q line", fence)
	}

	rest := lines[end+1:]
	i := 0
	for i < len(rest) && rest[i] == "" {
		i++
	}
	return strings.Join(rest[i:], "\n"), nil
}
