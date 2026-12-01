package triggers

import "testing"

func TestReviewProbeReadsThePRWhenGHPrintsAHint(t *testing.T) {
	gh := writeGH(t, `#!/bin/sh
echo "hint: a message for an agent" >&2
printf '%s' '{"state":"OPEN","url":"https://github.com/o/r/pull/7","reviews":[{"submittedAt":"2026-01-02T00:00:00Z"}],"comments":[]}'
`)

	code, out, errOut := runProbe(t, "github-review-submitted.sh", gh, "ACS_STATUS_SINCE=2026-01-01T00:00:00Z")

	if code != 0 || out != "https://github.com/o/r/pull/7\n" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and the PR's URL", code, out, errOut)
	}
}
