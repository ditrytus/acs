// selection.js: the dashboard's own click-to-state logic (ACS-99, ACS-146),
// kept apart from app.js because it touches no DOM — [nextClickState] is
// what a chip's click decides, so it can run, and be tested, without a
// browser (see selection_test.mjs, run through node by TestSelectionState
// in selection_state_test.go).
//
// Selection and the right column's tab are one thing: a selected task
// shows its tab, no selection shows Needs you. Only the human's own click
// on the Needs you tab, while a task stays selected, parts the two.

// tabForSelection is the tab the right column shows once selectedId is the
// selection: "task" for a task, "needs" for none.
export function tabForSelection(selectedId) {
  return selectedId ? "task" : "needs";
}

// nextClickState maps a click on clickedId to the selection and tab that
// follow, given selectedId, the selection before the click: a click on the
// already-selected chip clears the selection and returns the column to
// Needs you; any other click selects clickedId and shows its tab. Two
// states, two clicks.
export function nextClickState(selectedId, clickedId) {
  const next = selectedId === clickedId ? null : clickedId;
  return { selectedId: next, tab: tabForSelection(next) };
}
