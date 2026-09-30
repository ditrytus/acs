package board

import "hash/fnv"

// emojiRanges are the Unicode blocks [validEmoji] treats as "an emoji":
// miscellaneous symbols and dingbats, miscellaneous symbols and arrows, and
// the supplementary pictograph blocks (emoticons, transport, symbols and
// pictographs, symbols and pictographs extended-A). A code point outside
// these blocks is plain text, whatever glyph it happens to render as.
var emojiRanges = [][2]rune{
	{0x2600, 0x27BF},
	{0x2B00, 0x2BFF},
	{0x1F300, 0x1FAFF},
}

// inEmojiRange reports whether r falls in one of [emojiRanges].
func inEmojiRange(r rune) bool {
	for _, rg := range emojiRanges {
		if r >= rg[0] && r <= rg[1] {
			return true
		}
	}
	return false
}

// emojiModifier reports whether r can follow a base emoji as a second rune
// and still read as one grapheme cluster: the emoji variation selector
// (U+FE0F, which switches a dual-presentation code point to its emoji
// form), or a Fitzpatrick skin-tone modifier (U+1F3FB-U+1F3FF).
func emojiModifier(r rune) bool {
	return r == 0xFE0F || (r >= 0x1F3FB && r <= 0x1F3FF)
}

// validEmoji reports whether s is exactly one emoji: one grapheme cluster
// in [emojiRanges]. It accepts a lone code point in range, or one such code
// point followed by one [emojiModifier] — the two-rune shapes an emoji
// keyboard actually produces for those cases; anything else, including
// plain text, more than one visible character, or a multi-rune sequence
// joined by a zero-width joiner (a family, a profession with a gender
// sign) or a pair of regional indicators (a country flag), reads as
// invalid. This is not full Unicode grapheme segmentation (UAX #29); the
// caller of [validEmoji] never rejects on it, only falls back, so treating
// an exotic sequence as invalid is safe, not a correctness bug.
func validEmoji(s string) bool {
	runes := []rune(s)
	switch len(runes) {
	case 1:
		return inEmojiRange(runes[0])
	case 2:
		return inEmojiRange(runes[0]) && emojiModifier(runes[1])
	default:
		return false
	}
}

// emojiLabelName is the label [TaskEmoji] reads a task's own emoji from.
const emojiLabelName = "emoji"

// TaskEmoji returns the one emoji a task's chip, task tab header and
// references show: the value of its own "emoji" label when [validEmoji]
// accepts it, else a stable pick from [taskEmojiList] by a hash of id, the
// same pattern [DefaultPort]-style code elsewhere in this project uses for
// a stable pick from a fixed range. The same task ID always picks the same
// emoji, with no state of its own to carry it, so every project agrees and
// a task keeps its emoji across reloads.
func TaskEmoji(id string, labels map[string]string) string {
	if v, ok := labels[emojiLabelName]; ok && validEmoji(v) {
		return v
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return taskEmojiList[h.Sum32()%uint32(len(taskEmojiList))]
}

// taskEmojiList is the fixed list [TaskEmoji] hashes a task ID into when it
// carries no valid "emoji" label: about 80 distinct, unambiguous emoji, all
// animals, so none reads as a human mood, a flag or a skin-tone variant.
var taskEmojiList = []string{
	"🐶", "🐱", "🐭", "🐹", "🐰", "🦊", "🐻", "🐼", "🐨", "🐯",
	"🦁", "🐮", "🐷", "🐸", "🐵", "🐔", "🐧", "🐦", "🐤", "🦆",
	"🦉", "🦇", "🐺", "🐗", "🐴", "🦄", "🐝", "🐞", "🐜", "🦋",
	"🐌", "🐛", "🐢", "🐍", "🦎", "🦂", "🦀", "🦞", "🦐", "🦑",
	"🐙", "🐡", "🐠", "🐟", "🐬", "🐳", "🐋", "🦈", "🐊", "🐆",
	"🦓", "🦍", "🐘", "🦛", "🦏", "🐪", "🐫", "🦒", "🐃", "🐂",
	"🐄", "🐖", "🐏", "🐑", "🦙", "🐐", "🦌", "🐕", "🐩", "🐈",
	"🐓", "🦃", "🦚", "🦜", "🦢", "🐇", "🦔", "🐁", "🐀", "🦨",
	"🦡", "🦦", "🦥", "🦩",
}
