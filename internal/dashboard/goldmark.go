package dashboard

import (
	"bytes"
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// linkURL is the shape of a bare URL. Unlike the pattern of goldmark, it takes a
// host with no domain, such as localhost or 127.0.0.1. A host in brackets stays
// text.
var linkURL = regexp.MustCompile(`^https?://[A-Za-z0-9][^` + regexp.QuoteMeta(urlStopBytes) + `]*`)

var autolinks = extension.NewLinkify(
	extension.WithLinkifyAllowedProtocols([]string{"http:", "https:"}),
	extension.WithLinkifyURLRegexp(linkURL),
)

var (
	blockMarkdown = newMarkdown(
		[]util.PrioritizedValue{
			util.Prioritized(parser.NewSetextHeadingParser(), 100),
			util.Prioritized(parser.NewThematicBreakParser(), 200),
			util.Prioritized(parser.NewListParser(), 300),
			util.Prioritized(parser.NewListItemParser(), 400),
			util.Prioritized(parser.NewCodeBlockParser(), 500),
			util.Prioritized(parser.NewATXHeadingParser(), 600),
			util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
			util.Prioritized(parser.NewBlockquoteParser(), 800),
			util.Prioritized(parser.NewParagraphParser(), 1000),
		},
		extension.Table, extension.TaskList, strikethrough{}, autolinks,
	)
	inlineMarkdown = newMarkdown(
		[]util.PrioritizedValue{util.Prioritized(parser.NewParagraphParser(), 1000)},
		strikethrough{}, autolinks,
	)
)

// newMarkdown builds a converter with the block parsers blocks. It has no parser
// of inline raw HTML and no paragraph transformer for link reference
// definitions, so a tag and a line such as "[note]: failed" stay text. The
// caller leaves the parser of HTML blocks out of blocks for the same reason.
func newMarkdown(blocks []util.PrioritizedValue, extensions ...goldmark.Extender) goldmark.Markdown {
	p := parser.NewParser(
		parser.WithBlockParsers(blocks...),
		parser.WithInlineParsers(
			util.Prioritized(parser.NewCodeSpanParser(), 100),
			util.Prioritized(parser.NewLinkParser(), 200),
			util.Prioritized(parser.NewAutoLinkParser(), 300),
			util.Prioritized(parser.NewEmphasisParser(), 500),
		),
		parser.WithASTTransformers(
			util.Prioritized(linkTransformer{}, 100),
			util.Prioritized(taskTransformer{}, 200),
		),
	)
	return goldmark.New(
		goldmark.WithParser(p),
		goldmark.WithExtensions(extensions...),
		goldmark.WithRendererOptions(
			gmhtml.WithHardWraps(),
			renderer.WithNodeRenderers(util.Prioritized(nodeRenderer{}, 100)),
		),
	)
}

// strikethrough is the strikethrough of GFM with two tildes only. goldmark also
// takes one tilde, and then a text that names the paths '~' and '~/' loses both
// tildes and strikes out the words between them.
type strikethrough struct{}

// Extend implements [goldmark.Extender].
func (strikethrough) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithInlineParsers(
		util.Prioritized(doubleTilde{extension.NewStrikethroughParser()}, 500),
	))
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(extension.NewStrikethroughHTMLRenderer(), 500)))
}

type doubleTilde struct{ parser.InlineParser }

// Parse implements [parser.InlineParser].
func (p doubleTilde) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	if line, _ := block.PeekLine(); !bytes.HasPrefix(line, []byte("~~")) {
		return nil
	}
	return p.InlineParser.Parse(parent, block, pc)
}

var linkerKey = parser.NewContextKey()

// convertMarkdown renders src through md, with the task links of l.
func convertMarkdown(md goldmark.Markdown, src string, l linker) string {
	source := []byte(strings.ReplaceAll(src, "\r\n", "\n"))
	pc := parser.NewContext()
	pc.Set(linkerKey, l)
	var b bytes.Buffer
	doc := md.Parser().Parse(text.NewReader(source), parser.WithContext(pc))
	if err := md.Renderer().Render(&b, source, doc); err != nil {
		return "<p>" + html.EscapeString(src) + "</p>\n"
	}
	return b.String()
}

// nodesOf returns the nodes under root for which keep is true, in document
// order, so that a caller can change the tree as it goes through them.
func nodesOf(root ast.Node, keep func(ast.Node) bool) []ast.Node {
	var nodes []ast.Node
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && keep(n) {
			nodes = append(nodes, n)
		}
		return ast.WalkContinue, nil
	})
	return nodes
}

// inLink reports whether a link or an image holds n.
func inLink(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == ast.KindLink || p.Kind() == ast.KindImage {
			return true
		}
	}
	return false
}

// literal is a node that renders s as escaped text.
func literal(s string) *ast.String {
	n := ast.NewString([]byte(s))
	n.SetRaw(true)
	return n
}

// unwrap puts the children of n in its place, between before and after.
func unwrap(n ast.Node, before, after string) {
	parent := n.Parent()
	if before != "" {
		parent.InsertBefore(parent, n, literal(before))
	}
	for c := n.FirstChild(); c != nil; c = n.FirstChild() {
		parent.InsertBefore(parent, n, c)
	}
	if after != "" {
		parent.InsertBefore(parent, n, literal(after))
	}
	parent.RemoveChild(parent, n)
}

// isLinkTarget reports whether url has one of the schemes that the page links.
func isLinkTarget(url []byte) bool {
	lower := strings.ToLower(string(url))
	return isHTTPURL(lower) || strings.HasPrefix(lower, "mailto:")
}

func openInNewTab(n ast.Node) {
	n.SetAttributeString("target", []byte("_blank"))
	n.SetAttributeString("rel", []byte("noopener noreferrer"))
}

// A linkTransformer makes each link safe: an image becomes a link, and a link
// to a target that the page does not link shows as markdown text.
type linkTransformer struct{}

// Transform implements [parser.ASTTransformer].
func (linkTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	isLink := func(n ast.Node) bool {
		return n.Kind() == ast.KindLink || n.Kind() == ast.KindImage || n.Kind() == ast.KindAutoLink
	}
	for _, n := range nodesOf(doc, isLink) {
		switch n := n.(type) {
		case *ast.AutoLink:
			if n.AutoLinkType == ast.AutoLinkEmail || isLinkTarget(n.URL(source)) {
				openInNewTab(n)
				continue
			}
			parent := n.Parent()
			parent.ReplaceChild(parent, n, literal("<"+string(n.Label(source))+">"))
		case *ast.Image:
			if !inLink(n) && !isLinkTarget(n.Destination) {
				unwrap(n, "![", linkEnd(n.Destination, n.Title))
				continue
			}
			if n.FirstChild() == nil {
				n.AppendChild(n, literal(string(n.Destination)))
			}
			if inLink(n) {
				unwrap(n, "", "")
				continue
			}
			link := ast.NewLink()
			link.Destination, link.Title = n.Destination, n.Title
			for c := n.FirstChild(); c != nil; c = n.FirstChild() {
				link.AppendChild(link, c)
			}
			parent := n.Parent()
			parent.ReplaceChild(parent, n, link)
			openInNewTab(link)
		case *ast.Link:
			keepSafeLink(n)
		}
	}
}

// linkEnd is the markdown text that follows the label of a link.
func linkEnd(destination, title []byte) string {
	if title != nil {
		return "](" + string(destination) + ` "` + string(title) + `")`
	}
	return "](" + string(destination) + ")"
}

// keepSafeLink keeps n as a link if the page links its target, and else puts its
// markdown text in its place.
func keepSafeLink(n *ast.Link) {
	if isLinkTarget(n.Destination) {
		openInNewTab(n)
		return
	}
	unwrap(n, "[", linkEnd(n.Destination, n.Title))
}

var kindTaskRef = ast.NewNodeKind("TaskRef")

// A taskRef is a chain of task IDs, as the HTML that [matchTaskID] gives.
type taskRef struct {
	ast.BaseInline
	html string
}

// Kind implements [ast.Node].
func (*taskRef) Kind() ast.NodeKind { return kindTaskRef }

// Dump implements [ast.Node].
func (n *taskRef) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"HTML": n.html}, nil)
}

// A taskTransformer cuts each task ID of the project out of the text that holds
// it and puts a [taskRef] there. A code span and a link keep their text.
type taskTransformer struct{}

// Transform implements [parser.ASTTransformer].
func (taskTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	l, _ := pc.Get(linkerKey).(linker)
	if l.prefix == "" {
		return
	}
	isText := func(n ast.Node) bool {
		return n.Kind() == ast.KindText && n.Parent().Kind() != ast.KindCodeSpan && !inLink(n)
	}
	for _, n := range nodesOf(doc, isText) {
		linkTaskIDs(n.(*ast.Text), reader.Source(), l)
	}
}

// atSpanEdge reports whether sibling is nil and n is in an emphasis or a
// strikethrough, so that the markup on that side keeps a task ID apart from the
// next word.
func atSpanEdge(n, sibling ast.Node) bool {
	kind := n.Parent().Kind()
	return sibling == nil && (kind == ast.KindEmphasis || kind == extast.KindStrikethrough)
}

// isIDByte reports whether b can be a part of a chain of task IDs, or of the
// word that joins one.
func isIDByte(b byte) bool {
	return isWordByte(b) || b == '-' || b == '/' || b == '.'
}

// linkTaskIDs cuts each task ID out of n and puts a [taskRef] before the text
// that is left. The bytes around an ID come from source, as goldmark splits a
// word between nodes, except at the edge of a span, where its markup is not a
// neighbour of the ID.
func linkTaskIDs(n *ast.Text, source []byte, l linker) {
	start, stop := n.Segment.Start, n.Segment.Stop
	first, last := atSpanEdge(n, n.PreviousSibling()), atSpanEdge(n, n.NextSibling())
	prefix := []byte(l.prefix + "-")
	parent, done := n.Parent(), start
	for i := start; i < stop; i++ {
		if !bytes.HasPrefix(source[i:stop], prefix) {
			continue
		}
		var prev byte
		if i > 0 && !(first && i == start) {
			prev = source[i-1]
		}
		limit := len(source)
		if last {
			limit = stop
		}
		// matchTaskID reads no further than this, and a copy of the whole rest
		// of source at each ID takes quadratic time.
		end := i + len(prefix)
		for end < limit && isIDByte(source[end]) {
			end++
		}
		out, size, ok := matchTaskID(string(source[i:end]), prev, l)
		if !ok || i+size > stop {
			continue
		}
		parent.InsertBefore(parent, n, ast.NewTextSegment(text.NewSegment(done, i)))
		parent.InsertBefore(parent, n, &taskRef{html: out})
		done = i + size
		i = done - 1
	}
	n.Segment = n.Segment.WithStart(done)
}

// A nodeRenderer renders the nodes that the page needs in a form other than
// goldmark's: a task reference, and a code block with no class and no final
// newline.
type nodeRenderer struct{}

// RegisterFuncs implements [renderer.NodeRenderer].
func (nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindTaskRef, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(n.(*taskRef).html)
		}
		return ast.WalkContinue, nil
	})
	reg.Register(ast.KindCodeBlock, renderCodeBlock)
	reg.Register(ast.KindFencedCodeBlock, renderCodeBlock)
}

func renderCodeBlock(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	var code strings.Builder
	lines := n.Lines()
	for i := range lines.Len() {
		line := lines.At(i)
		code.Write(line.Value(source))
	}
	_, _ = w.WriteString("<pre><code>" + html.EscapeString(strings.TrimSuffix(code.String(), "\n")) + "</code></pre>\n")
	return ast.WalkContinue, nil
}
