package triggers

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReviewProbeReadsThePRWhenGHPrintsAHint(t *testing.T) {
	dir := t.TempDir()
	gh := `#!/bin/sh
echo "hint: a message for an agent" >&2
printf '%s' '{"state":"OPEN","url":"https://github.com/o/r/pull/7","reviews":[{"submittedAt":"2026-01-02T00:00:00Z"}],"comments":[]}'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "github-review-submitted.sh")
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"ACS_LINK_PR=https://github.com/o/r/pull/7", "ACS_STATUS_SINCE=2026-01-01T00:00:00Z")

	out, err := cmd.Output()

	if err != nil || string(out) != "https://github.com/o/r/pull/7\n" {
		t.Errorf("error %v, stdout %q; want no error and the PR's URL", err, out)
	}
}
