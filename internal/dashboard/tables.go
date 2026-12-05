package dashboard

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// tables is the table extension of goldmark, with one difference: a row that
// has text in more cells than its header keeps all of that text. goldmark counts
// a bar in a code span as a divider, so such a bar alone can give a row too many
// cells. In a row with too many cells, a bar in a code span is a part of the
// code. If cells are then still too many, the last cell holds them, as the
// author wrote them.
type tables struct{}

// Extend implements [goldmark.Extender].
func (tables) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithParagraphTransformers(util.Prioritized(longRows{extension.NewTableParagraphTransformer()}, 200)),
		parser.WithASTTransformers(
			util.Prioritized(extension.NewTableASTTransformer(), 0),
			util.Prioritized(recutBars{}, 1),
		),
	)
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(extension.NewTableHTMLRenderer(), 500)))
}

// recutKey holds the cells that [longRows] cut again.
var recutKey = parser.NewContextKey()

// longRows runs the paragraph transformer of the table extension of goldmark,
// then cuts again each row that has more cells than the header. It must do this
// before the parser reads the inline text of the cells.
type longRows struct{ table parser.ParagraphTransformer }

// Transform implements [parser.ParagraphTransformer].
func (t longRows) Transform(node *ast.Paragraph, reader text.Reader, pc parser.Context) {
	parent, before := node.Parent(), node.PreviousSibling()
	t.table.Transform(node, reader, pc)
	first := parent.FirstChild()
	if before != nil {
		first = before.NextSibling()
	}
	for n := first; n != nil; n = n.NextSibling() {
		table, ok := n.(*extast.Table)
		if !ok {
			continue
		}
		for row := table.FirstChild().NextSibling(); row != nil; row = row.NextSibling() {
			recutRow(row, len(table.Alignments), reader.Source(), pc)
		}
	}
}

// recutRow gives the cells of row their text again, if row has text in more
// cells than columns. goldmark drops the text of the cells that are too many.
func recutRow(row ast.Node, columns int, source []byte, pc parser.Context) {
	start, stop := row.Pos(), len(source)
	if end := bytes.IndexByte(source[start:], '\n'); end >= 0 {
		stop = start + end
	}
	line := text.NewSegment(start, stop)
	line = line.TrimLeftSpace(source)
	start, stop = line.Start, line.Stop
	if start < stop && source[start] == '|' {
		start++
	}
	// The parser of the inline text reads no line with an indent of 4 or more.
	for start < stop && util.IsSpace(source[start]) {
		start++
	}
	// Blank cells at the end of the row hold no text.
	for stop > start && (util.IsSpace(source[stop-1]) || source[stop-1] == '|' && !(stop-1 > start && source[stop-2] == '\\')) {
		stop--
	}
	content := source[start:stop]
	if len(cellBars(content, nil)) < columns {
		return
	}
	bars := cellBars(content, codeSpans(content))
	cells, _ := pc.Get(recutKey).([]ast.Node)
	from, i := start, 0
	for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
		to := stop
		if i < len(bars) && cell.NextSibling() != nil {
			to = start + bars[i]
		}
		segment := text.NewSegment(from, to)
		segment = segment.TrimLeftSpace(source)
		lines := text.NewSegments()
		lines.Append(segment.TrimRightSpace(source))
		cell.SetLines(lines)
		cells = append(cells, cell)
		from = min(to+1, stop)
		i++
	}
	pc.Set(recutKey, cells)
}

// codeSpans returns the places in line of the text of its code spans, in order.
// The parser of the inline text finds them, so a backtick in a link target or in
// an autolink starts no code span.
func codeSpans(line []byte) []text.Segment {
	doc := inlineMarkdown.Parser().Parse(text.NewReader(line))
	var spans []text.Segment
	for _, span := range nodesOf(doc, func(n ast.Node) bool { return n.Kind() == ast.KindCodeSpan }) {
		first, firstOK := span.FirstChild().(*ast.Text)
		last, lastOK := span.LastChild().(*ast.Text)
		if firstOK && lastOK {
			spans = append(spans, text.NewSegment(first.Segment.Start, last.Segment.Stop))
		}
	}
	return spans
}

// cellBars returns the places in line of the bars that divide cells. A bar
// after a backslash divides no cells, and a bar in one of spans divides none.
func cellBars(line []byte, spans []text.Segment) []int {
	var bars []int
	for i, b := range line {
		for len(spans) > 0 && spans[0].Stop <= i {
			spans = spans[1:]
		}
		inCode := len(spans) > 0 && spans[0].Start <= i
		if b == '|' && !inCode && (i == 0 || line[i-1] != '\\') {
			bars = append(bars, i)
		}
	}
	return bars
}

// recutBars removes the backslash of each `\|` in the code spans of the cells
// that [longRows] cut again. The table AST transformer of goldmark removes only
// the backslashes that its paragraph transformer recorded, and that one recorded
// none for the new text of these cells.
type recutBars struct{}

// Transform implements [parser.ASTTransformer].
func (recutBars) Transform(_ *ast.Document, reader text.Reader, pc parser.Context) {
	cells, _ := pc.Get(recutKey).([]ast.Node)
	isCode := func(n ast.Node) bool {
		return n.Kind() == ast.KindText && n.Parent().Kind() == ast.KindCodeSpan
	}
	for _, cell := range cells {
		for _, n := range nodesOf(cell, isCode) {
			code, parent := n.(*ast.Text), n.Parent()
			for {
				segment := code.Segment
				i := bytes.Index(segment.Value(reader.Source()), []byte(`\|`))
				if i < 0 {
					break
				}
				parent.InsertBefore(parent, code, ast.NewRawTextSegment(segment.WithStop(segment.Start+i)))
				code.Segment = segment.WithStart(segment.Start + i + 1)
			}
		}
	}
}
