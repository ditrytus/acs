package board

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func readLogLines(t *testing.T, p *Project) []string {
	t.Helper()
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	return logLines(data)
}

func writeLog(t *testing.T, p *Project, content string) {
	t.Helper()
	if err := os.WriteFile(p.Log.Path(), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkpointedProject returns a project with a checkpoint of three tasks.
func checkpointedProject(t *testing.T) *Project {
	t.Helper()
	return checkpointedProjectIn(t, "sha1")
}

// checkpointedProjectIn is checkpointedProject in a repository with the object
// format. It skips the test if git cannot make such a repository.
func checkpointedProjectIn(t *testing.T, objectFormat string) *Project {
	t.Helper()
	p, _ := gitProjectIn(t, objectFormat)
	for _, title := range []string{"one", "two", "three"} {
		mustCreate(t, p, title)
	}
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCheckpointValidatesOnlyTheTail(t *testing.T) {
	t.Parallel()
	p := checkpointedProject(t)
	before := len(readLogLines(t, p))
	mustCreate(t, p, "four")
	// The previous checkpoint was made by this version, so only the new
	// events are validated.
	res, err := p.Checkpoint(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	total := len(readLogLines(t, p))
	if res.Events != total {
		t.Errorf("Events = %d, want %d", res.Events, total)
	}
	if want := total - before; res.Validated != want {
		t.Errorf("Validated = %d, want %d, the lines after the last checkpoint", res.Validated, want)
	}
}

func TestCheckpointOfAnotherVersionValidatesTheWholeLogOnce(t *testing.T) {
	t.Parallel()
	p := checkpointedProject(t)
	ctx := context.Background()
	ref := p.CheckpointRef()
	tree := git(t, p.Root, "rev-parse", ref+"^{tree}")
	for _, message := range []string{"checkpoint: 3 events", "checkpoint: 3 events\n\n" + versionTrailer + "other"} {
		old := git(t, p.Root, "commit-tree", "--no-gpg-sign", tree, "-m", message)
		git(t, p.Root, "update-ref", ref, old)
		mustCreate(t, p, "next "+strings.ReplaceAll(message, "\n", " "))
		total := len(readLogLines(t, p))
		res, err := p.Checkpoint(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Validated != total {
			t.Errorf("after %q: Validated = %d, want the whole log of %d", message, res.Validated, total)
		}
		mustCreate(t, p, "after")
		res, err = p.Checkpoint(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Validated != 1 {
			t.Errorf("after %q, the next checkpoint: Validated = %d, want 1", message, res.Validated)
		}
	}
}

func TestCheckpointRefusesALogThatDoesNotContinueTheLastOne(t *testing.T) {
	t.Parallel()
	for _, objectFormat := range []string{"sha1", "sha256"} {
		t.Run(objectFormat, func(t *testing.T) {
			t.Parallel()
			tests := []struct {
				name   string
				mutate func(t *testing.T, p *Project, lines []string)
			}{
				{"a log of another history", func(t *testing.T, p *Project, lines []string) {
					other, _ := gitProject(t)
					for _, title := range []string{"different", "history", "entirely", "longer"} {
						mustCreate(t, other, title)
					}
					data, _ := os.ReadFile(other.Log.Path())
					writeLog(t, p, string(data))
				}},
				{"a hand edit of a line that the checkpoint holds", func(t *testing.T, p *Project, lines []string) {
					edited := strings.Replace(lines[1], "one", "ONE", 1)
					if edited == lines[1] {
						t.Fatal("the edit changed nothing")
					}
					lines[1] = edited
					writeLog(t, p, strings.Join(lines, ""))
				}},
				{"a shorter log", func(t *testing.T, p *Project, lines []string) {
					writeLog(t, p, strings.Join(lines[:len(lines)-2], ""))
				}},
				{"a hand edit that changes the size", func(t *testing.T, p *Project, lines []string) {
					lines[1] = strings.Replace(lines[1], "one", "one more", 1)
					writeLog(t, p, strings.Join(lines, ""))
				}},
			}
			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					p := checkpointedProjectIn(t, objectFormat)
					old := git(t, p.Root, "rev-parse", p.CheckpointRef())
					tc.mutate(t, p, readLogLines(t, p))
					if _, err := p.Checkpoint(context.Background(), false); !errors.Is(err, ErrNotExtension) {
						t.Errorf("err = %v, want ErrNotExtension", err)
					}
					if got := git(t, p.Root, "rev-parse", p.CheckpointRef()); got != old {
						t.Errorf("the ref moved to %s", got)
					}
				})
			}
		})
	}
}

func TestCheckpointOfAnUnchangedLogIsUnchanged(t *testing.T) {
	t.Parallel()
	for _, objectFormat := range []string{"sha1", "sha256"} {
		t.Run(objectFormat, func(t *testing.T) {
			t.Parallel()
			p := checkpointedProjectIn(t, objectFormat)
			old := git(t, p.Root, "rev-parse", p.CheckpointRef())
			res, err := p.Checkpoint(context.Background(), false)
			if err != nil || !res.Unchanged || res.Commit != old {
				t.Errorf("checkpoint = %+v, %v; want Unchanged at %s", res, err, old)
			}
		})
	}
}

func TestCheckpointRefusesABadTail(t *testing.T) {
	t.Parallel()
	skip := func(lines []string) string {
		last := lines[len(lines)-1]
		seq := eventlog.FormatSeq(len(lines) + 5)
		return regexp.MustCompile(`"sequence":"\d+"`).ReplaceAllString(last, `"sequence":"`+seq+`"`)
	}
	tests := []struct {
		name string
		tail func(lines []string) string
		want string
	}{
		{"a torn last line", func([]string) string { return `{"seq` }, eventlog.ErrPartialLine.Error()},
		{"a bad line", func([]string) string { return "not json\n" }, "line "},
		{"a gap", skip, "not contiguous"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := checkpointedProject(t)
			old := git(t, p.Root, "rev-parse", p.CheckpointRef())
			data, _ := os.ReadFile(p.Log.Path())
			writeLog(t, p, string(data)+tc.tail(logLines(data)))
			_, err := p.Checkpoint(context.Background(), false)
			if err == nil || errors.Is(err, ErrNotExtension) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want a bad tail that says %q", err, tc.want)
			}
			if got := git(t, p.Root, "rev-parse", p.CheckpointRef()); got != old {
				t.Errorf("the ref moved to %s", got)
			}
		})
	}
}
