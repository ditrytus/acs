// next_emoji_test.mjs checks the search of the emoji picker of the new page
// (next/emoji-state.js) over next/emoji.json: the headed groups, and that every
// emoji of the file is found by its name and by each of its keywords. See
// TestNextEmoji, which shells out to it.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { indexOf, search } from "./next/emoji-state.js";

const data = JSON.parse(readFileSync(new URL("./next/emoji.json", import.meta.url), "utf8"));
const index = indexOf(data);
const charsOf = (groups) => groups.flatMap((g) => g.emoji.map((e) => e.char));

// With no words, each group that has an emoji is there under its head, in the
// order of the file, with every emoji.
const everything = search(index, "  ");
assert.deepEqual(everything.map((g) => g.name), data.groups.filter((_, i) => data.emoji.some((e) => e[3] === i)));
assert.deepEqual(charsOf(everything).sort(), data.emoji.map((e) => e[0]).sort());
assert.equal(charsOf(everything)[0], data.emoji[0][0]);

for (const [char, name, keywords] of data.emoji) {
  assert.ok(charsOf(search(index, name)).includes(char), `${char} by its name ${name}`);
  for (const word of keywords.split(" ")) {
    assert.ok(charsOf(search(index, word)).includes(char), `${char} by its keyword ${word}`);
  }
}

// A name comes before a keyword, across the groups: "rocket" is a keyword of the
// astronauts, whose group stands first in the file.
assert.equal(charsOf(search(index, "rocket"))[0], "🚀");
assert.ok(charsOf(search(index, "rocket")).includes("🧑‍🚀"));

// The case, the accents and the kind of apostrophe do not count, and every word
// must be found.
assert.deepEqual(charsOf(search(index, "ok HAND")), charsOf(search(index, "OK hand")));
assert.ok(charsOf(search(index, "cote d'ivoire")).includes("🇨🇮"));
assert.deepEqual(search(index, "rocket zzzz"), []);
