// emoji_prefix_test.mjs checks [emojiPrefix] (static/emoji_prefix.js), the
// pure rule that puts a task's own emoji in front of its ID (ACS-126,
// ACS-133) — on a chip's own first line, the task tab's header, a "Needs
// you" item, and an event reference. It has no DOM to set up, so it runs
// directly under node — see TestEmojiPrefix, which shells out to it.

import assert from "node:assert/strict";
import { emojiPrefix } from "./static/emoji_prefix.js";

// a chip's own first line: the emoji, then the id, in that order.
assert.equal(`${emojiPrefix("🐶")}ACS-112`, "🐶 ACS-112");

// a task with no emoji contributes nothing before its own id.
assert.equal(`${emojiPrefix(undefined)}ACS-112`, "ACS-112");
assert.equal(`${emojiPrefix("")}ACS-112`, "ACS-112");

console.log("ok");
