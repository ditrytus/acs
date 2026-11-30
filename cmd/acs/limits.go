package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/ditrytus/acs/internal/board"
)

// A limitEntry is one entry of `acs limits -o json`. Kind tells a named
// limit ("limit") from the limit of an agent type ("agent"), because the two
// can have the same name.
type limitEntry struct {
	Kind string `json:"kind"`
	board.LimitCount
}

func runLimits(dir string, args []string) error {
	fs := newFlags("limits")
	var output string
	fs.StringVar(&output, "o", "", "output format: table (default) or json")
	fs.StringVar(&output, "output", "", "same as -o")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	format, err := parseFormat(output, "table", "json")
	if err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	s, err := p.State()
	if err != nil {
		return err
	}
	// Not a nil slice: with no limit, the JSON is an empty list.
	limits := []limitEntry{}
	named, agents := p.LimitCounts(s)
	for _, l := range named {
		limits = append(limits, limitEntry{Kind: "limit", LimitCount: l})
	}
	for _, l := range agents {
		limits = append(limits, limitEntry{Kind: "agent", LimitCount: l})
	}
	if format == "json" {
		return writeStructured(os.Stdout, format, limits)
	}
	if len(limits) == 0 {
		fmt.Println("no limits")
		return nil
	}
	return writeLimitTable(os.Stdout, limits)
}

func writeLimitTable(w io.Writer, limits []limitEntry) error {
	var table strings.Builder
	tw := tabwriter.NewWriter(&table, 0, 4, 2, ' ', 0)
	// Each row ends the count cell with a tab, even with no ID: a row with
	// no tab there would end the column, and the IDs would not align.
	for _, l := range limits {
		fmt.Fprintf(tw, "%s\t%d of %d\t%s\n", l.Name, l.Count, l.Max, strings.Join(l.Tasks, " "))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	for line := range strings.Lines(table.String()) {
		if _, err := fmt.Fprintln(w, strings.TrimRight(line, " \n")); err != nil {
			return err
		}
	}
	return nil
}
