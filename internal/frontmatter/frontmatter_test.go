package frontmatter

import "testing"

// TestStripRemovesALeadingBlock proves that a file with frontmatter comes
// back with the block, and the blank lines right after it, gone.
func TestStripRemovesALeadingBlock(t *testing.T) {
	in := "---\ntype: Prompt\ntitle: dev\n---\n\n\nagent prose\n"
	got, err := Strip(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := "agent prose\n"; got != want {
		t.Errorf("Strip(%q) = %q, want %q", in, got, want)
	}
}

// TestStripLeavesAFileWithNoBlockUnchanged proves that text whose first
// line is not "---" comes back exactly as it was.
func TestStripLeavesAFileWithNoBlockUnchanged(t *testing.T) {
	in := "# Heading\n\nagent prose\n"
	got, err := Strip(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != in {
		t.Errorf("Strip(%q) = %q, want it unchanged", in, got)
	}
}

// TestStripLeavesAHorizontalRuleInTheBody proves that a "---" that is not
// the first line — a horizontal rule — survives untouched, because only
// the first line can open a block.
func TestStripLeavesAHorizontalRuleInTheBody(t *testing.T) {
	in := "# Heading\n\nabove the rule\n\n---\n\nbelow the rule\n"
	got, err := Strip(in)
	if err != nil {
		t.Fatal(err)
	}
	if got != in {
		t.Errorf("Strip(%q) = %q, want the horizontal rule unchanged", in, got)
	}
}

// TestStripAlsoLeavesARuleInTheBodyAfterARealBlock proves the same thing
// once a real frontmatter block precedes the rule: Strip stops at the
// first closing "---" and never touches a later one.
func TestStripAlsoLeavesARuleInTheBodyAfterARealBlock(t *testing.T) {
	in := "---\ntype: Prompt\n---\n\n# Heading\n\n---\n\nbelow the rule\n"
	got, err := Strip(in)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# Heading\n\n---\n\nbelow the rule\n"; got != want {
		t.Errorf("Strip(%q) = %q, want %q", in, got, want)
	}
}

// TestStripUnclosedBlockIsAnError proves that a leading "---" with no
// matching closing line is an error, not a silent pass-through of a
// broken block into a composed prompt.
func TestStripUnclosedBlockIsAnError(t *testing.T) {
	in := "---\ntype: Prompt\nagent prose\n"
	if _, err := Strip(in); err == nil {
		t.Error("Strip of an unclosed block must be an error")
	}
}
