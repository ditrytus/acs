package main

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/ditrytus/acs/internal/board"
)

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
	named, agents := p.LimitCounts(s)
	limits := append(append([]board.LimitCount{}, named...), agents...)
	if format == "json" {
		return writeStructured(os.Stdout, format, limits)
	}
	if len(limits) == 0 {
		fmt.Println("no limits")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	for _, l := range limits {
		fmt.Fprintf(tw, "%s\t%d of %d", l.Name, l.Count, l.Max)
		if len(l.Tasks) > 0 {
			fmt.Fprintf(tw, "\t%s", strings.Join(l.Tasks, " "))
		}
		fmt.Fprintln(tw)
	}
	return tw.Flush()
}
