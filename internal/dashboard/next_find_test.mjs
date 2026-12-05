// next_find_test.mjs checks the search box of a block (next/find.js): which
// options a text keeps and which part of a label it marks. See TestNextFind,
// which shells out to it.
import assert from "node:assert/strict";
import { narrow, parts } from "./next/find.js";

const option = (label, on = true) => ({ value: label, label, on });
const options = [option("new"), option("In Review"), option("review"), option("done", false)];
const labels = (list) => list.map((o) => o.label);
const kept = (text, keepsList) => {
  const { found, ticked } = narrow(options, text, keepsList);
  return [labels(found), labels(ticked)];
};

assert.deepEqual(kept("review", false), [["In Review", "review"], []]);
assert.deepEqual(kept("  REVIEW ", false), [["In Review", "review"], []], "any case, and no outer space");
assert.deepEqual(kept("review", true), [["In Review", "review"], ["new"]], "a list of values to keep keeps its ticked options");
assert.deepEqual(kept("zzz", true), [[], ["new", "In Review", "review"]]);
assert.deepEqual(kept("   ", true), [labels(options), []], "spaces alone hide nothing");

assert.deepEqual(parts("In Review", "review"), ["In ", "Review", ""]);
assert.deepEqual(parts("review review", "view"), ["re", "view", " review"], "the first match alone");
assert.deepEqual(parts("new", "zzz"), ["new", "", ""]);
assert.deepEqual(parts("new", " "), ["new", "", ""]);
