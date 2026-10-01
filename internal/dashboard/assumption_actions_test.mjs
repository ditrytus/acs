// assumption_actions_test.mjs checks static/assumption_actions.js: the
// "reject" button beside an assumption's "acknowledge", and its keyed,
// mandatory note box. A minimal fake document stands in for the DOM — see
// TestAssumptionActions, which shells out to this file.

import assert from "node:assert/strict";
import { appendRejectControl, rejectKey } from "./static/assumption_actions.js";

class El {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.className = "";
    this.textContent = "";
    this.disabled = false;
    this.listeners = {};
  }
  appendChild(c) {
    this.children.push(c);
    return c;
  }
  addEventListener(name, fn) {
    this.listeners[name] = fn;
  }
}
const doc = { createElement: (t) => new El(t) };
const find = (el, pred) => {
  if (pred(el)) return el;
  for (const c of el.children) {
    const r = find(c, pred);
    if (r) return r;
  }
  return null;
};

assert.equal(rejectKey("T-1", 4), "reject:T-1:4");

const calls = [];
const opts = (over) => ({
  key: rejectKey("T-1", 4),
  open: false,
  text: "",
  pending: false,
  error: "",
  focus: (el, key) => calls.push(["focus", key]),
  onToggle: () => calls.push(["toggle"]),
  onInput: (v) => calls.push(["input", v]),
  onSend: () => calls.push(["send"]),
  onCancel: () => calls.push(["cancel"]),
  ...over,
});

// closed: a reject button and nothing else
let row = new El("div");
appendRejectControl(doc, row, opts());
assert.equal(row.children.length, 1);
assert.equal(row.children[0].textContent, "reject");
row.children[0].listeners.click();
assert.deepEqual(calls.pop(), ["toggle"]);

// open with no text: the note box is there, keyed, and "send" is off
row = new El("div");
appendRejectControl(doc, row, opts({ open: true }));
const box = find(row, (e) => e.className === "note-box");
assert.ok(box, "an open control has a note box");
assert.deepEqual(calls.pop(), ["focus", "reject:T-1:4"]);
let send = find(row, (e) => e.textContent === "send");
assert.equal(send.disabled, true, "the note is mandatory");
const area = find(row, (e) => e.tag === "textarea");
area.listeners.input({ target: { value: "  " } });
assert.equal(send.disabled, true, "a blank note stays refused");
area.listeners.input({ target: { value: "wrong" } });
assert.equal(send.disabled, false);
assert.deepEqual(calls.pop(), ["input", "wrong"]);

// with text, send is on and posts; cancel cancels; an error shows
row = new El("div");
appendRejectControl(doc, row, opts({ open: true, text: "wrong", error: "refused" }));
send = find(row, (e) => e.textContent === "send");
assert.equal(send.disabled, false);
send.listeners.click();
assert.deepEqual(calls.pop(), ["send"]);
find(row, (e) => e.textContent === "cancel").listeners.click();
assert.deepEqual(calls.pop(), ["cancel"]);
assert.equal(find(row, (e) => e.className === "move-error").textContent, "refused");

// pending: the button says so and is off
row = new El("div");
appendRejectControl(doc, row, opts({ open: true, text: "wrong", pending: true }));
const busy = find(row, (e) => e.textContent === "running…");
assert.ok(busy && busy.disabled);
console.log("ok");
