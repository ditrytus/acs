package actions

import (
	"os/exec"
	"testing"
)

func TestMergeActions(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("sh", "pr-merge.test.sh").CombinedOutput()
	if err != nil {
		t.Errorf("pr-merge.test.sh: %v\n%s", err, out)
	}
}
