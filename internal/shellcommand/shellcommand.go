// Package shellcommand reads the text of a shell command into the commands
// that a shell runs for it, so that a pattern can tell a command from a word
// inside a quoted string, a heredoc or a comment.
package shellcommand

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Commands returns one line for each command that a shell runs for text, also
// the commands inside a substitution, a subshell, a compound command, the
// string of `sh -c`, `eval` or `trap`, and a heredoc that a shell reads.
//
// A line is the words of one command, joined by one space, with the quotes
// removed and the command word without its directory. Redirections,
// assignments, comments and heredoc bodies are not part of a line. A
// substitution stays in its word, as `$(…)` or `<(…)` around its own lines,
// joined by "; ". A variable that the text set from a substitution is
// replaced by that substitution.
//
// A command that runs a further command, such as sudo or xargs, gives one
// line as written and one for the further command. xargs also gives "xargs "
// and the further command, without the options of xargs.
//
// Text that is not valid in bash or in zsh is split at the shell's own
// separators, quoted or not.
func Commands(text string) []string {
	r := &reader{vars: map[string]string{}}
	r.read(text)
	return r.lines
}

// maxDepth bounds how deep a reader follows a string that is itself a shell
// command.
const maxDepth = 8

type reader struct {
	lines []string
	vars  map[string]string
	depth int
}

var separators = regexp.MustCompile("\\$\\(|[;&|\n()`]")

func (r *reader) read(text string) {
	if r.depth >= maxDepth {
		return
	}
	r.depth++
	defer func() { r.depth-- }()
	for _, lang := range []syntax.LangVariant{syntax.LangBash, syntax.LangZsh} {
		f, err := syntax.NewParser(syntax.Variant(lang)).Parse(strings.NewReader(text), "")
		if err == nil {
			r.walk(f)
			return
		}
	}
	for _, part := range separators.Split(text, -1) {
		r.command(strings.Fields(part))
	}
}

func (r *reader) walk(node syntax.Node) {
	syntax.Walk(node, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Stmt:
			r.stmt(n)
		case *syntax.CallExpr:
			words := make([]string, len(n.Args))
			for i, w := range n.Args {
				words[i] = r.word(w)
			}
			r.command(words)
		case *syntax.Assign:
			r.assign(n)
		case *syntax.ForClause:
			if it, ok := n.Loop.(*syntax.WordIter); ok {
				r.set(it.Name.Value, r.words(it.Items))
			}
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				r.taintReads(n.Y, "$("+strings.Join(r.sub([]*syntax.Stmt{n.X}), "; ")+")")
			}
		}
		return true
	})
}

// stmt handles what the redirections of a statement feed into it: the body
// of a heredoc that a shell runs, and the source of the variables of a read.
func (r *reader) stmt(s *syntax.Stmt) {
	for _, redir := range s.Redirs {
		var input *syntax.Word
		switch redir.Op {
		case syntax.Hdoc, syntax.DashHdoc:
			input = redir.Hdoc
		case syntax.WordHdoc, syntax.RdrIn:
			input = redir.Word
		}
		if input == nil {
			continue
		}
		text := r.word(input)
		if call, ok := s.Cmd.(*syntax.CallExpr); ok && redir.Op != syntax.RdrIn && r.readsScript(call) {
			r.read(text)
		}
		r.taintReads(s.Cmd, text)
	}
}

// readsScript reports whether call is a shell that takes its commands from
// its standard input.
func (r *reader) readsScript(call *syntax.CallExpr) bool {
	words := make([]string, len(call.Args))
	for i, w := range call.Args {
		words[i] = r.word(w)
	}
	for len(words) > 0 {
		name := path.Base(words[0])
		if shells[name] {
			return !slices.ContainsFunc(words[1:], func(w string) bool { return !strings.HasPrefix(w, "-") })
		}
		words = unwrap(name, words[1:])
	}
	return false
}

// taintReads records source as the value of each variable that a read inside
// node sets, when source holds a substitution.
func (r *reader) taintReads(node syntax.Node, source string) {
	if node == nil || !substituted(source) {
		return
	}
	syntax.Walk(node, func(n syntax.Node) bool {
		call, ok := n.(*syntax.CallExpr)
		if !ok || len(call.Args) < 2 || call.Args[0].Lit() != "read" {
			return true
		}
		for _, w := range call.Args[1:] {
			if name := w.Lit(); name != "" && !strings.HasPrefix(name, "-") {
				r.vars[name] = source
			}
		}
		return true
	})
}

func (r *reader) assign(a *syntax.Assign) {
	if a.Name == nil || a.Naked {
		return
	}
	var value string
	switch {
	case a.Value != nil:
		value = r.word(a.Value)
	case a.Array != nil:
		for _, elem := range a.Array.Elems {
			if elem.Value != nil {
				value += r.word(elem.Value) + " "
			}
		}
	}
	r.set(a.Name.Value, strings.TrimSpace(value))
}

func (r *reader) set(name, value string) {
	if substituted(value) {
		r.vars[name] = value
	} else {
		delete(r.vars, name)
	}
}

func substituted(s string) bool {
	return strings.Contains(s, "$(") || strings.Contains(s, "<(")
}

func (r *reader) words(words []*syntax.Word) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = r.word(w)
	}
	return strings.Join(out, " ")
}

func (r *reader) word(w *syntax.Word) string {
	var b strings.Builder
	r.parts(&b, w.Parts, false)
	return b.String()
}

var (
	unquotedEscape = regexp.MustCompile(`\\(\n|.)`)
	quotedEscape   = regexp.MustCompile("\\\\(\n|[\"\\\\$`])")
)

func unescape(re *regexp.Regexp, s string) string {
	return re.ReplaceAllStringFunc(s, func(m string) string { return strings.TrimPrefix(m[1:], "\n") })
}

func (r *reader) parts(b *strings.Builder, parts []syntax.WordPart, quoted bool) {
	for _, part := range parts {
		switch p := part.(type) {
		case *syntax.Lit:
			re := unquotedEscape
			if quoted {
				re = quotedEscape
			}
			b.WriteString(unescape(re, p.Value))
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			r.parts(b, p.Parts, true)
		case *syntax.ParamExp:
			if p.Param == nil {
				b.WriteString("$")
			} else if v, ok := r.vars[p.Param.Value]; ok {
				b.WriteString(v)
			} else {
				b.WriteString("$" + p.Param.Value)
			}
		case *syntax.CmdSubst:
			b.WriteString("$(" + strings.Join(r.sub(p.Stmts), "; ") + ")")
		case *syntax.ProcSubst:
			b.WriteString("<(" + strings.Join(r.sub(p.Stmts), "; ") + ")")
		case *syntax.ArithmExp:
			b.WriteString("$((...))")
		case *syntax.ExtGlob:
			b.WriteString(p.Pattern.Value)
		}
	}
}

// sub returns the lines of stmts, apart from the lines of r.
func (r *reader) sub(stmts []*syntax.Stmt) []string {
	if r.depth >= maxDepth {
		return nil
	}
	inner := &reader{vars: map[string]string{}, depth: r.depth + 1}
	maps.Copy(inner.vars, r.vars)
	for _, s := range stmts {
		inner.walk(s)
	}
	return inner.lines
}

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// wrappers names the commands that run the command in their arguments, each
// with the letters of its options that take the next word as a value.
var wrappers = map[string]string{
	"sudo": "ughpCrtUD", "doas": "uCa", "env": "uC", "xargs": "nPIELsdaRJ",
	"exec": "a", "time": "o", "nohup": "", "command": "", "builtin": "",
	"nice": "n", "timeout": "sk", "stdbuf": "ioe", "setsid": "",
	"noglob": "", "nocorrect": "",
}

// unwrap returns the command that the wrapper name runs with args, or nil
// when name is not a wrapper or runs none.
func unwrap(name string, args []string) []string {
	valued, ok := wrappers[name]
	if !ok {
		return nil
	}
	for len(args) > 0 {
		arg := args[0]
		switch {
		case arg == "--":
			args = args[1:]
		case name == "command" && (arg == "-v" || arg == "-V"):
			return nil
		case len(arg) > 1 && arg[0] == '-':
			skip := 1
			if len(arg) == 2 && strings.IndexByte(valued, arg[1]) >= 0 {
				skip = 2
			}
			args = args[min(skip, len(args)):]
			continue
		case (name == "env" || name == "sudo") && strings.Contains(arg, "="):
			args = args[1:]
			continue
		}
		break
	}
	if name == "timeout" && len(args) > 0 {
		args = args[1:]
	}
	return args
}

// command adds the lines of one command with the words, and returns the words
// of the command that it runs in the end.
func (r *reader) command(words []string) []string {
	if len(words) == 0 {
		return nil
	}
	name := path.Base(words[0])
	words = append([]string{name}, words[1:]...)
	r.lines = append(r.lines, oneLine(words))

	if inner := unwrap(name, words[1:]); len(inner) > 0 {
		final := r.command(inner)
		if name == "xargs" {
			r.lines = append(r.lines, "xargs "+oneLine(final))
		}
		return final
	}
	switch {
	case name == "eval":
		r.read(strings.Join(words[1:], " "))
	case name == "trap" && len(words) > 2:
		r.read(words[1])
	case shells[name]:
		if script, ok := commandString(words[1:]); ok {
			r.read(script)
		}
	}
	return words
}

// commandString returns the argument of the -c option of a shell.
func commandString(args []string) (string, bool) {
	command := false
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-"):
			command = command || strings.Contains(a, "c")
		default:
			return a, command
		}
	}
	return "", false
}

func oneLine(words []string) string {
	return strings.ReplaceAll(strings.Join(words, " "), "\n", " ")
}
