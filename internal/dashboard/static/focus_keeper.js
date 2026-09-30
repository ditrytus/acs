// focus_keeper.js: keeps keyboard focus and the caret in a text box across
// a redraw. The page rebuilds the task tab, the chip panel, the Needs you
// column and the label filter from scratch, so the box the human types in
// is a new element after each redraw. [keepFocus] runs a redraw and puts
// focus back on the new box with the same key.
//
// A box carries data-focus-key, one key for the one box drawn in several
// places. The container that draws it carries data-focus-scope (task,
// chip, needs, filter), so the same key in two containers stays apart.

let depth = 0;

// keyFocus marks el as a box that [keepFocus] restores, and returns el.
export function keyFocus(el, key) {
  el.setAttribute("data-focus-key", key);
  return el;
}

function isTextBox(el) {
  if (!el || !el.getAttribute || el.getAttribute("data-focus-key") == null) return false;
  const tag = String(el.tagName).toLowerCase();
  return tag === "textarea" || tag === "input";
}

function scopeOf(el) {
  return el.closest ? el.closest("[data-focus-scope]") : null;
}

// rememberFocus returns what [restoreFocus] needs to refocus the active
// text box, or null when the active element is not a keyed text box.
export function rememberFocus(doc) {
  const el = doc.activeElement;
  if (!isTextBox(el)) return null;
  const scope = scopeOf(el);
  if (!scope) return null;
  const scrolls = [];
  for (let n = scope; n; n = n.parentElement) scrolls.push({ el: n, top: n.scrollTop });
  return {
    key: el.getAttribute("data-focus-key"),
    scope: scope.getAttribute("data-focus-scope"),
    start: el.selectionStart,
    end: el.selectionEnd,
    scrolls,
  };
}

// restoreFocus focuses the keyed box that snap names, if the redraw made
// one, and restores its selection and the scroll of its containers. When
// no box has the key, it does nothing: the box is gone, and so is focus.
export function restoreFocus(doc, snap) {
  if (!snap) return;
  const scopes = doc.querySelectorAll(`[data-focus-scope="${snap.scope}"]`);
  for (const scope of scopes) {
    for (const el of scope.querySelectorAll("[data-focus-key]")) {
      if (el.getAttribute("data-focus-key") !== snap.key) continue;
      el.focus({ preventScroll: true });
      if (snap.start != null && snap.end != null && el.setSelectionRange) {
        try {
          el.setSelectionRange(snap.start, snap.end);
        } catch (e) {
          // input types such as number have no selection
        }
      }
      for (const s of snap.scrolls) s.el.scrollTop = s.top;
      return;
    }
  }
}

// keepFocus runs redraw and keeps the focus across it. A redraw that runs
// inside another one leaves the work to the outer call.
export function keepFocus(doc, redraw) {
  if (depth > 0) return redraw();
  const snap = rememberFocus(doc);
  depth++;
  try {
    return redraw();
  } finally {
    depth--;
    restoreFocus(doc, snap);
  }
}
