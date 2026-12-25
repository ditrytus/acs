package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// errNoBoard marks the reason why there is no board to read a profile from.
type errNoBoard struct{ error }

// boardProfile returns the profile of the board that dir selects. With no
// board, the error is an [errNoBoard]. The notices that follow a command do not
// use the board that it loads.
func boardProfile(dir string) (*profile.Profile, error) {
	root, _, err := board.FindRootOrSession(dir, os.Getenv)
	if err != nil {
		return nil, errNoBoard{err}
	}
	p, err := board.Load(root)
	if err != nil {
		return nil, err
	}
	return p.Profile, nil
}

// profileCommand returns the command name that the profile of the board names.
// found is false when it names none; err says why the profile cannot be read,
// and is an [errNoBoard] when there is no board.
func profileCommand(dir, name string) (c command, found bool, err error) {
	prof, err := boardProfile(dir)
	if err != nil {
		return command{}, false, err
	}
	for _, short := range prof.ShortCommands() {
		if short.Name == name {
			return shortCommand(prof, short), true, nil
		}
	}
	return command{}, false, nil
}

// writeProfileCommands writes the part of the command list that the profile of
// the board adds, or says why it has none to write.
func writeProfileCommands(w io.Writer, dir string) {
	prof, err := boardProfile(dir)
	switch {
	case errors.As(err, new(errNoBoard)):
		fmt.Fprintf(w, "\nThe list has the commands of the engine only, because there is no board here: %v\n", err)
		return
	case err != nil:
		fmt.Fprintf(w, "\nThe list has the commands of the engine only: the profile of the board cannot be read: %v\n", err)
		return
	}
	var list []command
	for _, short := range prof.ShortCommands() {
		list = append(list, shortCommand(prof, short))
	}
	if len(list) > 0 {
		fmt.Fprintln(w, "\nCommands of the profile:")
		writeCommands(w, list)
	}
}

// shortCommand is the command that short names, with its usage from the type of
// items.
func shortCommand(prof *profile.Profile, short profile.ShortCommand) command {
	typ := prof.Items[short.Type]
	if short.Outcome == "" {
		return openCommand(typ, short)
	}
	return closeCommand(typ, short)
}

// openCommand opens an item of a type. The argument text of the type is the
// TEXT of the command, and each other argument is an --arg.
func openCommand(typ *profile.ItemType, short profile.ShortCommand) command {
	words := []string{"ID"}
	chooses := typ.Open.Hold == profile.ItemHoldOpener
	if chooses {
		words = append(words, "[--hold]")
	}
	others := false
	for _, name := range slices.Sorted(maps.Keys(typ.Args)) {
		if name == "text" {
			continue
		}
		others = true
		word := "--arg " + name + "=VALUE"
		if !typ.Args[name].Required {
			word = "[" + word + "]"
		}
		words = append(words, word)
	}
	text, hasText := typ.Args["text"]
	if hasText {
		word := "TEXT"
		if !text.Required {
			word = "[TEXT]"
		}
		words = append(words, "[--file F]", word)
	}
	c := command{
		name:    short.Name,
		args:    strings.Join(words, " "),
		summary: "Open an item of the type " + short.Type,
	}
	if typ.Description != "" {
		c.summary += ": " + typ.Description
	}
	usageError := errors.New("usage: acs " + c.name + " " + c.args)
	c.run = func(dir string, args []string) error {
		fs := newFlags(short.Name)
		values := itemArgs{}
		file := new(string)
		if hasText {
			file = textFileFlag(fs)
		}
		hold := new(bool)
		if chooses {
			hold = fs.Bool("hold", false, "the item holds the task")
		}
		if others {
			fs.Var(values, "arg", "argument NAME=VALUE of the type (repeatable)")
		}
		pos, err := parse(fs, args)
		if err != nil {
			return err
		}
		if len(pos) < 1 || !hasText && len(pos) > 1 || text.Required && *file == "" && len(pos) < 2 {
			return usageError
		}
		// The command prints nothing, as a note does.
		return openItem(dir, pos[0], short.Type, *file, pos[1:], values, *hold, func(*board.Project, int, board.Actor) {})
	}
	return c
}

// closeCommand closes items of a type with an outcome. The command closes one
// item when the outcome needs a note, or when the close gives an answer as
// text: a number after that item's SEQ is then a part of the text. Every other
// command closes the items that its arguments name, or every open one,
// and takes a NOTE after a single SEQ.
func closeCommand(typ *profile.ItemType, short profile.ShortCommand) command {
	o := typ.Outcomes[short.Outcome]
	required := o.NoteRequired()
	one := required || typ.Response == profile.ItemResponseText
	var args string
	switch {
	case required:
		args = "ID SEQ [--file F] NOTE"
	case one:
		args = "ID SEQ [--file F] [NOTE]"
	default:
		args = "ID [SEQ...] | ID SEQ [--file F] NOTE"
	}
	done := o.Done
	if done == "" {
		done = short.Outcome
	}
	c := command{
		name:    short.Name,
		args:    args,
		summary: fmt.Sprintf("Close an item of the type %s with the outcome %s (%s)", short.Type, short.Outcome, strings.Join(o.Restrict, ", ")),
	}
	usageError := errors.New("usage: acs " + c.name + " " + c.args)
	c.run = func(dir string, args []string) error {
		fs := newFlags(short.Name)
		file := textFileFlag(fs)
		pos, err := parse(fs, args)
		if err != nil {
			return err
		}
		noted := *file != "" || len(pos) > 2 && (one || !isSeq(pos[2]))
		if len(pos) < 1 || (one || noted) && len(pos) < 2 || required && !noted || *file != "" && !one && len(pos) > 2 {
			return usageError
		}
		words, text := pos[1:], ""
		if one || noted {
			words = pos[1:2]
		}
		if noted {
			if text, err = textOrFile(*file, pos[2:]); err != nil {
				return err
			}
		}
		seqs, err := parseSeqs(words)
		if err != nil {
			return err
		}
		p, id, err := loadWithIdentity(dir)
		if err != nil {
			return err
		}
		if err := p.CloseItems(id.Actor, id.Task, pos[0], short.Type, seqs, short.Outcome, text); err != nil {
			return err
		}
		// With a NOTE, the line names the item, so that a word which was meant as
		// a second number shows.
		if one || noted {
			fmt.Printf("%s: %s #%d %s by %s\n", pos[0], short.Type, seqs[0], done, id.Actor)
		} else {
			fmt.Printf("%s: %s by %s\n", pos[0], done, id.Actor)
		}
		return afterWrite(p, false)
	}
	return c
}

// isSeq reports whether word is a sequence number.
func isSeq(word string) bool {
	_, err := parseSeq(word)
	return err == nil
}
