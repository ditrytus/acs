package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"gopkg.in/yaml.v3"
)

// parseFormat returns raw, or known[0] if raw is empty. An unknown format is
// an error that lists the known ones.
func parseFormat(raw string, known ...string) (string, error) {
	if raw == "" {
		return known[0], nil
	}
	for _, k := range known {
		if raw == k {
			return raw, nil
		}
	}
	return "", fmt.Errorf("unknown output format %q; known formats: %s", raw, strings.Join(known, ", "))
}

// writeStructured writes v as JSON or YAML.
func writeStructured(w io.Writer, format string, v any) error {
	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	case "yaml":
		enc := yaml.NewEncoder(w)
		if err := enc.Encode(v); err != nil {
			return err
		}
		return enc.Close()
	}
	return fmt.Errorf("acs: no structured writer for format %q", format)
}

// csvHeader is the column order of `acs list -o csv`.
var csvHeader = []string{"id", "priority", "title", "type", "workflow", "status", "category", "owner", "since", "blockers"}

// writeListCSV writes one row per view, in csvHeader's column order, with a
// header row first. Blockers are space-separated, since commas already
// separate columns.
func writeListCSV(w io.Writer, views []board.TaskView) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(csvHeader); err != nil {
		return err
	}
	for _, v := range views {
		row := []string{
			v.ID, board.PriorityLabel(v.Priority), v.Title, v.Type, v.Workflow, v.Status, v.Category, v.Owner,
			v.Since.UTC().Format(time.RFC3339),
			strings.Join(v.BlockedBy, " "),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
