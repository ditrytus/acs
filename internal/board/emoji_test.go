package board

import "testing"

// TestTaskEmojiLabelWins checks that a valid "emoji" label overrides the
// stable hash: [TaskEmoji] returns the label's own value, verbatim.
func TestTaskEmojiLabelWins(t *testing.T) {
	t.Parallel()
	got := TaskEmoji("T-1", map[string]string{"emoji": "🚀"})
	if got != "🚀" {
		t.Errorf("TaskEmoji = %q, want the label's own emoji %q", got, "🚀")
	}
}

// TestTaskEmojiInvalidLabelIsIgnored checks that an "emoji" label whose
// value is not exactly one emoji is ignored: [TaskEmoji] falls back to the
// same stable hash it would give with no label at all.
func TestTaskEmojiInvalidLabelIsIgnored(t *testing.T) {
	t.Parallel()
	cases := []map[string]string{
		{"emoji": "rocket"}, // plain text
		{"emoji": "🚀🚀"},     // more than one emoji
		{"emoji": ""},       // empty (validateLabel would refuse this at set time; TaskEmoji must not panic on it either)
		{"emoji": "a"},      // ASCII, not in any emoji range
	}
	for _, labels := range cases {
		got := TaskEmoji("T-1", labels)
		want := TaskEmoji("T-1", nil)
		if got != want {
			t.Errorf("TaskEmoji(%q, %v) = %q, want the same fallback as no label at all, %q", "T-1", labels, got, want)
		}
	}
}

// TestTaskEmojiHashIsStableAndSpreads checks the fallback [TaskEmoji]
// picks with no valid "emoji" label: the same task ID always gives the
// same emoji (stable), and different task IDs land on more than a
// handful of the list's own entries (spread) rather than collapsing onto
// one or two.
func TestTaskEmojiHashIsStableAndSpreads(t *testing.T) {
	t.Parallel()
	ids := make([]string, 0, 500)
	for i := range 500 {
		ids = append(ids, "T-"+string(rune('a'+i%26))+string(rune('0'+i%10))+"-"+string(rune('A'+i%26)))
	}

	seen := map[string]bool{}
	for _, id := range ids {
		first := TaskEmoji(id, nil)
		for range 5 {
			if got := TaskEmoji(id, nil); got != first {
				t.Fatalf("TaskEmoji(%q, nil) is not stable: got %q and %q on repeated calls", id, first, got)
			}
		}
		seen[first] = true
	}

	if len(seen) < len(taskEmojiList)/2 {
		t.Errorf("TaskEmoji spread over only %d of %d entries across %d IDs, want at least half", len(seen), len(taskEmojiList), len(ids))
	}
}

// TestTaskEmojiListEntriesAreValid checks that every entry of
// [taskEmojiList] is itself exactly one emoji, and that the list has no
// duplicate, about 80 entries as the design calls for.
func TestTaskEmojiListEntriesAreValid(t *testing.T) {
	t.Parallel()
	if len(taskEmojiList) < 60 || len(taskEmojiList) > 100 {
		t.Errorf("len(taskEmojiList) = %d, want about 80", len(taskEmojiList))
	}
	seen := map[string]bool{}
	for _, e := range taskEmojiList {
		if !validEmoji(e) {
			t.Errorf("taskEmojiList entry %q is not exactly one emoji", e)
		}
		if seen[e] {
			t.Errorf("taskEmojiList entry %q is a duplicate", e)
		}
		seen[e] = true
	}
}

// TestValidEmoji checks [validEmoji]'s own rule: exactly one grapheme
// cluster in the emoji ranges, optionally a base emoji followed by the
// variation selector or a skin-tone modifier — anything else, plain text,
// more than one visible character, or a flag's own regional-indicator
// pair, is invalid.
func TestValidEmoji(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		s    string
		want bool
	}{
		{"one emoji", "🚀", true},
		{"one emoji, older dingbat block", "✅", true},
		{"emoji with variation selector", "❤️", true},                   // ❤️ heart + VS16
		{"emoji with skin tone modifier", "\U0001F44D\U0001F3FD", true}, // 👍🏽
		{"plain text", "rocket", false},
		{"empty", "", false},
		{"ASCII letter", "a", false},
		{"two emoji", "🚀🚀", false},
		{"a flag (regional indicator pair)", "🇵🇱", false},
		{"digit, not in an emoji range", "1", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := validEmoji(c.s); got != c.want {
				t.Errorf("validEmoji(%q) = %v, want %v", c.s, got, c.want)
			}
		})
	}
}
