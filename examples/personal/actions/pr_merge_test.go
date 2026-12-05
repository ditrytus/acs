package actions

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMergeActions(t *testing.T) {
	t.Parallel()
	// go test caches a result by the files that the test itself reads, not by
	// those that a shell reads.
	for _, pattern := range []string{"*.sh", "../lib/*.sh", "../triggers/*.sh"} {
		scripts, err := filepath.Glob(pattern)
		if err != nil || len(scripts) == 0 {
			t.Fatalf("no scripts match %s: %v", pattern, err)
		}
		for _, script := range scripts {
			if _, err := os.ReadFile(script); err != nil {
				t.Fatal(err)
			}
		}
	}
	out, err := exec.Command("sh", "pr-merge.test.sh").CombinedOutput()
	if err != nil {
		t.Errorf("pr-merge.test.sh: %v\n%s", err, out)
	}
}
