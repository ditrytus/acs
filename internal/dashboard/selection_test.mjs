// selection_test.mjs checks [nextClickState] and [tabForSelection]
// (static/selection.js), the dashboard's own click-to-state logic (ACS-99,
// ACS-146). It has no DOM to set up, so it runs directly under node — see
// TestSelectionState, which shells out to it.
import assert from "node:assert/strict";
import { nextClickState, tabForSelection } from "./static/selection.js";

// A click on an unselected chip selects it and shows its tab, whatever was
// selected before.
assert.deepEqual(nextClickState(null, "T-2"), { selectedId: "T-2", tab: "task" });
assert.deepEqual(nextClickState("T-1", "T-2"), { selectedId: "T-2", tab: "task" });

// A second click on the already-selected chip clears the selection and
// returns the column to Needs you.
assert.deepEqual(nextClickState("T-1", "T-1"), { selectedId: null, tab: "needs" });

// The cycle has two states: click, click, and the chip is back at rest.
let selected = null;
let tab = "needs";
for (const expected of [{ selectedId: "T-1", tab: "task" }, { selectedId: null, tab: "needs" }]) {
  ({ selectedId: selected, tab } = nextClickState(selected, "T-1"));
  assert.deepEqual({ selectedId: selected, tab }, expected);
}

// A Needs-you task link (focusTask) and the ?select= deep link select the
// task through the same rule: the selection is what picks the tab. A
// second chip click on that task then deselects it.
assert.equal(tabForSelection("T-3"), "task");
assert.equal(tabForSelection(null), "needs");
assert.deepEqual(nextClickState("T-3", "T-3"), { selectedId: null, tab: "needs" });

console.log("ok");
