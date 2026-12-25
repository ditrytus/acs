package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// itemArgs collects the repeatable --arg NAME=VALUE flag.
type itemArgs map[string]string

// String implements [flag.Value].
func (a itemArgs) String() string { return "" }

// Set implements [flag.Value].
func (a itemArgs) Set(s string) error {
	name, value, ok := strings.Cut(s, "=")
	if !ok || name == "" {
		return fmt.Errorf("%q is not NAME=VALUE", s)
	}
	a[name] = value
	return nil
}

func runItem(dir string, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: " + synopsis("item"))
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "open":
		return runItemOpen(dir, rest)
	case "close":
		return runItemClose(dir, rest)
	case "list":
		return runItemList(dir, rest)
	case "help":
		return runItemHelp(dir, rest)
	default:
		return fmt.Errorf("%q is not a known sub-command (known: open, close, list, help)", sub)
	}
}

func runItemOpen(dir string, args []string) error {
	fs := newFlags("item open")
	file := textFileFlag(fs)
	values := itemArgs{}
	fs.Var(values, "arg", "argument NAME=VALUE of the type (repeatable)")
	hold := fs.Bool("hold", false, "the item holds the task, for a type that lets the opener choose")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return errors.New("usage: acs item open ID TYPE [--arg NAME=VALUE] [--hold] [--file F] [TEXT]")
	}
	return openItem(dir, pos[0], pos[1], *file, pos[2:], values, *hold, func(p *board.Project, seq int, a board.Actor) {
		fmt.Printf("%s: item #%d (%s) opened by %s\n", pos[0], seq, pos[1], a)
	})
}

// openItem opens an item of the type typ on the task id. The text comes from
// words or file and becomes the argument text. done reports the new item.
func openItem(dir, id, typ, file string, words []string, values itemArgs, hold bool, done func(*board.Project, int, board.Actor)) error {
	// An argument holds text that the command records, as TEXT does.
	for _, name := range slices.Sorted(maps.Keys(values)) {
		if _, err := recordText("", []string{values[name]}); err != nil {
			return fmt.Errorf("--arg %s: %w", name, err)
		}
	}
	if file != "" || len(words) > 0 {
		text, err := recordText(file, words)
		if err != nil {
			return err
		}
		if _, dup := values["text"]; dup {
			return errors.New("give TEXT or --arg text=VALUE, not both")
		}
		values["text"] = text
	}
	p, who, err := loadWithIdentity(dir)
	if err != nil {
		return err
	}
	seq, err := p.OpenItem(who.Actor, who.Task, id, typ, values, hold)
	if err != nil {
		return err
	}
	done(p, seq, who.Actor)
	return afterWrite(p, false)
}

func runItemClose(dir string, args []string) error {
	fs := newFlags("item close")
	file := textFileFlag(fs)
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 3 {
		return errors.New("usage: acs item close ID ITEM OUTCOME [--file F] [NOTE]")
	}
	item, err := strconv.Atoi(strings.TrimPrefix(pos[1], "#"))
	if err != nil {
		return fmt.Errorf("%q is not the id of an item", pos[1])
	}
	var note string
	if *file != "" || len(pos) > 3 {
		if note, err = textOrFile(*file, pos[3:]); err != nil {
			return err
		}
	}
	p, id, err := loadWithIdentity(dir)
	if err != nil {
		return err
	}
	if err := p.CloseItem(id.Actor, id.Task, pos[0], item, pos[2], note); err != nil {
		return err
	}
	fmt.Printf("%s: item #%d closed with %s by %s\n", pos[0], item, pos[2], id.Actor)
	return afterWrite(p, false)
}

func runItemList(dir string, args []string) error {
	pos, err := parse(newFlags("item list"), args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: acs item list [ID]")
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	ids := s.Order
	if len(pos) == 1 {
		if _, err := s.Task(pos[0]); err != nil {
			return err
		}
		ids = pos
	}
	writeItemList(os.Stdout, s, ids)
	return nil
}

// writeItemList writes a line for each open item of the tasks ids.
func writeItemList(w io.Writer, s *board.State, ids []string) {
	for _, id := range ids {
		for _, i := range s.Tasks[id].OpenItems() {
			fmt.Fprintf(w, "%s #%d %s by %s: %s\n", id, i.Seq, i.Type, i.Actor, strings.ReplaceAll(i.Text(), "\n", " "))
		}
	}
}

func runItemHelp(dir string, args []string) error {
	pos, err := parse(newFlags("item help"), args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return errors.New("usage: acs item help [TYPE]")
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	types := slices.Sorted(maps.Keys(p.Profile.Items))
	if len(pos) == 1 {
		if p.Profile.Items[pos[0]] == nil {
			return fmt.Errorf("the profile has no type of items %q (known: %s)", pos[0], strings.Join(types, ", "))
		}
		types = pos
	}
	for n, name := range types {
		if n > 0 {
			fmt.Println()
		}
		writeItemHelp(os.Stdout, name, p.Profile.Items[name])
	}
	return nil
}

// writeItemHelp writes what an actor reads about the type of items name.
func writeItemHelp(w io.Writer, name string, t *profile.ItemType) {
	fmt.Fprintf(w, "%s: %s\n", name, t.Description)
	hold, when := "", "holds"
	if t.Open.Hold == profile.ItemHoldOpener {
		hold, when = " [--hold]", "holds with --hold"
	}
	fmt.Fprintf(w, "  acs item open ID %s [--arg NAME=VALUE]%s [TEXT]\n", name, hold)
	fmt.Fprintf(w, "  opened by: %s\n", strings.Join(t.Open.Restrict, ", "))
	for _, h := range t.Holds {
		key, set := h.Set()
		fmt.Fprintf(w, "  %s: %s %s\n", when, key, set)
	}
	if t.Open.When != "" {
		fmt.Fprintf(w, "  when: %s\n", t.Open.When)
	}
	writeRoles(w, "  ", t.Open.Roles)
	for _, arg := range slices.Sorted(maps.Keys(t.Args)) {
		a := t.Args[arg]
		required := ""
		if a.Required {
			required = ", required"
		}
		fmt.Fprintf(w, "  %s (%s%s): %s\n", arg, a.Kind, required, a.Help)
	}
	for _, outcome := range slices.Sorted(maps.Keys(t.Outcomes)) {
		o := t.Outcomes[outcome]
		note := "[NOTE]"
		if o.NoteRequired() {
			note = "NOTE"
		}
		fmt.Fprintf(w, "  acs item close ID ITEM %s %s (%s)", outcome, note, strings.Join(o.Restrict, ", "))
		if o.When != "" {
			fmt.Fprintf(w, ": %s", o.When)
		}
		fmt.Fprintln(w)
		writeRoles(w, "    ", o.Roles)
	}
}

// writeRoles writes the sentence that a type has for each agent type.
func writeRoles(w io.Writer, indent string, roles map[string]string) {
	for _, role := range slices.Sorted(maps.Keys(roles)) {
		fmt.Fprintf(w, "%sfor %s: %s\n", indent, role, roles[role])
	}
}
