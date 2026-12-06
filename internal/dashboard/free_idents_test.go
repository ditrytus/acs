package dashboard

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNextModulesHaveNoFreeCalls checks that no module of the new page calls
// a name it neither imports nor declares. Such a call fails at
// load or at the first render that reaches it. The check tokenizes each
// module with a small JS lexer ([tokenizeJS]), collects the names the
// module imports or declares, and flags a call-position identifier that is
// neither declared nor a known global. It is a heuristic, not a parser: it
// can miss a mistake, but it must not refuse the style of this page.
func TestNextModulesHaveNoFreeCalls(t *testing.T) {
	const dir = "next"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q): %v", dir, err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("os.ReadFile(%q): %v", path, err)
		}
		checked++
		free := freeCalls(string(src))
		if len(free) > 0 {
			sort.Strings(free)
			t.Errorf("%s: called but never imported or declared: %s", path, strings.Join(free, ", "))
		}
	}
	if checked == 0 {
		t.Fatalf("no module found in %q", dir)
	}
}

// TestFreeCalls runs freeCalls on small modules: each row is a call it must
// refuse or a style of the page it must accept.
func TestFreeCalls(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"plain", "import { a } from './a.js';\nexport function draw(x) { return a(x) + sessionIsLive(x); }\n", []string{"sessionIsLive"}},
		{"every name declared", "import { a } from './a.js';\nconst b = (x) => x;\nexport function draw(x) { return a(b(x)) + Math.max(1, 2); }\n", nil},
		{"call in a template next to an object part", "import { html } from './h.js';\nconst v = html`<a ${x, missingFmt(x)}${{ color: x }} />`;\n", []string{"missingFmt"}},
		{"bare call of a method name", "const o = { refresh() { return 1; } };\nrefresh();\n", []string{"refresh"}},
		{"method parameter", "const o = { show(above) { return above(1); } };\n", nil},
		{"call in a catch block", "try { await g(); } catch (err) { reportMissing(err); }\n", []string{"g", "reportMissing"}},
		{"call in a .catch callback", "const p = Promise.resolve();\np.catch((err) => sayMissing(err.message));\n", []string{"sayMissing"}},
		{"catch parameter", "try { x.y(); } catch (err) { err.report(); }\n", nil},
		{"call in a class body", "class A { m() { return missing(1); } }\n", []string{"missing"}},
		{"spread call", "const f = (x) => x;\nf([...missing(1)]);\nf(...missing(2));\n", []string{"missing"}},
		{"comma declaration", "const a = 1, b = () => 0;\nb();\n", nil},
		{"call after a comment before a method", "const o = {\n  // note\n  show(a) { return a(1); },\n};\n", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := freeCalls(tt.src)
			sort.Strings(got)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("freeCalls = %v, want %v", got, tt.want)
			}
		})
	}
}

// jsGlobals lists the globals of the browser and of the language that a
// module can call with no import. The test treats them as declared.
var jsGlobals = map[string]bool{
	"document": true, "window": true, "console": true, "fetch": true,
	"URL": true, "URLSearchParams": true, "Math": true, "JSON": true,
	"Array": true, "Object": true, "Map": true, "Set": true, "WeakMap": true,
	"Promise": true, "Number": true, "String": true, "Boolean": true,
	"Date": true, "RegExp": true, "Error": true, "TypeError": true,
	"parseInt": true, "parseFloat": true, "isNaN": true, "isFinite": true,
	"setTimeout": true, "clearTimeout": true, "setInterval": true, "clearInterval": true,
	"requestAnimationFrame": true, "encodeURIComponent": true, "decodeURIComponent": true,
	"Symbol": true, "structuredClone": true, "MutationObserver": true,
	"ResizeObserver": true, "CustomEvent": true, "Event": true, "history": true,
	"location": true, "navigator": true, "localStorage": true, "sessionStorage": true,
	"Notification": true, "AbortController": true, "EventSource": true, "Node": true,
	"Element": true, "getSelection": true, "addEventListener": true,
	"getComputedStyle": true, "HTMLElement": true, "SVGElement": true,
	"DOMParser":      true,
	"XMLHttpRequest": true, "alert": true, "confirm": true, "prompt": true,
	"queueMicrotask": true, "globalThis": true, "self": true, "Infinity": true,
	"NaN": true, "Intl": true, "Reflect": true, "Proxy": true, "Function": true,
	"BigInt": true,
}

// jsKeywords are identifiers that can come before "(" without the code
// calling them: control-flow and declaration keywords, literals, and the
// modifiers of a method.
var jsKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "catch": true,
	"function": true, "return": true, "typeof": true, "new": true, "in": true,
	"of": true, "instanceof": true, "do": true, "else": true, "try": true,
	"finally": true, "with": true, "void": true, "yield": true, "await": true,
	"delete": true, "throw": true, "case": true, "import": true, "export": true,
	"extends": true, "super": true, "class": true, "const": true, "let": true,
	"var": true, "this": true, "null": true, "true": true, "false": true,
	"undefined": true, "arguments": true, "async": true, "static": true,
	"get": true, "set": true,
}

// keywordsBeforeRegex are the tokens after which a leading "/" starts a
// regular expression literal rather than division.
var keywordsBeforeRegex = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true,
}

// partStart and partEnd are the tokens around the tokens of a ${...} part of
// a template. They keep two parts in a row apart, so that a call in one
// part is not read as the head of a method that the next part begins, and
// they count as brackets, so that a "," inside a part ends no declaration.
const (
	partStart = "${"
	partEnd   = "${}"
)

type jsTokKind int

const (
	tokIdent jsTokKind = iota
	tokPunct
	tokString
	tokTemplate
	tokRegex
	tokComment
	tokNumber
)

type jsTok struct {
	kind jsTokKind
	text string
}

func isIdentStart(b byte) bool {
	return b == '_' || b == '$' || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b >= 0x80
}

func isIdentPart(b byte) bool {
	return isIdentStart(b) || (b >= '0' && b <= '9')
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// tokenizeJS turns JS source into a token stream good enough to tell a
// call-position identifier from a member access, a keyword or a literal.
// It handles strings, block/line comments, template literals (recursing
// into each ${...} for the real tokens inside it) and regex literals, but
// it is not a JS parser: scope is not tracked, so declarations are gathered per file,
// not per block.
func tokenizeJS(src string) []jsTok {
	var toks []jsTok
	var last jsTok
	haveLast := false
	n := len(src)
	i := 0

	push := func(kind jsTokKind, text string) {
		t := jsTok{kind: kind, text: text}
		toks = append(toks, t)
		if kind != tokComment {
			last, haveLast = t, true
		}
	}

	for i < n {
		c := src[i]

		if c == '/' && i+1 < n && src[i+1] == '/' {
			j := i + 2
			for j < n && src[j] != '\n' {
				j++
			}
			push(tokComment, src[i:j])
			i = j
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			j := i + 2
			for j+1 < n && !(src[j] == '*' && src[j+1] == '/') {
				j++
			}
			j += 2
			if j > n {
				j = n
			}
			push(tokComment, src[i:j])
			i = j
			continue
		}
		if c == '"' || c == '\'' {
			j := i + 1
			for j < n && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			j++
			if j > n {
				j = n
			}
			push(tokString, src[i:j])
			i = j
			continue
		}
		if c == '`' {
			j := i + 1
			for j < n {
				if src[j] == '\\' {
					j += 2
					continue
				}
				if src[j] == '`' {
					j++
					break
				}
				if src[j] == '$' && j+1 < n && src[j+1] == '{' {
					depth := 1
					k := j + 2
					start := k
					for k < n && depth > 0 {
						switch src[k] {
						case '{':
							depth++
						case '}':
							depth--
						}
						if depth == 0 {
							break
						}
						k++
					}
					inner := tokenizeJS(src[start:k])
					toks = append(toks, jsTok{kind: tokPunct, text: partStart})
					toks = append(toks, inner...)
					toks = append(toks, jsTok{kind: tokPunct, text: partEnd})
					if len(inner) > 0 {
						last, haveLast = inner[len(inner)-1], true
					}
					j = k + 1
					continue
				}
				j++
			}
			push(tokTemplate, "")
			i = j
			continue
		}
		if c == '/' {
			prevOK := !haveLast ||
				(last.kind == tokPunct && last.text != ")" && last.text != "]") ||
				(last.kind == tokIdent && keywordsBeforeRegex[last.text])
			if prevOK {
				j := i + 1
				inClass := false
				ok := true
				for j < n {
					if src[j] == '\\' {
						j += 2
						continue
					}
					if src[j] == '[' {
						inClass = true
					} else if src[j] == ']' {
						inClass = false
					} else if src[j] == '/' && !inClass {
						break
					} else if src[j] == '\n' {
						ok = false
						break
					}
					j++
				}
				if ok && j < n {
					j++
					for j < n && src[j] >= 'a' && src[j] <= 'z' {
						j++
					}
					push(tokRegex, src[i:j])
					i = j
					continue
				}
			}
		}
		if isIdentStart(c) {
			j := i + 1
			for j < n && isIdentPart(src[j]) {
				j++
			}
			push(tokIdent, src[i:j])
			i = j
			continue
		}
		if isDigit(c) {
			j := i + 1
			for j < n && (isIdentPart(src[j]) || src[j] == '.') {
				j++
			}
			push(tokNumber, src[i:j])
			i = j
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '=' && i+1 < n && src[i+1] == '>' {
			push(tokPunct, "=>")
			i += 2
			continue
		}
		if c == '.' && strings.HasPrefix(src[i:], "...") {
			push(tokPunct, "...")
			i += 3
			continue
		}
		push(tokPunct, string(c))
		i++
	}
	return toks
}

// declKeywords introduce a list of names that this heuristic collects:
// every identifier up to the first "=" at bracket depth 0, then, after
// each "," at depth 0, the next list, up to ";". This also covers
// destructuring. "function", "catch" and "class" are handled apart.
var declKeywords = map[string]bool{
	"const": true, "let": true, "var": true,
}

// declaredNames returns every name that tokens import, declare, or bind as
// a function or arrow parameter, so freeCalls can tell a real free
// identifier from a name this file only ever calls after defining it.
func declaredNames(toks []jsTok) map[string]bool {
	declared := map[string]bool{}

	skip := map[string]bool{"as": true, "of": true, "in": true}

	for idx, t := range toks {
		if t.kind != tokIdent {
			continue
		}
		switch {
		case t.text == "import":
			// import NAME , { A, B as C } from "..."
			// import * as NS from "..."
			j := idx + 1
			for j < len(toks) {
				tk := toks[j]
				if tk.kind == tokIdent && tk.text == "from" {
					break
				}
				if tk.kind == tokPunct && tk.text == ";" {
					break
				}
				if tk.kind == tokIdent && !skip[tk.text] {
					declared[tk.text] = true
				}
				j++
			}

		case t.text == "function":
			j := idx + 1
			for j < len(toks) && toks[j].kind == tokPunct && toks[j].text == "*" {
				j++
			}
			if j < len(toks) && toks[j].kind == tokIdent {
				declared[toks[j].text] = true
				j++
			}
			if j < len(toks) && toks[j].kind == tokPunct && toks[j].text == "(" {
				depth := 0
				for j < len(toks) {
					tk := toks[j]
					if tk.kind == tokPunct && tk.text == "(" {
						depth++
					} else if tk.kind == tokPunct && tk.text == ")" {
						depth--
						if depth == 0 {
							break
						}
					} else if tk.kind == tokIdent {
						declared[tk.text] = true
					}
					j++
				}
			}

		case t.text == "catch" && !afterDot(toks, idx):
			// catch (NAME) or catch ({ A, B })
			if idx+1 < len(toks) && toks[idx+1].kind == tokPunct && toks[idx+1].text == "(" {
				for _, name := range parenNames(toks, idx+1) {
					declared[name] = true
				}
			}

		case t.text == "class" && !afterDot(toks, idx):
			if idx+1 < len(toks) && toks[idx+1].kind == tokIdent && toks[idx+1].text != "extends" {
				declared[toks[idx+1].text] = true
			}

		case declKeywords[t.text] && !afterDot(toks, idx):
			depth := 0
			inInit := false
			j := idx + 1
		decl:
			for j < len(toks) {
				tk := toks[j]
				if inInit && tk.kind == tokIdent && (declKeywords[tk.text] || tk.text == "function" || tk.text == "return") {
					break decl
				}
				if tk.kind == tokPunct {
					switch {
					case tk.text == "{" || tk.text == "[" || tk.text == "(" || tk.text == partStart:
						depth++
					case tk.text == "}" || tk.text == "]" || tk.text == ")" || tk.text == partEnd:
						if depth == 0 {
							break decl
						}
						depth--
					case tk.text == ";" && depth == 0:
						break decl
					case tk.text == "=" && depth == 0:
						inInit = true
					case tk.text == "," && depth == 0:
						inInit = false
					}
				}
				if !inInit && tk.kind == tokIdent && !skip[tk.text] {
					declared[tk.text] = true
				}
				j++
			}
		}
	}

	// The parameters of a method written as NAME(params) { ... }.
	_, params := methodDefs(toks)
	for _, name := range params {
		declared[name] = true
	}

	// Arrow function parameters: "(" ... ")" "=>" or IDENT "=>".
	for idx, t := range toks {
		if !(t.kind == tokPunct && t.text == "=>") {
			continue
		}
		k := idx - 1
		if k < 0 {
			continue
		}
		if toks[k].kind == tokPunct && toks[k].text == ")" {
			depth := 0
			for k >= 0 {
				tk := toks[k]
				if tk.kind == tokPunct && tk.text == ")" {
					depth++
				} else if tk.kind == tokPunct && tk.text == "(" {
					depth--
					if depth == 0 {
						break
					}
				} else if tk.kind == tokIdent {
					declared[tk.text] = true
				}
				k--
			}
		} else if toks[k].kind == tokIdent {
			declared[toks[k].text] = true
		}
	}

	return declared
}

// afterDot reports whether the token at idx is a member of an object, as
// in ".catch(", and not a keyword.
func afterDot(toks []jsTok, idx int) bool {
	return idx > 0 && toks[idx-1].kind == tokPunct && toks[idx-1].text == "."
}

// parenNames returns the identifiers between the "(" at open and its
// matching ")".
func parenNames(toks []jsTok, open int) []string {
	var names []string
	depth := 0
	for k := open; k < len(toks); k++ {
		tk := toks[k]
		switch {
		case tk.kind == tokPunct && tk.text == "(":
			depth++
		case tk.kind == tokPunct && tk.text == ")":
			depth--
			if depth == 0 {
				return names
			}
		case tk.kind == tokIdent:
			names = append(names, tk.text)
		}
	}
	return names
}

// methodDefs finds each method written as NAME(params) { ... } in an
// object literal or a class body. It returns the index of each NAME, which
// is a definition and not a call, and the names of the parameters. NAME
// itself is not declared: a bare call of it stays a free call.
func methodDefs(toks []jsTok) (map[int]bool, []string) {
	defs := map[int]bool{}
	var params []string
	opens := map[string]bool{"{": true, ",": true, "}": true, ";": true}
	for idx, t := range toks {
		if t.kind != tokIdent || jsKeywords[t.text] || idx == 0 || idx+1 >= len(toks) {
			continue
		}
		if !(toks[idx+1].kind == tokPunct && toks[idx+1].text == "(") {
			continue
		}
		prev := idx - 1
		for prev > 0 && toks[prev].kind == tokIdent && jsKeywords[toks[prev].text] {
			prev--
		}
		if !(toks[prev].kind == tokPunct && opens[toks[prev].text]) {
			continue
		}
		names := parenNames(toks, idx+1)
		end := idx + 1
		for depth := 0; end < len(toks); end++ {
			if toks[end].kind == tokPunct && toks[end].text == "(" {
				depth++
			} else if toks[end].kind == tokPunct && toks[end].text == ")" {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if end+1 < len(toks) && toks[end+1].kind == tokPunct && toks[end+1].text == "{" {
			defs[idx] = true
			params = append(params, names...)
		}
	}
	return defs, params
}

// freeCalls returns, in call position (NAME immediately followed by "("
// and not preceded by "."), every identifier that src's own tokens never
// import or declare and that is not a known global — see [jsGlobals] and
// [declaredNames].
func freeCalls(src string) []string {
	var toks []jsTok
	for _, t := range tokenizeJS(src) {
		if t.kind != tokComment {
			toks = append(toks, t)
		}
	}
	declared := declaredNames(toks)
	defs, _ := methodDefs(toks)

	seen := map[string]bool{}
	var free []string
	for idx, t := range toks {
		if t.kind != tokIdent || jsKeywords[t.text] {
			continue
		}
		if idx+1 >= len(toks) || !(toks[idx+1].kind == tokPunct && toks[idx+1].text == "(") {
			continue
		}
		if afterDot(toks, idx) || defs[idx] {
			continue
		}
		if declared[t.text] || jsGlobals[t.text] {
			continue
		}
		if !seen[t.text] {
			seen[t.text] = true
			free = append(free, t.text)
		}
	}
	return free
}
