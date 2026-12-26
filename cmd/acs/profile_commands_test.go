package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// TestAProfileCannotNameACommandOrAFlagOfTheEngine holds the names that the
// profile refuses to the table of commands and its usage lines.
func TestAProfileCannotNameACommandOrAFlagOfTheEngine(t *testing.T) {
	t.Parallel()
	refusal := func(key, name string) string {
		path := filepath.Join(t.TempDir(), "profile.yaml")
		text := "profile: p\nitems:\n  remark:\n    open: {restrict: any, " + key + ": \"" + name + "\"}\n    outcomes:\n      seen: {restrict: human}\n"
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := profile.Load(path)
		if err == nil {
			return ""
		}
		return err.Error()
	}
	flags := map[string]bool{"-C": true, "-h": true, "--help": true}
	for _, c := range append([]command{{name: "help"}}, commands...) {
		if want := `"` + c.name + `" is a command of the engine`; !strings.Contains(refusal("command", c.name), want) {
			t.Errorf("a command %q: want %q", c.name, want)
		}
		for _, m := range usageFlag.FindAllStringSubmatch(c.args, -1) {
			flags[m[1]] = true
		}
	}
	for f := range flags {
		name := strings.TrimLeft(f, "-")
		if want := `"` + name + `" is a flag of the engine`; !strings.Contains(refusal("flag", name), want) {
			t.Errorf("a flag %q: want %q", name, want)
		}
	}
}

// TestAShortCommandTakesItsUsageFromTheType holds the usage of a command to the
// arguments of the type and the note of the outcome.
func TestAShortCommandTakesItsUsageFromTheType(t *testing.T) {
	t.Parallel()
	prof := &profile.Profile{Items: map[string]*profile.ItemType{"port": {
		Args: map[string]profile.ItemArg{"text": {}, "host": {Required: true}, "why": {}},
		Open: profile.ItemOpen{Command: "found"},
		Outcomes: map[string]profile.ItemOutcome{
			"fixed":  {Command: "fixed"},
			"refuse": {Command: "refuse", Note: profile.ItemNoteRequired},
		},
	}}}
	var got []string
	for _, c := range profileCommandList(prof) {
		got = append(got, c.name+" "+c.args)
	}
	want := []string{
		"found ID --arg host=VALUE [--arg why=VALUE] [--file F] [TEXT]",
		"fixed ID [SEQ...] | ID SEQ [--file F] NOTE",
		"refuse ID SEQ [--file F] NOTE",
	}
	if !slices.Equal(got, want) {
		t.Errorf("usage = %q, want %q", got, want)
	}
}

// TestAShortCommandKeepsTheNoteAndTheAnswer closes items with a note that an
// outcome does not require, and with an answer that is a number.
func TestAShortCommandKeepsTheNoteAndTheAnswer(t *testing.T) {
	p, root := newWaitProject(t)
	human := board.Actor{Name: "human"}
	task, err := p.CreateTask(human, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	open := func(typ string) string {
		seq, err := p.OpenItem(human, "", task.ID, typ, map[string]string{"text": "x"}, false)
		if err != nil {
			t.Fatal(err)
		}
		return strconv.Itoa(seq)
	}
	closed := func(seq string) (outcome, note string) {
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		n, _ := strconv.Atoi(seq)
		i := s.Tasks[task.ID].Item(n)
		return i.Outcome, i.Note
	}
	ack := runShort("ack")

	first, second, third := open("assumption"), open("assumption"), open("assumption")
	if err := ack(root, []string{task.ID, "looks", "good"}); err == nil {
		t.Error("a note with no number must be refused")
	}
	if err := ack(root, []string{task.ID, first, second, "good"}); err == nil {
		t.Error("a note with two numbers must be refused")
	}
	out, err := captureStdout(t, func() error { return ack(root, []string{task.ID, first, "too slow"}) })
	if err != nil {
		t.Fatal(err)
	}
	if want := task.ID + ": assumption #" + first + " acknowledged by human"; !strings.HasPrefix(out, want) {
		t.Errorf("output = %q, want %q", out, want)
	}
	if outcome, note := closed(first); outcome != "acknowledge" || note != "too slow" {
		t.Errorf("first = %q %q, want acknowledge with the note", outcome, note)
	}
	if outcome, _ := closed(second); outcome != "" {
		t.Errorf("second = %q, want open", outcome)
	}
	if err := ack(root, []string{task.ID, second, "#" + third}); err != nil {
		t.Fatal(err)
	}
	if outcome, note := closed(third); outcome != "acknowledge" || note != "" {
		t.Errorf("third = %q %q, want acknowledge with no note", outcome, note)
	}

	// The profile on disk has no such type, so the command comes from p.
	replyType := &profile.ItemType{
		Response: profile.ItemResponseText,
		Outcomes: map[string]profile.ItemOutcome{"acknowledge": {Command: "reply"}},
	}
	reply := closeCommand(&profile.Profile{Items: map[string]*profile.ItemType{"assumption": replyType}},
		[]profile.ShortCommand{{Name: "reply", Type: "assumption", Outcome: "acknowledge"}})
	asked, other := open("assumption"), open("assumption")
	if err := reply.run(root, []string{task.ID, asked, other}); err != nil {
		t.Fatal(err)
	}
	if _, note := closed(asked); note != other {
		t.Errorf("answer = %q, want %q", note, other)
	}
	if outcome, _ := closed(other); outcome != "" {
		t.Errorf("the item of the answer's number = %q, want open", outcome)
	}
}

// TestAClosingCommandOfTwoTypes holds one command for a name that two types
// give to an outcome.
func TestAClosingCommandOfTwoTypes(t *testing.T) {
	t.Parallel()
	typ := func(outcome string) *profile.ItemType {
		return &profile.ItemType{Outcomes: map[string]profile.ItemOutcome{
			outcome: {Command: "close-it", Restrict: profile.Actors{profile.ActorHuman}},
		}}
	}
	list := profileCommandList(&profile.Profile{Items: map[string]*profile.ItemType{"memo": typ("seen"), "note": typ("gone")}})
	if len(list) != 1 {
		t.Fatalf("commands = %d, want one", len(list))
	}
	if want := "of the type memo with the outcome seen (human), or of the type note with the outcome gone (human)"; !strings.Contains(list[0].summary, want) {
		t.Errorf("summary = %q, want %q", list[0].summary, want)
	}
}

// TestAnUnknownCommandWithNoBoardSaysWhy holds the reason to the message.
func TestAnUnknownCommandWithNoBoardSaysWhy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	_, found, err := profileCommand(dir, "ack")
	if found || !errors.As(err, new(errNoBoard)) || !strings.Contains(err.Error(), "no acs.yaml") {
		t.Errorf("profileCommand = %v, %v, want the reason of no board", found, err)
	}
}

// TestAShortCommandTakesTheHoldWhenItsTypeLetsTheOpenerChoose holds --hold to
// the type of items.
func TestAShortCommandTakesTheHoldWhenItsTypeLetsTheOpenerChoose(t *testing.T) {
	base, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "profile.yaml")
	text := "profile: t\nextends: " + base + "\nitems:\n  stop:\n    args: {text: {kind: text, required: true}}\n" +
		"    open: {restrict: any, hold: opener, command: stop}\n    holds: [{leave: current}]\n    outcomes:\n      seen: {restrict: human}\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := board.Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	c, found, err := profileCommand(root, "stop")
	if err != nil || !found {
		t.Fatalf("profileCommand = %v, %v", found, err)
	}
	if want := "ID [--hold] [--file F] TEXT"; c.args != want {
		t.Errorf("usage = %q, want %q", c.args, want)
	}
	for _, args := range [][]string{{task.ID, "free"}, {task.ID, "--hold", "held"}} {
		if err := c.run(root, args); err != nil {
			t.Fatal(err)
		}
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	items := s.Tasks[task.ID].OpenItems()
	if len(items) != 2 || items[0].Hold || !items[1].Hold {
		t.Errorf("holds = %+v, want the second item only", items)
	}
}
