package main

import (
	"fmt"
	"os"
)

// ANSI SGR codes for `acs show`'s palette. Every one is a named color, so
// each terminal's own theme picks the shade: the same code reads well on a
// dark or a light background.
const (
	ansiReset  = "\x1b[0m"
	ansiBold   = "\x1b[1m"
	ansiDim    = "\x1b[2m"
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiBlue   = "\x1b[34m"
	ansiCyan   = "\x1b[36m"
	ansiGray   = "\x1b[90m"
)

// A painter wraps a piece of text in an SGR code. A false painter leaves
// text unchanged, so the same rendering code runs whether color is on or
// off: no color carries meaning alone, since the words never change.
type painter bool

// paint wraps s in code, or returns s unchanged when p is off or s is
// empty.
func (p painter) paint(code, s string) string {
	if !p || s == "" {
		return s
	}
	return code + s + ansiReset
}

// categoryColor is the SGR code for a status category: todo, active,
// frozen or done. An unknown category gets no color.
func categoryColor(category string) string {
	switch category {
	case "todo":
		return ansiBlue
	case "active":
		return ansiGreen
	case "frozen":
		return ansiYellow
	case "done":
		return ansiGray
	default:
		return ""
	}
}

// isTerminalFunc reports whether f is a terminal. `acs show` colors its
// output, and reads a human's own config file, only when this is true: an
// agent or a script that reads `acs show` through a pipe sees neither. A
// test replaces it, since a pipe from [os.Pipe] is never a terminal.
var isTerminalFunc = func(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// resolveColor decides whether `acs show` colors its text output.
// flag is the --color value, or empty when the caller did not give one.
// fromConfig is the user config file's show.color value, or empty; it is
// consulted only when the caller already read that file for a terminal.
// noColor is whether the NO_COLOR environment variable is set, in any
// value, per https://no-color.org.
//
// An explicit flag wins over everything else. Otherwise, NO_COLOR turns
// color off. Otherwise, fromConfig applies, or "auto" with neither. "auto"
// colors the output only when terminal is true.
func resolveColor(flag, fromConfig string, terminal, noColor bool) (bool, error) {
	mode := flag
	if mode == "" {
		if noColor {
			return false, nil
		}
		mode = fromConfig
	}
	if mode == "" {
		mode = "auto"
	}
	switch mode {
	case "auto":
		return terminal, nil
	case "always":
		return true, nil
	case "never":
		return false, nil
	}
	return false, fmt.Errorf("unknown --color %q; known values: auto, always, never", mode)
}
