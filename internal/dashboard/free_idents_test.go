package dashboard

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNextModulesHaveNoFreeCalls checks that no module of the new page calls
// a name it neither imports nor declares. Such a call stops the page at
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

// TestFreeCallsRefusesAnUndeclaredName shows that the check works: a module
// that calls a name it never imported is refused, and one that imports or
// declares every name it calls is not.
func TestFreeCallsRefusesAnUndeclaredName(t *testing.T) {
	bad := "import { a } from './a.js';\nexport function draw(x) {\n  return a(x) + sessionIsLive(x);\n}\n"
	if got := freeCalls(bad); len(got) != 1 || got[0] != "sessionIsLive" {
		t.Errorf("freeCalls(bad) = %v, want [sessionIsLive]", got)
	}
	good := "import { a } from './a.js';\nconst b = (x) => x;\nexport function draw(x) {\n  return a(b(x)) + Math.max(1, 2);\n}\n"
	if got := freeCalls(good); len(got) != 0 {
		t.Errorf("freeCalls(good) = %v, want none", got)
	}
}

// jsGlobals lists the browser and JS builtins the modules of the page call
// without importing: any name here is assumed to come from the runtime,
// not from a missing import.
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
	"Element": true, "getSelection": true, "addEventListener": true, "getComputedStyle": true, "HTMLElement": true, "SVGElement": true, "DOMParser": true,
	"XMLHttpRequest": true, "alert": true, "confirm": true, "prompt": true,
	"queueMicrotask": true, "globalThis": true, "self": true, "Infinity": true,
	"NaN": true, "Intl": true, "Reflect": true, "Proxy": true, "Function": true,
	"BigInt": true,
}

// jsKeywords are identifiers that can precede "(" syntactically without
// being a call: control-flow and declaration keywords, plus reserved
// words that are never a name to import or declare.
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
// regular expression literal rather than division, in a module this small.
var keywordsBeforeRegex = map[string]bool{
	"return": true, "typeof": true, "instanceof": true, "in": true, "of": true,
	"new": true, "delete": true, "void": true, "throw": true, "case": true,
	"do": true, "else": true, "yield": true, "await": true,
}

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
// into each ${...} for the real tokens inside it) and the two regex
// literals this package's static modules actually use, but it is not a
// JS parser: scope is not tracked, so declarations are gathered per file,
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
					toks = append(toks, inner...)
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
		push(tokPunct, string(c))
		i++
	}
	return toks
}

// declKeywords introduce a name binding for this heuristic: "function"
// takes its name (and its parameters, handled separately); the rest take
// every identifier up to the first "=" or terminator at bracket depth 0,
// which also covers destructuring.
var declKeywords = map[string]bool{
	"function": true, "const": true, "let": true, "var": true, "catch": true, "class": true,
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

		case declKeywords[t.text] && t.text != "function":
			depth := 0
			j := idx + 1
		decl:
			for j < len(toks) {
				tk := toks[j]
				if tk.kind == tokPunct {
					switch {
					case tk.text == "{" || tk.text == "[" || tk.text == "(":
						depth++
					case tk.text == "}" || tk.text == "]" || tk.text == ")":
						if depth == 0 {
							break decl
						}
						depth--
					case (tk.text == "=" || tk.text == ";") && depth == 0:
						break decl
					}
				}
				if tk.kind == tokIdent && !skip[tk.text] {
					declared[tk.text] = true
				}
				j++
			}
		}
	}

	// Method shorthand: NAME "(" params ")" "{" declares NAME and its
	// parameters. A call is never followed by "{", so this cannot hide one.
	for idx, t := range toks {
		if t.kind != tokIdent || jsKeywords[t.text] || idx+1 >= len(toks) {
			continue
		}
		if !(toks[idx+1].kind == tokPunct && toks[idx+1].text == "(") {
			continue
		}
		depth := 0
		k := idx + 1
		var params []string
		for ; k < len(toks); k++ {
			tk := toks[k]
			if tk.kind == tokPunct && tk.text == "(" {
				depth++
			} else if tk.kind == tokPunct && tk.text == ")" {
				depth--
				if depth == 0 {
					break
				}
			} else if tk.kind == tokIdent {
				params = append(params, tk.text)
			}
		}
		if k+1 < len(toks) && toks[k+1].kind == tokPunct && toks[k+1].text == "{" {
			declared[t.text] = true
			for _, p := range params {
				declared[p] = true
			}
		}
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

// freeCalls returns, in call position (NAME immediately followed by "("
// and not preceded by "."), every identifier that src's own tokens never
// import or declare and that is not a known global — see [jsGlobals] and
// [declaredNames].
func freeCalls(src string) []string {
	toks := tokenizeJS(src)
	declared := declaredNames(toks)

	seen := map[string]bool{}
	var free []string
	for idx, t := range toks {
		if t.kind != tokIdent || jsKeywords[t.text] {
			continue
		}
		if idx+1 >= len(toks) || !(toks[idx+1].kind == tokPunct && toks[idx+1].text == "(") {
			continue
		}
		if idx > 0 && toks[idx-1].kind == tokPunct && toks[idx-1].text == "." {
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
