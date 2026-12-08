package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/version"
)

// The tests that call withPartLines change a variable of the whole process, so
// they do not call t.Parallel.

func withPartLines(t *testing.T, n int) {
	t.Helper()
	was := partLines
	partLines = n
	t.Cleanup(func() { partLines = was })
}

// treeEntries returns the names and the object ids of the tree of a commit.
func treeEntries(t *testing.T, p *Project, commit string) map[string]string {
	t.Helper()
	entries := map[string]string{}
	for _, line := range strings.Split(git(t, p.Root, "ls-tree", "--full-tree", commit), "\n") {
		header, name, _ := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		entries[name] = fields[2]
	}
	return entries
}

func readLog(t *testing.T, p *Project) string {
	t.Helper()
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// legacyCheckpoint makes the checkpoint that an earlier version made: the
// whole log as one blob named BOARD.log, with the message of that version.
func legacyCheckpoint(t *testing.T, p *Project, message string) string {
	t.Helper()
	ctx := context.Background()
	blob := git(t, p.Root, "hash-object", "-w", p.Log.Path())
	tree, err := p.git(ctx, []byte("100644 blob "+blob+"\t"+LogFile+"\n"), "mktree")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"commit-tree", "--no-gpg-sign", tree, "-m", message}
	if old, _ := p.git(ctx, nil, "rev-parse", "-q", "--verify", p.CheckpointRef()); old != "" {
		args = append(args, "-p", old)
	}
	commit := git(t, p.Root, args...)
	git(t, p.Root, "update-ref", p.CheckpointRef(), commit)
	return commit
}

func restoredClone(t *testing.T, remote string) *Project {
	t.Helper()
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, filepath.Dir(clone), "clone", "-q", remote, clone)
	q, err := Load(filepath.Join(clone, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestCheckpointStoresPartsAndRestoreGivesTheLogBack(t *testing.T) {
	withPartLines(t, 3)
	p, remote := gitProject(t)
	for i := 0; i < 4; i++ {
		mustCreate(t, p, fmt.Sprintf("task %d", i))
	}
	ctx := context.Background()
	res, err := p.Checkpoint(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	log := readLog(t, p)
	lines := len(logLines([]byte(log)))
	wantParts := (lines + 2) / 3
	entries := treeEntries(t, p, res.Commit)
	if len(entries) != wantParts || wantParts < 2 {
		t.Fatalf("tree has %d entries for %d lines, want %d parts, at least two: %v", len(entries), lines, wantParts, entries)
	}
	var joined strings.Builder
	for i := 0; i < wantParts; i++ {
		part := git(t, p.Root, "cat-file", "blob", res.Commit+":"+partName(i))
		joined.WriteString(part + "\n")
	}
	if joined.String() != log {
		t.Errorf("the parts joined are not the log")
	}

	q := restoredClone(t, remote)
	if _, err := q.Restore(ctx); err != nil {
		t.Fatal(err)
	}
	if got := readLog(t, q); got != log {
		t.Errorf("the restored log differs from the log:\n%q\n%q", got, log)
	}
}

func TestCheckpointWritesOnlyTheParts(t *testing.T) {
	withPartLines(t, 4)
	for _, objectFormat := range []string{"sha1", "sha256"} {
		t.Run(objectFormat, func(t *testing.T) { checkpointWritesOnlyTheParts(t, objectFormat) })
	}
}

func checkpointWritesOnlyTheParts(t *testing.T, objectFormat string) {
	p, _ := gitProjectIn(t, objectFormat)
	ctx := context.Background()
	mustCreate(t, p, "first")
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	crossed := false
	for step := 1; step <= 12; step++ {
		before := len(logLines([]byte(readLog(t, p))))
		for i := 0; i < step%4+1; i++ {
			mustCreate(t, p, fmt.Sprintf("task %d.%d", step, i))
		}
		after := len(logLines([]byte(readLog(t, p))))
		res, err := p.Checkpoint(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		want := (after+3)/4 - before/4
		if res.PartsWritten != want {
			t.Fatalf("step %d, lines %d to %d: PartsWritten = %d, want %d", step, before, after, res.PartsWritten, want)
		}
		if res.PartsWritten == 2 {
			crossed = true
		}
		// Only a SHA-1 repository trusts the covered part.
		if objectFormat == "sha1" && res.Validated != after-before {
			t.Errorf("Validated = %d, want %d", res.Validated, after-before)
		}
	}
	if !crossed {
		t.Error("no step passed a multiple of the part size")
	}
}

func TestCheckpointAfterAnEarlierVersionKeepsTheHistory(t *testing.T) {
	withPartLines(t, 3)
	for _, message := range []string{
		"checkpoint: 5 events",
		"checkpoint: 5 events\n\n" + versionTrailer + "other",
		"checkpoint: 5 events\n\n" + versionTrailer + "SAME",
	} {
		t.Run(strings.ReplaceAll(message, "\n", " "), func(t *testing.T) {
			message := strings.ReplaceAll(message, "SAME", version.Version)
			p, remote := gitProject(t)
			for i := 0; i < 3; i++ {
				mustCreate(t, p, fmt.Sprintf("task %d", i))
			}
			ctx := context.Background()
			earlier := legacyCheckpoint(t, p, message)

			// A log that no event has changed still moves to the new form.
			res, err := p.Checkpoint(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			if res.Unchanged || res.Commit == earlier {
				t.Fatalf("checkpoint = %+v, want a commit of parts on top of %s", res, earlier)
			}
			if _, ok := treeEntries(t, p, res.Commit)[LogFile]; ok {
				t.Errorf("the tree still holds %s", LogFile)
			}
			if parent := git(t, p.Root, "rev-parse", res.Commit+"^"); parent != earlier {
				t.Errorf("parent = %s, want %s", parent, earlier)
			}
			wantParts := (len(logLines([]byte(readLog(t, p)))) + 2) / 3
			if res.PartsWritten != wantParts {
				t.Errorf("PartsWritten = %d, want all %d parts", res.PartsWritten, wantParts)
			}

			mustCreate(t, p, "after")
			if _, err := p.Checkpoint(ctx, true); err != nil {
				t.Fatal(err)
			}
			q := restoredClone(t, remote)
			if _, err := q.Restore(ctx); err != nil {
				t.Fatal(err)
			}
			if readLog(t, q) != readLog(t, p) {
				t.Error("the restored log differs from the log")
			}
		})
	}
}

func TestRestoreReadsACheckpointOfOneBlob(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	for i := 0; i < 3; i++ {
		mustCreate(t, p, fmt.Sprintf("task %d", i))
	}
	legacyCheckpoint(t, p, "checkpoint: 4 events")
	git(t, p.Root, "push", "-q", "origin", p.CheckpointRef())
	q := restoredClone(t, remote)
	if _, err := q.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if readLog(t, q) != readLog(t, p) {
		t.Error("the restored log differs from the log")
	}
}

func TestCheckpointOfPartsRefusesWhatItRefusedBefore(t *testing.T) {
	withPartLines(t, 3)
	tests := []struct {
		name   string
		mutate func(lines []string) string
	}{
		{"a hand edit inside a full part", func(l []string) string {
			l[1] = strings.Replace(l[1], "task", "TASK", 1)
			return strings.Join(l, "")
		}},
		{"a hand edit inside the last part", func(l []string) string {
			l[len(l)-1] = strings.Replace(l[len(l)-1], "task", "TASK", 1)
			return strings.Join(l, "")
		}},
		{"a shorter log", func(l []string) string { return strings.Join(l[:len(l)-1], "") }},
		{"a shorter log of whole parts", func(l []string) string { return strings.Join(l[:3], "") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, _ := gitProject(t)
			for i := 0; i < 4; i++ {
				mustCreate(t, p, fmt.Sprintf("task %d", i))
			}
			if _, err := p.Checkpoint(context.Background(), false); err != nil {
				t.Fatal(err)
			}
			old := git(t, p.Root, "rev-parse", p.CheckpointRef())
			writeLog(t, p, tc.mutate(readLogLines(t, p)))
			if _, err := p.Checkpoint(context.Background(), false); !errors.Is(err, ErrNotExtension) {
				t.Errorf("err = %v, want ErrNotExtension", err)
			}
			if got := git(t, p.Root, "rev-parse", p.CheckpointRef()); got != old {
				t.Errorf("the ref moved to %s", got)
			}
		})
	}

	for _, tail := range []string{`{"seq`, "not json\n"} {
		t.Run("a bad tail "+tail, func(t *testing.T) {
			p, _ := gitProject(t)
			for i := 0; i < 4; i++ {
				mustCreate(t, p, fmt.Sprintf("task %d", i))
			}
			if _, err := p.Checkpoint(context.Background(), false); err != nil {
				t.Fatal(err)
			}
			writeLog(t, p, readLog(t, p)+tail)
			if _, err := p.Checkpoint(context.Background(), false); err == nil || errors.Is(err, ErrNotExtension) {
				t.Errorf("err = %v, want a refusal of the tail", err)
			}
		})
	}
}
