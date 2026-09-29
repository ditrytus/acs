// focus_keeper_test.mjs checks [keepFocus] (static/focus_keeper.js) against
// a small fake document: a redraw that rebuilds a keyed box leaves the new
// box focused with the old selection, and one that drops the box leaves
// nothing focused. See TestFocusKeeper, which shells out to it.
import assert from "node:assert/strict";
import { keepFocus, keyFocus } from "./static/focus_keeper.js";

class El {
  constructor(tag) {
    this.tagName = tag.toUpperCase();
    this.attrs = {};
    this.children = [];
    this.parentElement = null;
    this.scrollTop = 0;
    this.value = "";
    this.selectionStart = 0;
    this.selectionEnd = 0;
    this.doc = null;
  }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  append(c) { c.parentElement = this; this.children.push(c); return c; }
  clear() { this.children = []; }
  closest(sel) {
    const name = sel.slice(1, -1);
    for (let n = this; n; n = n.parentElement) if (name in n.attrs) return n;
    return null;
  }
  all(out = []) {
    for (const c of this.children) { out.push(c); c.all(out); }
    return out;
  }
  querySelectorAll(sel) {
    const m = sel.match(/^\[([\w-]+)(?:="(.*)")?\]$/);
    return this.all().filter((e) => e.getAttribute(m[1]) !== null && (m[2] === undefined || e.getAttribute(m[1]) === m[2]));
  }
  focus() { this.doc.activeElement = this; }
  setSelectionRange(a, b) { this.selectionStart = a; this.selectionEnd = b; }
}

function world() {
  const doc = { activeElement: null, root: new El("body") };
  doc.querySelectorAll = (sel) => doc.root.querySelectorAll(sel);
  const scopes = {};
  for (const name of ["drawer", "needs"]) {
    const s = new El("div");
    s.setAttribute("data-focus-scope", name);
    doc.root.append(s);
    scopes[name] = s;
  }
  const box = (scope, key) => {
    const t = keyFocus(new El("textarea"), key);
    t.doc = doc;
    t.value = "typed";
    scope.append(t);
    return t;
  };
  return { doc, scopes, box };
}

{
  const { doc, scopes, box } = world();
  box(scopes.needs, "answer:T-1");
  const old = box(scopes.drawer, "answer:T-1");
  old.focus();
  old.setSelectionRange(2, 4);
  scopes.drawer.scrollTop = 30;
  keepFocus(doc, () => {
    scopes.drawer.clear();
    scopes.needs.clear();
    box(scopes.needs, "answer:T-1");
    box(scopes.drawer, "answer:T-1");
    scopes.drawer.scrollTop = 0;
  });
  const active = doc.activeElement;
  assert.notEqual(active, old);
  assert.equal(active.parentElement, scopes.drawer, "same scope");
  assert.equal(active.getAttribute("data-focus-key"), "answer:T-1");
  assert.deepEqual([active.selectionStart, active.selectionEnd], [2, 4]);
  assert.equal(scopes.drawer.scrollTop, 30);
}

{
  const { doc, scopes, box } = world();
  box(scopes.drawer, "note:T-1").focus();
  keepFocus(doc, () => {
    scopes.drawer.clear();
    doc.activeElement = null; // a removed element loses focus in a browser
    box(scopes.drawer, "note:T-2");
  });
  assert.equal(doc.activeElement, null, "the key is gone: nothing takes focus");
}

{
  const { doc, scopes, box } = world();
  const old = box(scopes.drawer, "note:T-1");
  old.focus();
  keepFocus(doc, () => {
    scopes.drawer.clear();
    doc.activeElement = null; // a removed element loses focus in a browser
    keepFocus(doc, () => box(scopes.drawer, "note:T-1")); // a nested redraw
  });
  assert.equal(doc.activeElement?.getAttribute("data-focus-key"), "note:T-1");
}

{
  const { doc, scopes, box } = world();
  box(scopes.drawer, "note:T-1");
  keepFocus(doc, () => {});
  assert.equal(doc.activeElement, null, "nothing was focused, nothing is");
}
console.log("ok");
