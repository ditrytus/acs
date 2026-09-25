// selection_test.mjs checks [nextClickState] (static/selection.js), the
// dashboard's own click-to-state logic (ACS-99). It has no DOM to set up,
// so it runs directly under node — see TestSelectionState, which shells
// out to it.
import assert from "node:assert/strict";
import { nextClickState } from "./static/selection.js";

// A click on an unselected chip selects it and opens the drawer, whatever
// was selected before.
assert.deepEqual(nextClickState(null, "T-2"), { selectedId: "T-2", drawerOpen: true });
assert.deepEqual(nextClickState("T-1", "T-2"), { selectedId: "T-2", drawerOpen: true });

// A second click on the already-selected chip clears the selection and
// closes the drawer.
assert.deepEqual(nextClickState("T-1", "T-1"), { selectedId: null, drawerOpen: false });

console.log("ok");
