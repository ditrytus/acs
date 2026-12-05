// next_find_test.mjs checks the search boxes of the filter column
// (next/find.js): which blocks and options a text keeps and which part of a
// label it marks. See TestNextFind,
// which shells out to it.
import assert from "node:assert/strict";
import { BOX_ABOVE, blockFinds, keptTexts, narrow, needleOf, parts } from "./next/find.js";

const option = (label, on = true) => ({ value: label, label, on });
const options = [option("new"), option("In Review"), option("review"), option("done", false)];
const labels = (list) => list.map((o) => o.label);
const kept = (needle, afterOnly) => {
  const { found, alsoTicked } = narrow(options, needle, afterOnly);
  return [labels(found), labels(alsoTicked)];
};

assert.deepEqual(kept("review", false), [["In Review", "review"], []]);
assert.deepEqual(kept("REVIEW", false), [["In Review", "review"], []], "any case");
assert.deepEqual(kept("review", true), [["In Review", "review"], ["new"]], "a list of values to keep keeps its ticked options");
assert.deepEqual(kept("zzz", true), [[], ["new", "In Review", "review"]]);

assert.equal(needleOf("  review "), "review", "no outer space");
assert.equal(needleOf("   "), "", "spaces alone are no text");

assert.deepEqual(parts("In Review", "review"), ["In ", "Review", ""]);
assert.deepEqual(parts("review review", "view"), ["re", "view", " review"], "the first match alone");
assert.deepEqual(parts("new", "zzz"), ["new", "", ""]);
assert.deepEqual(parts("new", ""), ["new", "", ""]);

const named = { name: "Owner", values: [option("you"), option("owner-agent")] };
assert.equal(blockFinds(named, "WNE"), "name", "the name wins over an option, in any case");
assert.equal(blockFinds(named, "you"), "options");
assert.equal(blockFinds(named, "zzz"), null);

// A text goes with its box.
const block = (facet, count, listed = true) => ({ facet, listed, values: Array(count).fill(options[0]) });
const blocks = [block("long", BOX_ABOVE + 1), block("short", BOX_ABOVE), block("folded", 20), block("unlisted", 20, false)];
const texts = new Map(["long", "short", "folded", "unlisted", "gone"].map((facet) => [facet, "x"]));
assert.deepEqual([...keptTexts(texts, blocks, ["folded"]).keys()], ["long"]);
