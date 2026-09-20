package dashboard

import (
	"encoding/json"
	"regexp"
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
			"soft break joins into one paragraph",
			"line one\nline two",
			"<p>line one line two</p>\n",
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
			got := renderMarkdown(c.src)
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
			got := renderMarkdown(src)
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

// TestHandleTaskDetailBodyHTMLNeverPassesRawHTML is the handler-level half
// of ACS-74's acceptance criterion 3: a task's own body, exactly as a human
// or an agent could write it with `acs edit --body` or in `acs create`,
// must reach `GET /api/tasks/{id}` as safe HTML, with no live tag a browser
// would run — not just [renderMarkdown] in isolation, but the whole path
// from a task's stored body to the two fields the page's drawer actually
// injects as HTML. (The response's own "body" field still carries the raw
// text, unescaped, exactly as `acs show -o json` always has — that is a
// JSON string value, never rendered as markup, and is not this test's
// concern.)
func TestHandleTaskDetailBodyHTMLNeverPassesRawHTML(t *testing.T) {
	s, _ := newFixtureServer(t)
	task, err := s.proj.CreateTask(board.Actor{Name: "human"}, board.NewTask{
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
