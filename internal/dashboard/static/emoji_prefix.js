// emoji_prefix.js: a task's own emoji, formatted to sit in front of its ID
// on a chip's own first line, the task tab's header, a "Needs you" item and
// an event reference alike (ACS-126, ACS-133) — kept apart from app.js
// because it touches no DOM, so it can run, and be tested, without a
// browser (see ../emoji_prefix_test.mjs, run through node by
// TestEmojiPrefix in emoji_prefix_test.go).

// emojiPrefix returns emoji followed by one space, ready to sit in front
// of a task's own ID or title, or "" for a task with no emoji at all.
export function emojiPrefix(emoji) {
  return emoji ? `${emoji} ` : "";
}
