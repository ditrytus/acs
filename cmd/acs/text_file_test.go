package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestRunNoteReadsTheTextFromAFileAndFromStandardInput(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "developer")

	const text = "run:\n\n```\nacs move T-1 review\n```\n- one\n- two"
	file := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runNote(root, []string{task.ID, "--file", file}); err != nil {
		t.Fatalf("runNote --file: %v", err)
	}
	withStdin(t, "from\nstdin", func() {
		if err := runNote(root, []string{task.ID, "--file", "-"}); err != nil {
			t.Errorf("runNote --file -: %v", err)
		}
	})

	var notes []string
	events, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range mustEvents(t, events) {
		if b := board.EventBlock(e); b != "" && e.ShortType() == board.TypeTaskNoted {
			notes = append(notes, b)
		}
	}
	if len(notes) != 2 || notes[0] != text || notes[1] != "from\nstdin" {
		t.Errorf("notes = %q, want the file's text and the standard input's, newlines kept", notes)
	}
}

func TestTextOrFileRefusesBothAndNeither(t *testing.T) {
	if _, err := textOrFile("f", []string{"word"}); err == nil {
		t.Error("TEXT and --file together must be an error")
	}
	if got, err := textOrFile("", []string{"a", "b"}); err != nil || got != "a b" {
		t.Errorf("textOrFile = %q, %v; want the words joined", got, err)
	}
	if _, err := textOrFile(filepath.Join(t.TempDir(), "missing"), nil); err == nil {
		t.Error("a missing file must be an error")
	}
}
