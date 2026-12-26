package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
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
	for _, c := range profileCommandList(prof) {
		if c.name == name {
			return c, true, nil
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
	if list := profileCommandList(prof); len(list) > 0 {
		fmt.Fprintln(w, "\nCommands of the profile:")
		writeCommands(w, list)
	}
}

// profileCommandList returns the commands that the types of items name, one
// for each name: a command that opens works on one type, and a command that
// closes on every type that names it.
func profileCommandList(prof *profile.Profile) []command {
	shorts := prof.ShortCommands()
	byName := map[string][]profile.ShortCommand{}
	for _, short := range shorts {
		byName[short.Name] = append(byName[short.Name], short)
	}
	var list []command
	for _, short := range shorts {
		same := byName[short.Name]
		if same == nil {
			continue
		}
		delete(byName, short.Name)
		if short.Outcome == "" {
			list = append(list, openCommand(prof.Items[short.Type], short))
		} else {
			list = append(list, closeCommand(prof, same))
		}
	}
	return list
}

// openCommand opens an item of a type. The argument text of the type is the
// TEXT of the command, and each other argument is an --arg.
func openCommand(typ *profile.ItemType, short profile.ShortCommand) command {
	chooses := typ.Open.Hold == profile.ItemHoldOpener
	others := false
	for name := range typ.Args {
		others = others || name != profile.ItemTextArg
	}
	text, hasText := typ.Args[profile.ItemTextArg]
	c := command{
		name:    short.Name,
		args:    typ.OpenUsage(true),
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

// closeCommand closes items of the types that name one command, each with the
// outcome that its type gives the command. The types take one form, which
// [profile.Profile] checks. The command closes one item when the outcome needs
// a note, or when a close gives an answer as text: a number after that item's
// SEQ is then a part of the text. Every other command closes the items that its
// arguments name, or every open one, and takes a NOTE after a single SEQ.
func closeCommand(prof *profile.Profile, shorts []profile.ShortCommand) command {
	name := shorts[0].Name
	first := prof.Items[shorts[0].Type]
	required := first.Outcomes[shorts[0].Outcome].NoteRequired()
	one := first.ClosesOne(shorts[0].Outcome)
	outcomes, done := map[string]string{}, map[string]string{}
	var parts []string
	for _, short := range shorts {
		o := prof.Items[short.Type].Outcomes[short.Outcome]
		outcomes[short.Type] = short.Outcome
		done[short.Type] = cmp.Or(o.Done, short.Outcome)
		parts = append(parts, fmt.Sprintf("of the type %s with the outcome %s (%s)", short.Type, short.Outcome, strings.Join(o.Restrict, ", ")))
	}
	c := command{
		name:    name,
		args:    first.CloseUsage(shorts[0].Outcome, true),
		summary: "Close an item " + strings.Join(parts, ", or "),
	}
	usageError := errors.New("usage: acs " + c.name + " " + c.args)
	c.run = func(dir string, args []string) error {
		fs := newFlags(name)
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
		closed, err := p.CloseItems(id.Actor, id.Task, pos[0], outcomes, seqs, text)
		if err != nil {
			return err
		}
		// With a NOTE, the line names the item, so that a word which was meant as
		// a second number shows.
		if one || noted {
			fmt.Printf("%s: %s #%d %s by %s\n", pos[0], closed[0], seqs[0], done[closed[0]], id.Actor)
		} else {
			var words []string
			for _, typ := range closed {
				if !slices.Contains(words, done[typ]) {
					words = append(words, done[typ])
				}
			}
			fmt.Printf("%s: %s by %s\n", pos[0], strings.Join(words, ", "), id.Actor)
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
