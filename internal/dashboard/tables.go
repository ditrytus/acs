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
// has more cells than its header keeps all of its text. In such a row, a bar in
// a code span is a part of the code. The cells that are still too many stay in
// the last cell, as the author wrote them.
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

// longRows makes tables as table does, then cuts again each row that has too
// many cells. It must do this before the parser reads the inline text of the
// cells.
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

// recutRow gives the cells of row their text again, if the row has more cells
// than columns. goldmark drops the text of the cells that are too many.
func recutRow(row ast.Node, columns int, source []byte, pc parser.Context) {
	start, stop := row.Pos(), len(source)
	if end := bytes.IndexByte(source[start:], '\n'); end >= 0 {
		stop = start + end
	}
	line := text.NewSegment(start, stop)
	line = line.TrimLeftSpace(source)
	line = line.TrimRightSpace(source)
	start, stop = line.Start, line.Stop
	if start < stop && source[start] == '|' {
		start++
	}
	if start < stop && source[stop-1] == '|' {
		stop--
	}
	if cellCount(source[start:stop]) <= columns {
		return
	}
	bars := cellBars(source[start:stop], true)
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

// cellCount returns the number of cells that goldmark reads in line, a table
// row with no outer bars.
func cellCount(line []byte) int {
	bars := cellBars(line, false)
	if len(line) == 0 || len(bars) > 0 && bars[len(bars)-1] == len(line)-1 {
		return len(bars)
	}
	return len(bars) + 1
}

// cellBars returns the places in line of the bars that divide cells. A bar
// after a backslash divides no cells. If code is true, a bar in a code span
// divides no cells.
func cellBars(line []byte, code bool) []int {
	var bars []int
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '|' && (i == 0 || line[i-1] != '\\'):
			bars = append(bars, i)
		case code && line[i] == '\\' && i+1 < len(line) && line[i+1] != '|':
			i++
		case code && line[i] == '`':
			run := backticks(line[i:])
			i += run
			if end := closingRun(line[i:], run); end >= 0 {
				i += end + run
			}
			i--
		}
	}
	return bars
}

// backticks returns the number of backticks at the start of b.
func backticks(b []byte) int {
	return len(b) - len(bytes.TrimLeft(b, "`"))
}

// closingRun returns the place in b of the first run of exactly n backticks, or
// -1. Such a run closes a code span.
func closingRun(b []byte, n int) int {
	for i := 0; i < len(b); {
		run := backticks(b[i:])
		if run == n {
			return i
		}
		i += max(run, 1)
	}
	return -1
}

// recutBars removes the backslash of each `\|` in the code spans of the cells
// that [longRows] cut again. The transformer of goldmark knows only the places
// of its own cells.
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
