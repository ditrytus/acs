// next_drafts_test.mjs checks [createDrafts] (next/drafts.js): the new page
// keeps unsent text by task and move, over a reload, until it is sent. See
// TestNextDrafts, which shells out to it.
import assert from "node:assert/strict";
import { createDrafts, draftKey } from "./next/drafts.js";

const memory = () => {
  const values = new Map();
  return { getItem: (k) => values.get(k) ?? null, setItem: (k, v) => values.set(k, v) };
};

const storage = memory();
const drafts = createDrafts(storage);

drafts.set(draftKey("T-1", "send-back"), "one finding");
assert.equal(drafts.get(draftKey("T-1", "send-back")), "one finding");
// Another move, another task, and the note alone each have their own text.
assert.equal(drafts.get(draftKey("T-1", "accept")), "");
assert.equal(drafts.get(draftKey("T-2", "send-back")), "");
assert.equal(drafts.get(draftKey("T-1")), "");

// A new store on the same storage is the page after a reload.
assert.equal(createDrafts(storage).get(draftKey("T-1", "send-back")), "one finding");

// A send drops the text it sent, and no newer text.
drafts.set(draftKey("T-1", "send-back"), "one finding, and more");
drafts.drop(draftKey("T-1", "send-back"), "one finding");
assert.equal(createDrafts(storage).get(draftKey("T-1", "send-back")), "one finding, and more");
drafts.drop(draftKey("T-1", "send-back"), "one finding, and more");
assert.equal(createDrafts(storage).get(draftKey("T-1", "send-back")), "");

// A browser that refuses its storage still keeps the text while the page lives.
const refused = () => {
  throw new Error("SecurityError");
};
const kept = createDrafts({ getItem: refused, setItem: refused });
kept.set(draftKey("T-1"), "still here");
assert.equal(kept.get(draftKey("T-1")), "still here");

// Two pages on one storage do not drop each other's text.
const other = createDrafts(storage);
drafts.set(draftKey("T-3"), "from one");
other.set(draftKey("T-4"), "from the other");
assert.equal(createDrafts(storage).get(draftKey("T-3")), "from one");
assert.equal(createDrafts(storage).get(draftKey("T-4")), "from the other");
