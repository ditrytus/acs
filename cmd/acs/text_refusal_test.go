package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

const (
	dashRefusal = `the text is "-": to read standard input, write --file -`
	pathRefusal = "the text is the path of a file: to record the file's content, write --file PATH"
)

func TestAnswerRejectAndWithdrawRefuseADashAndRecordALonePath(t *testing.T) {
	p, root := newWaitProject(t)
	human := board.Actor{Name: "human"}
	developer := board.Actor{Name: "developer"}
	task, err := p.CreateTask(human, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"a default", "another default"} {
		if err := assumeTask(p, developer, "", task.ID, text); err != nil {
			t.Fatal(err)
		}
	}
	state, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var seqs []string
	for _, e := range mustEvents(t, state) {
		if e.ShortType() == board.TypeItemOpened {
			seqs = append(seqs, e.Sequence)
		}
	}
	if _, err := p.AskTask(developer, board.Ask{ID: task.ID, Text: "which file?"}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "answer.md")
	if err := os.WriteFile(file, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	t.Setenv("ACS_BACKEND", "none")

	for name, run := range map[string]func() error{
		"answer":   func() error { return runAnswer(root, []string{task.ID, "-"}) },
		"reject":   func() error { return runShort("reject")(root, []string{task.ID, seqs[0], "-"}) },
		"withdraw": func() error { return runShort("withdraw")(root, []string{task.ID, seqs[1], "-"}) },
	} {
		if err := run(); err == nil || err.Error() != dashRefusal {
			t.Errorf("acs %s with - = %v, want %q", name, err, dashRefusal)
		}
	}
	if err := runAnswer(root, []string{task.ID, file}); err != nil {
		t.Errorf("acs answer with a lone path: %v", err)
	}
	if err := runShort("reject")(root, []string{task.ID, seqs[0], file}); err != nil {
		t.Errorf("acs reject with a lone path: %v", err)
	}
	if err := runShort("withdraw")(root, []string{task.ID, seqs[1], file}); err != nil {
		t.Errorf("acs withdraw with a lone path: %v", err)
	}
}

func TestNoteAssumeAndAskRefuseALonePathOfAFile(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "developer")
	home := t.TempDir()
	t.Setenv("HOME", home)
	file := filepath.Join(home, "note.md")
	if err := os.WriteFile(file, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	pathInAFile := filepath.Join(t.TempDir(), "text.md")
	if err := os.WriteFile(pathInAFile, []byte(file+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for name, run := range map[string]func(string, []string) error{"note": runNote, "assume": runShort("assume"), "ask": runAsk} {
		for _, args := range [][]string{{file}, {"./note.md"}, {"~/note.md"}, {"--file", pathInAFile}} {
			err := run(root, append([]string{task.ID}, args...))
			if err == nil || err.Error() != pathRefusal {
				t.Errorf("acs %s %s = %v, want %q", name, strings.Join(args, " "), err, pathRefusal)
			}
		}
	}
	for _, text := range []string{"note.md", home, "./missing.md", "read " + file} {
		if err := runNote(root, []string{task.ID, text}); err != nil {
			t.Errorf("acs note %q: %v, want it recorded", text, err)
		}
	}
}

// runShort returns the function of the command name that the profile of the
// board names.
func runShort(name string) func(string, []string) error {
	return func(root string, args []string) error {
		c, found, err := profileCommand(root, name)
		if err != nil || !found {
			return fmt.Errorf("the profile names no command %q: %w", name, err)
		}
		return c.run(root, args)
	}
}
