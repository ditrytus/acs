package dashboard

import (
	"fmt"
	"html"
	"strings"
)

// renderMarkdown renders src as safe HTML: a deliberately small subset of
// Markdown — paragraphs, headings (# through ######), fenced code blocks,
// bulleted and numbered lists, and the inline spans `code`, **bold** and
// *italic* — enough for a task's own body and notes. Every byte of src
// reaches the page only after [html.EscapeString]; renderMarkdown never
// writes a byte of src itself into the output, only literal tags of its
// own, so raw HTML in a body — a <script> tag, an event handler attribute,
// a bare "javascript:" — never renders as anything but escaped text. This
// is the drawer's only source of "no HTML passed through" (ACS-74).
func renderMarkdown(src string) string {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var b strings.Builder
	i := 0
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		switch {
		case trimmed == "":
			i++
		case strings.HasPrefix(trimmed, "```"):
			i++
			start := i
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				i++
			}
			b.WriteString("<pre><code>")
			b.WriteString(html.EscapeString(strings.Join(lines[start:i], "\n")))
			b.WriteString("</code></pre>\n")
			if i < len(lines) {
				i++ // consume the closing fence
			}
		case headingLevel(trimmed) > 0:
			level := headingLevel(trimmed)
			text := strings.TrimSpace(trimmed[level:])
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, renderInline(text), level)
			i++
		case isListItem(trimmed):
			ordered := isOrderedItem(trimmed)
			tag := "ul"
			if ordered {
				tag = "ol"
			}
			fmt.Fprintf(&b, "<%s>\n", tag)
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !isListItem(t) || isOrderedItem(t) != ordered {
					break
				}
				fmt.Fprintf(&b, "<li>%s</li>\n", renderInline(itemText(t)))
				i++
			}
			fmt.Fprintf(&b, "</%s>\n", tag)
		default:
			var para []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" || strings.HasPrefix(t, "```") || headingLevel(t) > 0 || isListItem(t) {
					break
				}
				para = append(para, t)
				i++
			}
			fmt.Fprintf(&b, "<p>%s</p>\n", renderInline(strings.Join(para, " ")))
		}
	}
	return b.String()
}

// renderInline renders one line's worth of inline Markdown — `code`,
// **bold** and *italic*, recursively inside bold and italic — escaping
// every other byte with [html.EscapeString]. An unmatched `, * or **
// degrades to its own literal, escaped character rather than eating the
// rest of the line.
func renderInline(s string) string {
	var b strings.Builder
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, "`"):
			if end := strings.Index(s[1:], "`"); end >= 0 {
				b.WriteString("<code>")
				b.WriteString(html.EscapeString(s[1 : 1+end]))
				b.WriteString("</code>")
				s = s[1+end+1:]
				continue
			}
		case strings.HasPrefix(s, "**"):
			if end := strings.Index(s[2:], "**"); end >= 0 {
				b.WriteString("<strong>")
				b.WriteString(renderInline(s[2 : 2+end]))
				b.WriteString("</strong>")
				s = s[2+end+2:]
				continue
			}
		case strings.HasPrefix(s, "*"):
			if end := strings.Index(s[1:], "*"); end >= 0 {
				b.WriteString("<em>")
				b.WriteString(renderInline(s[1 : 1+end]))
				b.WriteString("</em>")
				s = s[1+end+1:]
				continue
			}
		}
		i := strings.IndexAny(s, "`*")
		if i < 0 {
			b.WriteString(html.EscapeString(s))
			return b.String()
		}
		if i == 0 {
			i = 1 // no matching close: this special char is its own literal text
		}
		b.WriteString(html.EscapeString(s[:i]))
		s = s[i:]
	}
	return b.String()
}

// headingLevel returns the ATX heading level of trimmed (1 to 6 "#"
// characters followed by a space), or 0 if it is not a heading line.
func headingLevel(trimmed string) int {
	n := 0
	for n < len(trimmed) && n < 6 && trimmed[n] == '#' {
		n++
	}
	if n == 0 || n >= len(trimmed) || trimmed[n] != ' ' {
		return 0
	}
	return n
}

// isListItem reports whether trimmed opens a bulleted or numbered list
// item.
func isListItem(trimmed string) bool {
	return isBulletItem(trimmed) || isOrderedItem(trimmed)
}

// isBulletItem reports whether trimmed opens a "- " or "* " list item.
func isBulletItem(trimmed string) bool {
	return strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ")
}

// isOrderedItem reports whether trimmed opens a "1. " or "1) " list item.
func isOrderedItem(trimmed string) bool {
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == 0 || i+1 >= len(trimmed) {
		return false
	}
	return (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' '
}

// itemText returns the text of list item line trimmed, past its bullet or
// number marker.
func itemText(trimmed string) string {
	if isBulletItem(trimmed) {
		return strings.TrimSpace(trimmed[2:])
	}
	i := 0
	for trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	return strings.TrimSpace(trimmed[i+2:])
}

// humanHeaderAndRest splits body into its optional leading "For the human"
// section — the first paragraph, when its own first line reads exactly
// "For the human" — and the rest, so the drawer can show that part first,
// set apart from the rest of the body (a convention this project's own task
// bodies already use; see the Working rules section of ACS-74's own body).
// With no such leading line, header is "" and rest is body unchanged.
func humanHeaderAndRest(body string) (header, rest string) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimSpace(lines[start]) != "For the human" {
		return "", body
	}
	end := start + 1
	for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
		end++
	}
	return strings.Join(lines[start:end], "\n"), strings.Join(lines[end:], "\n")
}
