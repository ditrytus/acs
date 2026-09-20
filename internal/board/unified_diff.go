package board

import (
	"fmt"
	"strings"
)

// diffContext is how many unchanged lines [unifiedDiff] keeps on each side
// of a change, the same default `diff -u` uses.
const diffContext = 3

// unifiedDiff returns a unified diff of oldLines against newLines, in the
// classic "@@ -a,b +c,d @@" hunk format, with [diffContext] lines of
// context around each change. It returns "" if oldLines and newLines are
// equal. Each line already carries its own trailing newline (see
// [splitLines]); unifiedDiff adds none of its own, so a missing final
// newline in the input reproduces faithfully in the output.
func unifiedDiff(oldLines, newLines []string) string {
	ops := diffOps(oldLines, newLines)
	hunks := diffHunks(ops, diffContext)
	var b strings.Builder
	for _, h := range hunks {
		writeHunk(&b, ops, h)
	}
	return b.String()
}

// diffOpKind is one line's own role in a [diffOp] sequence.
type diffOpKind int

const (
	diffEqual diffOpKind = iota
	diffDelete
	diffInsert
)

// A diffOp is one line of an edit script from old to new: Kind says
// whether the line is common to both, only in old (deleted), or only in
// new (inserted). OldLine and NewLine are 0-based indexes into the
// respective slice diffOps built the script from, valid only for the
// sides Kind names (a [diffInsert] has no OldLine, a [diffDelete] no
// NewLine).
type diffOp struct {
	Kind    diffOpKind
	Text    string
	OldLine int
	NewLine int
}

// diffOps returns the shortest edit script from oldLines to newLines, by a
// longest-common-subsequence backtrace: the classic O(n*m) table, fine for
// a composed prompt's part, which runs to a few hundred lines at most, not
// the size this package would ever need a faster algorithm for.
func diffOps(oldLines, newLines []string) []diffOp {
	n, m := len(oldLines), len(newLines)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldLines[i] == newLines[j]:
			ops = append(ops, diffOp{Kind: diffEqual, Text: oldLines[i], OldLine: i, NewLine: j})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, diffOp{Kind: diffDelete, Text: oldLines[i], OldLine: i})
			i++
		default:
			ops = append(ops, diffOp{Kind: diffInsert, Text: newLines[j], NewLine: j})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{Kind: diffDelete, Text: oldLines[i], OldLine: i})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{Kind: diffInsert, Text: newLines[j], NewLine: j})
	}
	return ops
}

// A diffHunk is one contiguous range of ops, by index, that [writeHunk]
// prints as one "@@ ... @@" block: [Start, End).
type diffHunk struct {
	Start, End int
}

// diffHunks groups ops's own changed ranges into hunks, each padded with up
// to context lines of the surrounding [diffEqual] ops on either side; two
// hunks whose padding would overlap or touch merge into one, the same rule
// `diff -u` uses.
func diffHunks(ops []diffOp, context int) []diffHunk {
	var changed []int
	for i, op := range ops {
		if op.Kind != diffEqual {
			changed = append(changed, i)
		}
	}
	if len(changed) == 0 {
		return nil
	}

	var hunks []diffHunk
	start, end := max(changed[0]-context, 0), min(changed[0]+context+1, len(ops))
	for _, i := range changed[1:] {
		s, e := max(i-context, 0), min(i+context+1, len(ops))
		if s <= end {
			end = e
			continue
		}
		hunks = append(hunks, diffHunk{start, end})
		start, end = s, e
	}
	return append(hunks, diffHunk{start, end})
}

// writeHunk writes one hunk of ops to b: its "@@ -a,b +c,d @@" header, then
// one line per op, " " for [diffEqual], "-" for [diffDelete], "+" for
// [diffInsert].
func writeHunk(b *strings.Builder, ops []diffOp, h diffHunk) {
	oldStart, oldCount, newStart, newCount := 0, 0, 0, 0
	oldSeen, newSeen := false, false
	for _, op := range ops[h.Start:h.End] {
		switch op.Kind {
		case diffEqual:
			oldCount, newCount = oldCount+1, newCount+1
			if !oldSeen {
				oldStart, oldSeen = op.OldLine, true
			}
			if !newSeen {
				newStart, newSeen = op.NewLine, true
			}
		case diffDelete:
			oldCount++
			if !oldSeen {
				oldStart, oldSeen = op.OldLine, true
			}
		case diffInsert:
			newCount++
			if !newSeen {
				newStart, newSeen = op.NewLine, true
			}
		}
	}
	fmt.Fprintf(b, "@@ -%d,%d +%d,%d @@\n", oldStart+1, oldCount, newStart+1, newCount)
	for _, op := range ops[h.Start:h.End] {
		prefix := " "
		switch op.Kind {
		case diffDelete:
			prefix = "-"
		case diffInsert:
			prefix = "+"
		}
		b.WriteString(prefix)
		b.WriteString(op.Text)
		if !strings.HasSuffix(op.Text, "\n") {
			b.WriteString("\n")
		}
	}
}
