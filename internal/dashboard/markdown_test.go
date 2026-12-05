package dashboard

import (
	"encoding/json"
	"html"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestRenderMarkdownBasics(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"paragraph", "hello world", "<p>hello world</p>\n"},
		{
			"two paragraphs",
			"first\n\nsecond",
			"<p>first</p>\n<p>second</p>\n",
		},
		{
			"a single newline is a line break",
			"line one\nline two",
			"<p>line one<br>\nline two</p>\n",
		},
		{"heading", "# Title", "<h1>Title</h1>\n"},
		{"heading level 3", "### Sub", "<h3>Sub</h3>\n"},
		{"bullet list", "- one\n- two", "<ul>\n<li>one</li>\n<li>two</li>\n</ul>\n"},
		{"star bullets", "* one\n* two", "<ul>\n<li>one</li>\n<li>two</li>\n</ul>\n"},
		{"numbered list", "1. one\n2. two", "<ol>\n<li>one</li>\n<li>two</li>\n</ol>\n"},
		{"bold", "**bold**", "<p><strong>bold</strong></p>\n"},
		{"italic", "*italic*", "<p><em>italic</em></p>\n"},
		{"inline code", "`code`", "<p><code>code</code></p>\n"},
		{
			"fenced code block",
			"```\nfmt.Println(1)\n```",
			"<pre><code>fmt.Println(1)</code></pre>\n",
		},
		{"unmatched star is literal", "a * b", "<p>a * b</p>\n"},
		{"unmatched backtick is literal", "a ` b", "<p>a ` b</p>\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := renderMarkdown(c.src, linker{})
			if got != c.want {
				t.Errorf("renderMarkdown(%q) = %q, want %q", c.src, got, c.want)
			}
		})
	}
}

// TestRenderMarkdownNeverPassesHTMLThrough is the acceptance test of
// ACS-74's own requirement 3: Markdown in a task body cannot inject HTML or
// script into the page. Each case tries a different way to smuggle a live
// tag or an event handler past the renderer; none of them may appear
// unescaped in the output, whatever markdown construct wraps them.
func TestRenderMarkdownNeverPassesHTMLThrough(t *testing.T) {
	dangerous := []string{
		`<script>alert(1)</script>`,
		`<img src=x onerror=alert(1)>`,
		`<a href="javascript:alert(1)">click</a>`,
		`<svg onload=alert(1)>`,
		`<STYLE>*{background:url("javascript:alert(1)")}</STYLE>`,
		`"><script>alert(1)</script>`,
		`'><script>alert(1)</script>`,
	}
	wrap := []func(string) string{
		func(s string) string { return s },
		func(s string) string { return "# " + s },
		func(s string) string { return "- " + s },
		func(s string) string { return "1. " + s },
		func(s string) string { return "**" + s + "**" },
		func(s string) string { return "*" + s + "*" },
		func(s string) string { return "`" + s + "`" },
		func(s string) string { return "```\n" + s + "\n```" },
	}
	// reLiveTag matches a real "<" byte (not an escaped "&lt;") opening one
	// of the tag names that could run script or load a resource. The
	// renderer only ever emits its own fixed, safe tag set as literal "<",
	// never one of these names, so a match here would mean a byte of the
	// payload reached the page as markup instead of as escaped text.
	reLiveTag := regexp.MustCompile(`(?i)<\s*(script|img|svg|style|iframe|object|embed|a)\b`)
	for _, payload := range dangerous {
		for _, w := range wrap {
			src := w(payload)
			got := renderMarkdown(src, linker{})
			if reLiveTag.MatchString(got) {
				t.Errorf("renderMarkdown(%q) let raw HTML through: %q", src, got)
			}
		}
	}
}

func TestHumanHeaderAndRest(t *testing.T) {
	body := "For the human\n- one\n- two\n\nGoal\nsomething else\n"
	header, rest := humanHeaderAndRest(body)
	wantHeader := "For the human\n- one\n- two"
	if header != wantHeader {
		t.Errorf("header = %q, want %q", header, wantHeader)
	}
	wantRest := "\nGoal\nsomething else\n"
	if rest != wantRest {
		t.Errorf("rest = %q, want %q", rest, wantRest)
	}
}

func TestHumanHeaderAndRestWithNoHeader(t *testing.T) {
	body := "Just a plain body.\n\nMore text."
	header, rest := humanHeaderAndRest(body)
	if header != "" {
		t.Errorf("header = %q, want empty", header)
	}
	if rest != body {
		t.Errorf("rest = %q, want the body unchanged", rest)
	}
}

func TestHumanHeaderAndRestForms(t *testing.T) {
	cases := []struct{ name, body, header, rest string }{
		{
			"a heading takes its section, with what is under it",
			"## For the human\n\nOne.\n\n### More\n\nTwo.\n\n## What to do\n\nThree.",
			"## For the human\n\nOne.\n\n### More\n\nTwo.\n",
			"## What to do\n\nThree.",
		},
		{
			"a heading in a code block does not end the section",
			"# For the human\n```sh\n# a comment\n```\n# Next",
			"# For the human\n```sh\n# a comment\n```",
			"# Next",
		},
		{"a section with nothing after it", "## For the human\nOne.", "## For the human\nOne.", ""},
		{"a blank line after the line", "For the human\n\nOne.\n\nTwo.", "For the human\n\nOne.", "\nTwo."},
		{"a heading right after the line", "For the human\n\n## Next", "For the human", "\n## Next"},
		{"another heading", "## For the humans\nOne.", "", "## For the humans\nOne."},
	}
	for _, c := range cases {
		header, rest := humanHeaderAndRest(c.body)
		if header != c.header || rest != c.rest {
			t.Errorf("%s: got header %q, rest %q; want %q, %q", c.name, header, rest, c.header, c.rest)
		}
	}
}

// TestLinkify is ACS-106's own acceptance criterion 1: every kind of link
// [linkify] must find, and the two ways it must leave text alone — a
// scheme it does not link, and an ID that is not one of the board's own
// tasks.
func TestLinkify(t *testing.T) {
	acsOne := linker{prefix: "ACS", taskEmoji: func(id string) (string, bool) {
		if id == "ACS-1" {
			return "🐶", true
		}
		return "", false
	}}
	cases := []struct {
		name, src, want string
		l               linker
	}{
		{
			"bare URL", "see http://example.com now",
			`see <a href="http://example.com" target="_blank" rel="noopener noreferrer">http://example.com</a> now`,
			linker{},
		},
		{
			"markdown link", "see [docs](http://example.com) now",
			`see <a href="http://example.com" target="_blank" rel="noopener noreferrer">docs</a> now`,
			linker{},
		},
		{
			"a trailing period is not part of the URL", "see http://example.com.",
			`see <a href="http://example.com" target="_blank" rel="noopener noreferrer">http://example.com</a>.`,
			linker{},
		},
		{
			"a URL inside parentheses", "(http://example.com)",
			`(<a href="http://example.com" target="_blank" rel="noopener noreferrer">http://example.com</a>)`,
			linker{},
		},
		{
			"an https URL with a query string", "https://example.com/search?q=a&b=2",
			`<a href="https://example.com/search?q=a&amp;b=2" target="_blank" rel="noopener noreferrer">https://example.com/search?q=a&amp;b=2</a>`,
			linker{},
		},
		{
			"a javascript: URL stays text", "javascript:alert(1)",
			"javascript:alert(1)",
			linker{},
		},
		{
			"HTML in the text is escaped", "<b>hi</b>",
			"&lt;b&gt;hi&lt;/b&gt;",
			linker{},
		},
		{
			"a task ID that exists", "see ACS-1 now",
			`see <a href="#task=ACS-1" class="task-link">🐶 ACS-1</a> now`,
			acsOne,
		},
		{
			"a task ID that does not exist", "see ACS-2 now",
			"see ACS-2 now",
			acsOne,
		},
		{
			"a task ID glued to other characters is not a task ID", "xACS-1y",
			"xACS-1y",
			acsOne,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := linkify(c.src, c.l); got != c.want {
				t.Errorf("linkify(%q) = %q, want %q", c.src, got, c.want)
			}
		})
	}
}

// TestLinkifyLinksOnlyATaskIDThatStandsAlone checks that an ID joined to its
// neighbour, as in a session name or a path, stays text, and that ids joined to
// each other by a slash link each on its own.
func TestLinkifyLinksOnlyATaskIDThatStandsAlone(t *testing.T) {
	l := linker{prefix: "E", taskEmoji: func(id string) (string, bool) {
		return "🐶", id == "E-1" || id == "E-2" || id == "E-3"
	}}
	link := func(id string) string {
		return `<a href="#task=` + id + `" class="task-link">🐶 ` + id + `</a>`
	}
	cases := []struct {
		src    string
		linked bool
	}{
		{"E-2", true},
		{"on E-2: done", true},
		{"see (E-2) now", true},
		{"**E-2**", true},
		{`"E-2" moved`, true},
		{"“E-2” moved", true},
		{"after E-2.", true},
		{"E-2. Then more", true},
		{"E-2...", true},
		{"E-2/E-3", true},
		{"E-1/E-2/E-3", true},
		{"(E-2/E-3).", true},
		{"E-2/E-999", true},
		{"/tmp/E-2/E-3", false},
		{"E-2/E-3/notes", false},
		{"E-2/E-3.md", false},
		{"E-2/E-3-developer", false},
		{"fx-E-2/E-3", false},
		{"E-2//E-3", false},
		{"acs-fx-E-2-developer", false},
		{"/tmp/x/E-2", false},
		{"E-2/notes", false},
		{"read E-2.md", false},
		{"E-2_old", false},
		{"x_E-2", false},
		{"x.E-2", false},
		{"~E-2", false},
		{"E-2-developer", false},
		{"fx-E-2", false},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			want := html.EscapeString(c.src)
			if c.linked {
				want = strings.NewReplacer("E-1", link("E-1"), "E-2", link("E-2"), "E-3", link("E-3")).Replace(want)
			}
			if got := linkify(c.src, l); got != want {
				t.Errorf("linkify(%q) = %q, want %q", c.src, got, want)
			}
		})
	}
}

// TestRenderMarkdownLinkifiesBody checks that a task's own body — not just
// the plain-text fields [linkify] renders alone — also gets a link for a
// bare URL and for a task ID, alongside the Markdown [renderMarkdown]
// already renders (ACS-106).
func TestRenderMarkdownLinkifiesBody(t *testing.T) {
	l := linker{prefix: "ACS", taskEmoji: func(id string) (string, bool) {
		if id == "ACS-1" {
			return "🐶", true
		}
		return "", false
	}}
	src := "See **ACS-1** at http://example.com for the design."
	want := `<p>See <strong><a href="#task=ACS-1" class="task-link">🐶 ACS-1</a></strong> at ` +
		`<a href="http://example.com" target="_blank" rel="noopener noreferrer">http://example.com</a> for the design.</p>` + "\n"
	if got := renderMarkdown(src, l); got != want {
		t.Errorf("renderMarkdown(%q) = %q, want %q", src, got, want)
	}
}

// TestHandleTaskDetailBodyHTMLNeverPassesRawHTML is the handler-level half
// of ACS-74's acceptance criterion 3: a task's own body, exactly as a human
// or an agent could write it with `acs edit --body` or in `acs create`,
// must reach `GET /api/tasks/{id}` as safe HTML, with no live tag a browser
// would run — not just [renderMarkdown] in isolation, but the whole path
// from a task's stored body to the two fields the page's task tab actually
// injects as HTML. (The response's own "body" field still carries the raw
// text, unescaped, exactly as `acs show -o json` always has — that is a
// JSON string value, never rendered as markup, and is not this test's
// concern.)
func TestHandleTaskDetailBodyHTMLNeverPassesRawHTML(t *testing.T) {
	s, _ := newFixtureServer(t)
	task, err := s.hub.project().CreateTask(board.Actor{Name: "human"}, board.NewTask{
		Type:  "feature",
		Title: "malicious body",
		Body: "For the human\n<script>alert(document.cookie)</script>\n\n" +
			"<img src=x onerror=alert(1)>\n\n" +
			`<a href="javascript:alert(1)">click</a>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	status, body := get(t, s, "/api/tasks/"+task.ID)
	if status != 200 {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	var v struct {
		BodyHumanHTML string `json:"body_human_html"`
		BodyHTML      string `json:"body_html"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	reLiveTag := regexp.MustCompile(`(?i)<\s*(script|img|svg|style|iframe|object|embed|a)\b`)
	for name, html := range map[string]string{"body_human_html": v.BodyHumanHTML, "body_html": v.BodyHTML} {
		if reLiveTag.MatchString(html) {
			t.Errorf("%s let a live tag through: %s", name, html)
		}
	}
	if !strings.Contains(v.BodyHumanHTML, "alert(document.cookie)") {
		t.Error("the escaped payload text itself should still be visible, just inert")
	}
}

func TestRenderMarkdownOfAgentNotes(t *testing.T) {
	l := linker{}
	got := renderMarkdown("**Options:**\nfirst line\nsecond line\n- a\n- b\n1. x\n2. y\n> quoted\n```\nacs move X <y>\n```", l)
	for _, want := range []string{
		"<p><strong>Options:</strong><br>\nfirst line<br>\nsecond line</p>",
		"<ul>", "<ol>",
		"<blockquote>\n<p>quoted</p>\n</blockquote>",
		"<pre><code>acs move X &lt;y&gt;</code></pre>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("renderMarkdown = %q, want it to contain %q", got, want)
		}
	}
}

func TestRenderMarkdownClosesAFenceThatIsCut(t *testing.T) {
	got := renderMarkdown("run this:\n```\nacs move ACS-1 rev", linker{})
	if want := "<pre><code>acs move ACS-1 rev</code></pre>"; !strings.Contains(got, want) {
		t.Errorf("renderMarkdown = %q, want it to contain %q", got, want)
	}
}

func TestRenderMarkdownEscapesRawHTMLInANote(t *testing.T) {
	got := renderMarkdown("<script>alert(1)</script>\n> <img src=x onerror=y>", linker{})
	if strings.Contains(got, "<script") || strings.Contains(got, "<img") {
		t.Errorf("renderMarkdown = %q, raw HTML passed through", got)
	}
}

func TestRenderMarkdownOfGitHubForms(t *testing.T) {
	const blank = `target="_blank" rel="noopener noreferrer"`
	cases := []struct{ name, src, want string }{
		{
			"table", "| a | b |\n| --- | --- |\n| 1 | 2 |",
			"<table>\n<thead>\n<tr>\n<th>a</th>\n<th>b</th>\n</tr>\n</thead>\n<tbody>\n<tr>\n<td>1</td>\n<td>2</td>\n</tr>\n</tbody>\n</table>\n",
		},
		{"nested list", "- a\n  - b", "<ul>\n<li>a\n<ul>\n<li>b</li>\n</ul>\n</li>\n</ul>\n"},
		{
			"task list", "- [x] a\n- [ ] b",
			"<ul>\n<li><input checked=\"\" disabled=\"\" type=\"checkbox\"> a</li>\n<li><input disabled=\"\" type=\"checkbox\"> b</li>\n</ul>\n",
		},
		{"strikethrough", "~~gone~~", "<p><del>gone</del></p>\n"},
		{"one tilde is text", "'~' or '~/'", "<p>'~' or '~/'</p>\n"},
		{"a list that does not start at one", "3. c", "<ol start=\"3\">\n<li>c</li>\n</ol>\n"},
		{
			"a URL of a host with no domain", "at http://localhost:8080/x.",
			`<p>at <a href="http://localhost:8080/x" ` + blank + `>http://localhost:8080/x</a>.</p>` + "\n",
		},
		{
			"a mail link", "[write](mailto:a@example.com)",
			`<p><a href="mailto:a@example.com" ` + blank + `>write</a></p>` + "\n",
		},
		{"a link to a script", "[x](javascript:alert(1))", "<p>[x](javascript:alert(1))</p>\n"},
		{"a link to a script behind an entity", "[x](javascript&colon;alert(1))", "<p>[x](javascript&amp;colon;alert(1))</p>\n"},
		{"a relative link", `[page](../a.md "T")`, "<p>[page](../a.md &quot;T&quot;)</p>\n"},
		{"an autolink of another scheme", "<data:text/html,x>", "<p>&lt;data:text/html,x&gt;</p>\n"},
		{
			"an image is a link", "![shot](https://example.com/a.png)",
			`<p><a href="https://example.com/a.png" ` + blank + `>shot</a></p>` + "\n",
		},
		{
			"an image in a link", "[![shot](https://example.com/a.png)](https://example.com)",
			`<p><a href="https://example.com" ` + blank + `>shot</a></p>` + "\n",
		},
		{"an image of data", "![x](data:image/png;base64,AA)", "<p>![x](data:image/png;base64,AA)</p>\n"},
		{
			"an image of another target", "![x](javascript:a)",
			"<p>![x](javascript:a)</p>\n",
		},
		{"an image of another target with no label", "![](javascript:a)", "<p>![](javascript:a)</p>\n"},
		{"a link whose target is in brackets", `[t](<foo bar> 'a"b')`, "<p>[t](foo bar &quot;a&quot;b&quot;)</p>\n"},
		{
			"a www address", "www.example.com",
			`<p><a href="http://www.example.com" ` + blank + `>www.example.com</a></p>` + "\n",
		},
		{
			"a mail address", "a@example.com",
			`<p><a href="mailto:a@example.com" ` + blank + `>a@example.com</a></p>` + "\n",
		},
		{
			"a URL of a host in brackets is not cut short", "http://[::1]:8080/x",
			"<p>http://[::1]:8080/x</p>\n",
		},
		{"a line like a link definition stays", "[note]: failed", "<p>[note]: failed</p>\n"},
		{"a code block with a language", "```sh\nls\n\n```", "<pre><code>ls\n</code></pre>\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := renderMarkdown(c.src, linker{}); got != c.want {
				t.Errorf("renderMarkdown(%q) = %q, want %q", c.src, got, c.want)
			}
		})
	}
}

func TestRenderMarkdownLinksTaskIDs(t *testing.T) {
	l := linker{prefix: "E", taskEmoji: func(id string) (string, bool) { return "🐶", id == "E-1" || id == "E-2" }}
	cases := []struct {
		src   string
		links int
	}{
		{"E-2", 1},
		{"see (E-2) now", 1},
		{"E-1/E-2.", 2},
		{"**E-2** and ~~E-1~~", 2},
		{"_E-2_ and x**E-1**", 2},
		{"- [ ] E-2\n\n| E-1 |\n| --- |\n| E-2 |", 3},
		{"`E-2`", 0},
		{"```\nE-2\n```", 0},
		{"[see E-2](https://example.com)", 0},
		{"https://example.com/E-2", 0},
		{"/tmp/E-2 and E-2_old and x_E-2 and E-2.md and ~E-2", 0},
		{"E-2*x*", 1},
	}
	for _, c := range cases {
		got := renderMarkdown(c.src, l)
		if n := strings.Count(got, `class="task-link"`); n != c.links {
			t.Errorf("renderMarkdown(%q) = %q: %d task links, want %d", c.src, got, n, c.links)
		}
	}
}

func TestRenderInlineKeepsTheStartOfALine(t *testing.T) {
	cases := []struct{ src, want string }{
		{"1. ship **it**?", "1. ship <strong>it</strong>?"},
		{"- or not", "- or not"},
		{"| a |", "| a |"},
		{"<b>", "&lt;b&gt;"},
		{"", ""},
	}
	for _, c := range cases {
		if got := renderInline(c.src, linker{}); got != c.want {
			t.Errorf("renderInline(%q) = %q, want %q", c.src, got, c.want)
		}
	}
}

func TestSummaryHTMLKeepsAPlainBlockWithQuotesInTheLine(t *testing.T) {
	const block = `it's "done", see https://example.com`
	line, blockHTML := summaryHTML("noted: "+block, block, linker{})
	if blockHTML != "" || !strings.HasPrefix(line, "noted: ") {
		t.Errorf("summaryHTML = %q, %q; want the whole summary in the line and no block", line, blockHTML)
	}
}

// A pass that copies the rest of the text at each task ID allocates gigabytes
// here. The test does not run in parallel, as it reads a count of the process.
func TestRenderMarkdownOfManyTaskIDsDoesNotCopyTheRestEachTime(t *testing.T) {
	l := linker{prefix: "E", taskEmoji: func(string) (string, bool) { return "", false }}
	src := strings.Repeat("E-1 ", 25_000)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	renderMarkdown(src, l)
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > 200<<20 {
		t.Errorf("renderMarkdown of %d bytes allocated %d bytes", len(src), got)
	}
}

func TestRenderMarkdownKeepsTheTextOfALongTableRow(t *testing.T) {
	const head = "| a | b |\n| --- | :-: |\n"
	row := func(first, second string) string {
		return "<table>\n<thead>\n<tr>\n<th>a</th>\n" + `<th style="text-align:center">b</th>` + "\n</tr>\n</thead>\n" +
			"<tbody>\n<tr>\n<td>" + first + "</td>\n" + `<td style="text-align:center">` + second + "</td>\n</tr>\n</tbody>\n</table>\n"
	}
	cases := []struct{ name, src, want string }{
		{"one cell too many", head + "| 1 | 2 | 3 |", row("1", "2 | 3")},
		{"two cells too many", head + "| 1 | 2 | 3 | **4** |", row("1", "2 | 3 | <strong>4</strong>")},
		{"no outer bars", head + "1 | 2 | 3", row("1", "2 | 3")},
		{"an empty extra cell between", head + "| 1 | 2 || 4 |", row("1", "2 || 4")},
		{"code with a bar in the first cell", head + "| `ls | wc` | count |", row("<code>ls | wc</code>", "count")},
		{"code after a first cell with 4 spaces", head + "|    `ls | wc` | count |", row("<code>ls | wc</code>", "count")},
		{"code after a first cell with a tab", head + "|\t`ls | wc` | count |", row("<code>ls | wc</code>", "count")},
		{"code after 4 spaces and no leading bar", head + "    |    `ls | wc` | count |", row("<code>ls | wc</code>", "count")},
		{"a blank first cell of a long row", head + "|     | 2 | 3 |", row("", "2 | 3")},
		{"code with a bar in the last cell", head + "| 1 | `ls|wc` |", row("1", "<code>ls|wc</code>")},
		{"code with two backticks", head + "| ``a ` | b`` | 2 |", row("<code>a ` | b</code>", "2")},
		{"code and then a cell too many", head + "| `x | y` | 2 | 3 |", row("<code>x | y</code>", "2 | 3")},
		{"an escaped bar in code that moves", head + "| `a | b` | `c \\| d` |", row("<code>a | b</code>", "<code>c | d</code>")},
		{"an escaped bar in code of an extra cell", head + "| 1 | 2 | `c \\| d` |", row("1", "2 | <code>c | d</code>")},
		{"an escaped backtick opens no code", head + "| \\` | 2 | ` |", row("`", "2 | `")},
		{"a backtick with no pair", head + "| ` | 2 | 3 |", row("`", "2 | 3")},
		{"fewer cells than the header", head + "| 1 |", strings.Replace(row("1", ""), `<td style="text-align:center">`, "<td>", 1)},
		{"two cells that hold one backtick each", head + "| ` | ` |", row("`", "`")},
		{"a blank cell too many", head + "| 1 | 2 | |", row("1", "2")},
		{"blank cells too many, with spaces", head + "| 1 | 2 |   |   |  ", row("1", "2")},
		{"blank cells after a cell too many", head + "| 1 | 2 | 3 | |", row("1", "2 | 3")},
		{"an escaped bar in a cell too many", head + "| 1 | 2 | \\|", row("1", "2 | |")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := renderMarkdown(c.src, linker{}); got != c.want {
				t.Errorf("renderMarkdown(%q) = %q, want %q", c.src, got, c.want)
			}
		})
	}
}

// A backtick in a link target or in an autolink starts no code span.
func TestRenderMarkdownCutsALongRowAsItReadsTheCode(t *testing.T) {
	const head = "| a | b |\n| --- | --- |\n"
	cases := []struct{ name, src, second string }{
		{"a link target", head + "| [l](https://x/u`v) | b | c` |", "<td>b | c`</td>"},
		{"an autolink", head + "| <https://x`y> | b | c` |", "<td>b | c`</td>"},
		{"an image target", head + "| ![i](https://x/u`v) | b | c` |", "<td>b | c`</td>"},
		{"code in a link label", head + "| [`x | y`](https://x) | b |", "<td>b</td>"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := renderMarkdown(c.src, linker{}); !strings.Contains(got, "</td>\n"+c.second+"\n</tr>") {
				t.Errorf("renderMarkdown(%q) = %q, want a second cell %q", c.src, got, c.second)
			}
		})
	}
}

func TestRenderMarkdownKeepsABlankCellOfOneColumnBlank(t *testing.T) {
	const src = "| a |\n| --- |\n| | |"
	if got := renderMarkdown(src, linker{}); !strings.Contains(got, "<td></td>") {
		t.Errorf("renderMarkdown(%q) = %q, want a blank cell", src, got)
	}
}

func TestRenderMarkdownKeepsTheTextOfALongRowInABlock(t *testing.T) {
	cases := []struct{ name, src string }{
		{"in a quote", "> | a |\n> | --- |\n> | 1 | 2 |\n> | 3 |"},
		{"in a list", "- item\n\n  | a |\n  | --- |\n  | 1 | 2 |\n  | 3 |"},
		{"after a line of text", "text\n| a |\n| --- |\n| 1 | 2 |\n| 3 |"},
		{"with CRLF", "| a |\r\n| --- |\r\n| 1 | 2 |  \r\n| 3 |\r\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := renderMarkdown(c.src, linker{})
			for _, want := range []string{"<td>1 | 2</td>\n</tr>", "<td>3</td>"} {
				if !strings.Contains(got, want) {
					t.Errorf("renderMarkdown(%q) = %q, want it to hold %q", c.src, got, want)
				}
			}
		})
	}
}
