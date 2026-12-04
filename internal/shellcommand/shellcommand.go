// Package shellcommand reads the text of a shell command into the commands
// that a shell runs for it, so that a pattern can tell a command from a word
// inside a quoted string, a heredoc or a comment.
package shellcommand

import (
	"maps"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Commands returns one line for each command that a shell runs for text, also
// the commands inside a substitution, a subshell, a compound command and the
// string of `sh -c`, `eval` or `trap`, and the commands of a script that a
// shell reads from its standard input: a heredoc, a here-string, or the
// output of echo, printf or a heredoc through a pipe.
//
// A line is the words of one command, joined by one space, with the quotes
// removed and the command word without its directory. Redirections,
// assignments, comments and the other heredoc bodies are not part of a line. A
// substitution stays in its word, as `$(…)` or `<(…)` around the lines of its
// own commands, joined by "; ". A variable that the text set from a
// substitution is replaced by that substitution.
//
// A command that runs a further command, such as sudo or xargs, gives one
// line as written and one for the further command. Each line that comes from
// the command of xargs is also given with "xargs " before it, without the
// options of xargs.
//
// Text that is not valid in bash or in zsh is split at the shell's own
// separators, quoted or not.
func Commands(text string) []string {
	r := &reader{vars: map[string]string{}, substitutions: map[syntax.Node]string{}}
	r.read(text)
	lines := make([]string, len(r.lines))
	for i, l := range r.lines {
		lines[i] = l.text
	}
	return lines
}

const (
	// maxDepth bounds how deep a reader follows a string that is itself a
	// shell command.
	maxDepth = 8
	// maxValue bounds the substitution that a variable stands for, so that
	// assignments that repeat a variable cannot grow it without end.
	maxValue = 1000
)

// A line is one command. nested marks a command of a substitution, which the
// text of an outer substitution holds already, inside the word that has it.
type line struct {
	text   string
	nested bool
}

type reader struct {
	lines []line
	vars  map[string]string
	// substitutions holds the text of each substitution that was read, so
	// that each one is read once.
	substitutions map[syntax.Node]string
	depth         int
}

var separators = regexp.MustCompile("\\$\\(|[;&|\n()`]")

func (r *reader) add(text string) {
	r.lines = append(r.lines, line{text: text})
}

// since returns the commands of r.lines[start:], without those of the
// substitutions inside them, joined by "; ".
func (r *reader) since(start int) string {
	var own []string
	for _, l := range r.lines[start:] {
		if !l.nested {
			own = append(own, l.text)
		}
	}
	return strings.Join(own, "; ")
}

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
			r.command(r.args(n))
		case *syntax.Assign:
			r.assign(n)
		case *syntax.ForClause:
			if it, ok := n.Loop.(*syntax.WordIter); ok {
				r.set(it.Name.Value, r.words(it.Items))
			}
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				r.pipe(n)
				return false
			}
		case *syntax.CmdSubst:
			r.substitution(n, "$(", n.Stmts)
			return false
		case *syntax.ProcSubst:
			r.substitution(n, "<(", n.Stmts)
			return false
		}
		return true
	})
}

// pipe reads both sides of a pipe, and what the left side gives the right one:
// the source of the variables of a read, or the script of a shell.
func (r *reader) pipe(b *syntax.BinaryCmd) {
	start := len(r.lines)
	r.walk(b.X)
	r.taintReads(b.Y, "$("+r.since(start)+")")
	if call, ok := b.Y.Cmd.(*syntax.CallExpr); ok && r.readsScript(call) {
		for _, script := range r.written(b.X) {
			r.read(script)
		}
	}
	r.walk(b.Y)
}

// written returns the texts that stmt writes out and the command line holds:
// the arguments of echo and printf, heredoc bodies and here-strings.
func (r *reader) written(stmt *syntax.Stmt) []string {
	var texts []string
	syntax.Walk(stmt, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Stmt:
			for _, redir := range n.Redirs {
				if body := scriptWord(redir); body != nil {
					texts = append(texts, r.word(body))
				}
			}
		case *syntax.CallExpr:
			words := r.args(n)
			if len(words) == 0 || (path.Base(words[0]) != "echo" && path.Base(words[0]) != "printf") {
				break
			}
			words = words[1:]
			for len(words) > 0 && strings.HasPrefix(words[0], "-") {
				words = words[1:]
			}
			texts = append(texts, strings.ReplaceAll(strings.Join(words, " "), `\n`, "\n"))
		case *syntax.CmdSubst, *syntax.ProcSubst:
			return false
		}
		return true
	})
	return texts
}

// scriptWord returns the heredoc body or the here-string of redir, or nil.
func scriptWord(redir *syntax.Redirect) *syntax.Word {
	switch redir.Op {
	case syntax.Hdoc, syntax.DashHdoc:
		return redir.Hdoc
	case syntax.WordHdoc:
		return redir.Word
	}
	return nil
}

// stmt handles what the redirections of a statement feed into it: the script
// of a shell, and the source of the variables of a read.
func (r *reader) stmt(s *syntax.Stmt) {
	for _, redir := range s.Redirs {
		if body := scriptWord(redir); body != nil {
			text := r.word(body)
			if call, ok := s.Cmd.(*syntax.CallExpr); ok && r.readsScript(call) {
				r.read(text)
			}
			r.taintReads(s.Cmd, text)
		} else if redir.Op == syntax.RdrIn {
			r.taintReads(s.Cmd, r.word(redir.Word))
		}
	}
}

// readsScript reports whether call is a shell that takes its commands from
// its standard input.
func (r *reader) readsScript(call *syntax.CallExpr) bool {
	words := r.args(call)
	for len(words) > 0 {
		name := path.Base(words[0])
		if shells[name] {
			_, _, stdin := shellInput(words[1:])
			return stdin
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
				r.set(name, source)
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
		r.vars[name] = value[:min(len(value), maxValue)]
	} else {
		delete(r.vars, name)
	}
}

func substituted(s string) bool {
	return strings.Contains(s, "$(") || strings.Contains(s, "<(")
}

func (r *reader) args(call *syntax.CallExpr) []string {
	words := make([]string, len(call.Args))
	for i, w := range call.Args {
		words[i] = r.word(w)
	}
	return words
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
			b.WriteString(r.substitution(p, "$(", p.Stmts))
		case *syntax.ProcSubst:
			b.WriteString(r.substitution(p, "<(", p.Stmts))
		case *syntax.ArithmExp:
			b.WriteString("$((...))")
		case *syntax.ExtGlob:
			b.WriteString(p.Pattern.Value)
		}
	}
}

// substitution reads the commands of node, once, and returns the text that
// stands for it in a word. What its commands set stays inside it.
func (r *reader) substitution(node syntax.Node, open string, stmts []*syntax.Stmt) string {
	if text, ok := r.substitutions[node]; ok {
		return text
	}
	vars := r.vars
	r.vars = maps.Clone(vars)
	start := len(r.lines)
	for _, s := range stmts {
		r.walk(s)
	}
	r.vars = vars
	text := open + r.since(start) + ")"
	for i := start; i < len(r.lines); i++ {
		r.lines[i].nested = true
	}
	r.substitutions[node] = text
	return text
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

// command adds the lines of one command with the words.
func (r *reader) command(words []string) {
	if len(words) == 0 {
		return
	}
	name := path.Base(words[0])
	words = append([]string{name}, words[1:]...)
	r.add(oneLine(words))

	if inner := unwrap(name, words[1:]); len(inner) > 0 {
		start := len(r.lines)
		r.command(inner)
		if name == "xargs" {
			for _, l := range r.lines[start:] {
				if !l.nested && !strings.HasPrefix(l.text, "xargs ") {
					r.add("xargs " + l.text)
				}
			}
		}
		return
	}
	switch {
	case name == "eval":
		r.read(strings.Join(words[1:], " "))
	case name == "trap" && len(words) > 2:
		r.read(words[1])
	case shells[name]:
		if script, ok, _ := shellInput(words[1:]); ok {
			r.read(script)
		}
	}
}

// shellInput reads the arguments of a shell: command is the string of its -c
// option, when ok, and stdin is true when it takes its script from its
// standard input.
func shellInput(args []string) (command string, ok, stdin bool) {
	var c, s bool
	i := 0
options:
	for ; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--" || a == "-":
			i++
			break options
		case a == "--rcfile" || a == "--init-file":
			i++
		case strings.HasPrefix(a, "--"):
		case len(a) > 1 && (a[0] == '-' || a[0] == '+'):
			c = c || (a[0] == '-' && strings.Contains(a, "c"))
			s = s || (a[0] == '-' && strings.Contains(a, "s"))
			if last := a[len(a)-1]; last == 'o' || last == 'O' {
				i++
			}
		default:
			break options
		}
	}
	operands := args[min(i, len(args)):]
	if c {
		if len(operands) == 0 {
			return "", false, false
		}
		return operands[0], true, false
	}
	return "", false, s || len(operands) == 0
}

func oneLine(words []string) string {
	return strings.ReplaceAll(strings.Join(words, " "), "\n", " ")
}
