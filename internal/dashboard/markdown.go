package dashboard

import (
	"fmt"
	"html"
	"strings"

	"github.com/ditrytus/acs/internal/board"
)

// renderMarkdown renders src as safe HTML: a deliberately small subset of
// Markdown — paragraphs, headings (# through ######), fenced code blocks,
// bulleted and numbered lists, block quotes, and the inline spans `code`, **bold**,
// *italic*, a bare http(s) URL, a markdown [text](url) link and a task ID
// of l's own project (see [linkify]) — enough for a task's own body and
// notes. Every byte of src reaches the page only after [html.EscapeString];
// renderMarkdown never writes a byte of src itself into the output, only
// literal tags of its own — its own generated anchors included — so raw
// HTML in a body — a <script> tag, an event handler attribute, a bare
// "javascript:" — never renders as anything but escaped text. This is the
// task tab's only source of "no HTML passed through" (ACS-74, ACS-106).
func renderMarkdown(src string, l linker) string {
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
		case strings.HasPrefix(trimmed, ">"):
			var quote []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, ">") {
					break
				}
				quote = append(quote, strings.TrimSpace(strings.TrimPrefix(t, ">")))
				i++
			}
			fmt.Fprintf(&b, "<blockquote>%s</blockquote>\n", renderMarkdown(strings.Join(quote, "\n"), l))
		case headingLevel(trimmed) > 0:
			level := headingLevel(trimmed)
			text := strings.TrimSpace(trimmed[level:])
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, renderInline(text, l), level)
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
				fmt.Fprintf(&b, "<li>%s</li>\n", renderInline(itemText(t), l))
				i++
			}
			fmt.Fprintf(&b, "</%s>\n", tag)
		default:
			var para []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, ">") || headingLevel(t) > 0 || isListItem(t) {
					break
				}
				para = append(para, renderInline(t, l))
				i++
			}
			fmt.Fprintf(&b, "<p>%s</p>\n", strings.Join(para, "<br>\n"))
		}
	}
	return b.String()
}

// renderInline renders one line's worth of inline Markdown — `code`,
// **bold** and *italic*, recursively inside bold and italic — and, in every
// other run of text, whatever [linkify] finds in it: a bare URL, a markdown
// link or a task ID (ACS-106). A code span is never linkified: its content
// reaches the page only through [html.EscapeString], literally. An
// unmatched `, * or ** degrades to its own literal, escaped character
// rather than eating the rest of the line.
func renderInline(s string, l linker) string {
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
				b.WriteString(renderInline(s[2:2+end], l))
				b.WriteString("</strong>")
				s = s[2+end+2:]
				continue
			}
		case strings.HasPrefix(s, "*"):
			if end := strings.Index(s[1:], "*"); end >= 0 {
				b.WriteString("<em>")
				b.WriteString(renderInline(s[1:1+end], l))
				b.WriteString("</em>")
				s = s[1+end+1:]
				continue
			}
		}
		i := strings.IndexAny(s, "`*")
		if i < 0 {
			b.WriteString(linkify(s, l))
			return b.String()
		}
		if i == 0 {
			i = 1 // no matching close: this special char is its own literal text
		}
		b.WriteString(linkify(s[:i], l))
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

// humanHeaderAndRest splits body into its leading "For the human" part and the
// rest, so that a page can show that part first, apart from the rest of the
// body. The first line of body that is not blank starts the part, in one of two
// forms:
//   - a heading with the text "For the human": the part is the section, down to
//     the next heading with the same or fewer "#" characters;
//   - a line that reads "For the human": the part is the paragraph of that
//     line. If a blank line follows the line, the part includes the next
//     paragraph.
//
// With no such first line, header is "" and rest is body.
func humanHeaderAndRest(body string) (header, rest string) {
	const title = "For the human"
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	start := nextText(lines, 0)
	if start == len(lines) {
		return "", body
	}
	first := strings.TrimSpace(lines[start])
	level := headingLevel(first)
	if strings.TrimSpace(first[level:]) != title {
		return "", body
	}
	var end int
	if level > 0 {
		end = sectionEnd(lines, start+1, level)
	} else {
		end = paragraphEnd(lines, start+1)
	}
	return strings.Join(lines[start:end], "\n"), strings.Join(lines[end:], "\n")
}

// nextText returns the index of the first line from i that is not blank, or
// len(lines).
func nextText(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return i
}

// sectionEnd returns the index of the first heading from i that has the level
// level or a higher one, or len(lines). A line in a code block is not a heading.
func sectionEnd(lines []string, i, level int) int {
	fenced := false
	for ; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "```") {
			fenced = !fenced
		} else if l := headingLevel(trimmed); !fenced && l > 0 && l <= level {
			break
		}
	}
	return i
}

// paragraphEnd returns the index after the paragraph that goes on at i, which
// follows its first line. A first line alone, before a blank line, takes the
// next paragraph too, if that does not start with a heading.
func paragraphEnd(lines []string, i int) int {
	if next := nextText(lines, i); next > i && next < len(lines) && headingLevel(strings.TrimSpace(lines[next])) == 0 {
		i = next
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) != "" {
		i++
	}
	return i
}

// A linker is what [linkify] needs to recognize a task ID of this
// project's own prefix, and to tell one that names a task on the board
// apart from one that does not (ACS-106): a task ID that does not exist
// stays plain text. taskEmoji looks up a task's own [board.TaskEmoji] by
// ID, alongside whether it exists at all, so a task reference can carry
// its emoji the same way a chip does (ACS-126).
type linker struct {
	prefix    string
	taskEmoji func(id string) (emoji string, ok bool)
}

// newLinker builds the [linker] for a response built from st, a state of
// p's own project.
func newLinker(p *board.Project, st *board.State) linker {
	return linker{
		prefix: p.Config.Prefix,
		taskEmoji: func(id string) (string, bool) {
			t := st.Tasks[id]
			if t == nil {
				return "", false
			}
			return board.TaskEmoji(t.ID, t.Labels), true
		},
	}
}

// linkify renders src as safe HTML, with no Markdown structure of its own
// (see [renderMarkdown] for that): every byte reaches the page only through
// [html.EscapeString], except for three constructs that become an anchor
// instead — a bare http:// or https:// URL, a markdown [text](url) link
// (again, only an http or https url; anything else stays text, unrendered),
// and a task ID of l's own prefix — a dash, then digits — that l.exists
// reports true for. Both kinds of link open in a new tab
// (target="_blank" rel="noopener noreferrer"); a task ID instead becomes an
// in-page #task=ID link, for the page's own click-to-select handling. This
// is the one function behind every _html field the API adds beside its own
// plain text (D23, ACS-106).
func linkify(src string, l linker) string {
	var b strings.Builder
	boundary := true // true at the start of src, and right after any link
	var prev byte    // the byte before src; 0 at its start and after any link
	for len(src) > 0 {
		if out, n, ok := matchMarkdownLink(src); ok {
			b.WriteString(out)
			src = src[n:]
			boundary, prev = true, 0
			continue
		}
		if out, n, ok := matchBareURL(src); ok {
			b.WriteString(out)
			src = src[n:]
			boundary, prev = true, 0
			continue
		}
		if boundary && l.prefix != "" {
			if out, n, ok := matchTaskID(src, prev, l); ok {
				b.WriteString(out)
				src = src[n:]
				boundary, prev = true, 0
				continue
			}
		}
		b.WriteString(html.EscapeString(src[:1]))
		boundary, prev = !isWordByte(src[0]), src[0]
		src = src[1:]
	}
	return b.String()
}

// matchMarkdownLink reports whether src opens a markdown [text](url) link
// whose url starts with http:// or https://: if so, it returns the link
// rendered as a safe anchor and the number of bytes of src it consumes.
// Anything else about the syntax — a url of another scheme, an unclosed
// bracket or parenthesis — leaves ok false, so the caller falls back to
// rendering src byte by byte, starting with its own literal "[".
func matchMarkdownLink(src string) (out string, n int, ok bool) {
	if !strings.HasPrefix(src, "[") {
		return "", 0, false
	}
	closeBracket := strings.IndexByte(src, ']')
	if closeBracket < 0 || closeBracket+1 >= len(src) || src[closeBracket+1] != '(' {
		return "", 0, false
	}
	rest := src[closeBracket+2:]
	closeParen := strings.IndexByte(rest, ')')
	if closeParen < 0 {
		return "", 0, false
	}
	text, url := src[1:closeBracket], rest[:closeParen]
	if !isHTTPURL(url) {
		return "", 0, false
	}
	total := closeBracket + 2 + closeParen + 1
	href := html.EscapeString(url)
	return fmt.Sprintf(`<a href="%s" target="_blank" rel="noopener noreferrer">%s</a>`, href, html.EscapeString(text)), total, true
}

// matchBareURL reports whether src opens a bare http:// or https:// URL: if
// so, it returns the URL rendered as a safe anchor and the number of bytes
// of src it consumes. A trailing '.', ',', ')' or ':' is never part of the
// URL, so a sentence or a parenthetical can end right after it.
func matchBareURL(src string) (out string, n int, ok bool) {
	if !isHTTPURL(src) {
		return "", 0, false
	}
	n = len(urlScheme(src))
	for n < len(src) && !isURLStopByte(src[n]) {
		n++
	}
	for n > 0 && strings.ContainsRune(".,):", rune(src[n-1])) {
		n--
	}
	if n <= len(urlScheme(src)) {
		return "", 0, false // the scheme alone, with no host, is not a URL
	}
	url := html.EscapeString(src[:n])
	return fmt.Sprintf(`<a href="%s" target="_blank" rel="noopener noreferrer">%s</a>`, url, url), n, true
}

// matchTaskID reports whether src opens a task ID of l's own prefix, or a
// chain of them with one "/" between each two, that stands as a word of its
// own (see [joinsBefore] and [joinsAfter]), where prev is the byte before src,
// or 0 for none. A "/" between two task IDs joins neither, but what joins one
// end of a chain, as in a path, joins all of it. If so, and l.taskEmoji
// reports ok true for one of the IDs or more, it returns the chain, each such
// ID with its own emoji before it, rendered as an in-page link, and the number
// of bytes of src it consumes. Else the caller renders src as plain text, byte
// by byte.
func matchTaskID(src string, prev byte, l linker) (out string, n int, ok bool) {
	if joinsBefore(prev) {
		return "", 0, false
	}
	var ids []string
	for next := 0; ; next = n + 1 {
		size := taskIDLen(src[next:], l.prefix)
		if size == 0 {
			break
		}
		n = next + size
		ids = append(ids, src[next:n])
		if !strings.HasPrefix(src[n:], "/") {
			break
		}
	}
	if len(ids) == 0 || joinsAfter(src[n:]) {
		return "", 0, false
	}
	for i, id := range ids {
		emoji, exists := l.taskEmoji(id)
		if exists {
			ids[i] = fmt.Sprintf(`<a href="#task=%s" class="task-link">%s %s</a>`, id, html.EscapeString(emoji), id)
			ok = true
		}
	}
	if !ok {
		return "", 0, false
	}
	return strings.Join(ids, "/"), n, true
}

// taskIDLen returns the length of the task ID that s starts with — prefix, a
// dash, then one or more digits — or 0 if s starts with none.
func taskIDLen(s, prefix string) int {
	digits, found := strings.CutPrefix(s, prefix+"-")
	if !found {
		return 0
	}
	n := 0
	for n < len(digits) && digits[n] >= '0' && digits[n] <= '9' {
		n++
	}
	if n == 0 {
		return 0
	}
	return len(prefix) + 1 + n
}

// isHTTPURL reports whether s starts with the only two URL schemes
// [linkify] ever turns into a link: any other scheme, "javascript:"
// included, stays text.
func isHTTPURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// urlScheme returns the http(s) scheme s starts with, for a caller that
// has already confirmed [isHTTPURL].
func urlScheme(s string) string {
	if strings.HasPrefix(s, "https://") {
		return "https://"
	}
	return "http://"
}

// isURLStopByte reports whether b ends a bare URL [matchBareURL] scans:
// whitespace, an HTML-significant byte, or a markdown delimiter, none of
// which a raw URL ever legitimately contains in this renderer's own text.
func isURLStopByte(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '<', '>', '"', '\'', '`', '*', '[', ']':
		return true
	}
	return false
}

// isWordByte reports whether b is a letter, a digit or an underscore.
func isWordByte(b byte) bool {
	return b == '_' || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9')
}

// joinsBefore reports whether prev, the byte before a task ID, makes the ID a
// part of a longer word, such as a session name or a path: prev is a letter, a
// digit, "_", "-", "/", "." or "~".
func joinsBefore(prev byte) bool {
	return isWordByte(prev) || prev == '-' || prev == '/' || prev == '.' || prev == '~'
}

// joinsAfter reports whether after, the text that follows a task ID, makes the
// ID a part of a longer word: after starts with a letter, a digit, "_", "-" or
// "/", or with a "." that a letter, a digit or "_" follows, as in a file name.
// A "." that ends a sentence does not join.
func joinsAfter(after string) bool {
	if after == "" {
		return false
	}
	if after[0] == '.' {
		return len(after) > 1 && isWordByte(after[1])
	}
	return isWordByte(after[0]) || after[0] == '-' || after[0] == '/'
}
