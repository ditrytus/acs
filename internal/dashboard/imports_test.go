package dashboard

import (
	"go/build"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// TestPackageDoesNotImportEventlog checks that this package never reaches
// past the engine's own exported functions into the log or the fold: it
// must not import internal/eventlog directly. Reading an already-folded
// [board.State] or [board.Task] needs no such import (see [eventViews] and
// [openQuestion]); only a write path bypassing [board.Project]'s methods
// would need one, and that must never happen here.
func TestPackageDoesNotImportEventlog(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not find this test file's own path")
	}
	dir := filepath.Dir(thisFile)

	pkg, err := build.ImportDir(dir, 0)
	if err != nil {
		t.Fatalf("build.ImportDir(%q): %v", dir, err)
	}
	const forbidden = "github.com/ditrytus/acs/internal/eventlog"
	if slices.Contains(pkg.Imports, forbidden) {
		t.Errorf("internal/dashboard imports %s directly; it must read only through internal/board's exported functions", forbidden)
	}
}
