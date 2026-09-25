// selection.js: the dashboard's own click-to-state logic (ACS-99), kept
// apart from app.js because it touches no DOM — [nextClickState] is what a
// chip's click decides, so it can run, and be tested, without a browser
// (see selection_test.mjs, run through node by TestSelectionState in
// selection_state_test.go).

// nextClickState maps a click on clickedId to the selection and drawer
// state that follows, given selectedId, the selection before the click: a
// click on the already-selected chip clears the selection and closes the
// drawer; any other click selects clickedId and opens the drawer.
export function nextClickState(selectedId, clickedId) {
  if (selectedId === clickedId) {
    return { selectedId: null, drawerOpen: false };
  }
  return { selectedId: clickedId, drawerOpen: true };
}
