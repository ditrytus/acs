package main

import (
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
	for _, shared := range byName(prof.ShortCommands()) {
		if shared[0].Name == name {
			return shortCommand(prof, shared), true, nil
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
	for _, shared := range byName(prof.ShortCommands()) {
		// The engine lists ask and answer itself.
		if name := shared[0].Name; name == profile.CommandAsk || name == profile.CommandAnswer {
			continue
		}
		list = append(list, shortCommand(prof, shared))
	}
	if len(list) > 0 {
		fmt.Fprintln(w, "\nCommands of the profile:")
		writeCommands(w, list)
	}
}

// byName groups shorts by the name of the command, in the order of the first
// of each name. Several types can name one command that closes an item with a
// note.
func byName(shorts []profile.ShortCommand) [][]profile.ShortCommand {
	var out [][]profile.ShortCommand
	at := map[string]int{}
	for _, short := range shorts {
		k, ok := at[short.Name]
		if !ok {
			k = len(out)
			at[short.Name] = k
			out = append(out, nil)
		}
		out[k] = append(out[k], short)
	}
	return out
}

// shortCommand is the command that the shorts of one name make, with its usage
// from the type of items.
func shortCommand(prof *profile.Profile, shorts []profile.ShortCommand) command {
	if shorts[0].Outcome == "" {
		return openCommand(prof.Items[shorts[0].Type], shorts[0])
	}
	return closeCommand(prof, shorts)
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

// closeCommand closes items of a type with an outcome. The command closes one
// item when the outcome needs a note, or when the close gives an answer as
// text: a number after that item's SEQ is then a part of the text. Every other
// command closes the items that its arguments name, or every open one,
// and takes a NOTE after a single SEQ. With shorts of several types, the item
// that SEQ names says which type closes it.
func closeCommand(prof *profile.Profile, shorts []profile.ShortCommand) command {
	short := shorts[0]
	typ := prof.Items[short.Type]
	o := typ.Outcomes[short.Outcome]
	required := o.NoteRequired()
	one := typ.ClosesOne(short.Outcome)
	done := o.Done
	if done == "" {
		done = short.Outcome
	}
	c := command{
		name:    short.Name,
		args:    typ.CloseUsage(short.Outcome, true),
		summary: fmt.Sprintf("Close an item of the type %s with the outcome %s (%s)", typeNames(shorts), short.Outcome, strings.Join(o.Restrict, ", ")),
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
		if len(shorts) > 1 {
			s, err := p.State()
			if err != nil {
				return err
			}
			t, err := s.Task(pos[0])
			if err != nil {
				return err
			}
			item := t.Item(seqs[0])
			k := -1
			if item != nil {
				k = slices.IndexFunc(shorts, func(sh profile.ShortCommand) bool { return sh.Type == item.Type })
			}
			if k < 0 {
				return fmt.Errorf("%s has no %s #%d", t.ID, typeNames(shorts), seqs[0])
			}
			short = shorts[k]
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

// typeNames joins the types of shorts.
func typeNames(shorts []profile.ShortCommand) string {
	names := make([]string, len(shorts))
	for i, short := range shorts {
		names[i] = short.Type
	}
	return strings.Join(names, " or ")
}

// isSeq reports whether word is a sequence number.
func isSeq(word string) bool {
	_, err := parseSeq(word)
	return err == nil
}
