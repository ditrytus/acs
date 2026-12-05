package triggers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProbesErrorWhenTheirLibraryIsMissing(t *testing.T) {
	for _, name := range []string{"github-pr-merged.sh", "github-review-submitted.sh", "github-merge-behind.sh"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		script := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(script, data, 0o755); err != nil {
			t.Fatal(err)
		}

		code, out, errOut := runProbe(t, script, t.TempDir())

		if code != 2 || out != "" || !strings.Contains(errOut, "gh-out.sh") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 2 and the missing file", name, code, out, errOut)
		}
	}
}
