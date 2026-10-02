import assert from "node:assert/strict";
import { attachCopyButtons } from "./static/copy_button.js";

class El {
  constructor(tag, text = "") {
    this.tag = tag;
    this.children = [];
    this.attrs = {};
    this.listeners = {};
    this.classes = new Set();
    this.textContent = text;
    this.className = "";
    this.classList = { add: (c) => this.classes.add(c) };
  }
  appendChild(c) { this.children.push(c); return c; }
  setAttribute(k, v) { this.attrs[k] = v; }
  addEventListener(e, f) { this.listeners[e] = f; }
  all(pred, out = []) { for (const c of this.children) { if (pred(c)) out.push(c); c.all(pred, out); } return out; }
  querySelectorAll(sel) { return this.all((e) => e.tag === sel); }
  querySelector(sel) {
    if (sel === "code") return this.all((e) => e.tag === "code")[0] || null;
    if (sel === ".copy-btn") return this.all((e) => e.className === "copy-btn")[0] || null;
    return null;
  }
}

function block(text) {
  const root = new El("div");
  const pre = root.appendChild(new El("pre"));
  pre.appendChild(new El("code", text));
  root.appendChild(new El("code", "inline"));
  return root;
}

const timers = [];
const written = [];
const selected = [];
const env = (clipboard) => ({
  createElement: (t) => new El(t),
  clipboard,
  selectText: (n) => selected.push(n.textContent),
  setTimeout: (f, ms) => timers.push({ f, ms }),
});

let root = block("acs move ACS-1 review");
const ok = env({ writeText: async (t) => { written.push(t); } });
attachCopyButtons(root, ok);
attachCopyButtons(root, ok);
let btns = root.all((e) => e.className === "copy-btn");
assert.equal(btns.length, 1, "one button for a block, and none for inline code");
assert.equal(btns[0].textContent, "copy");
await btns[0].listeners.click();
assert.deepEqual(written, ["acs move ACS-1 review"]);
assert.equal(btns[0].textContent, "copied");
assert.equal(timers[0].ms, 2000);
timers[0].f();
assert.equal(btns[0].textContent, "copy");

root = block("path/one\npath/two");
attachCopyButtons(root, env({ writeText: async () => { throw new Error("denied"); } }));
btns = root.all((e) => e.className === "copy-btn");
await btns[0].listeners.click();
assert.deepEqual(selected, ["path/one\npath/two"]);
assert.equal(btns[0].textContent, "copy");

root = block("x");
attachCopyButtons(root, env(undefined));
await root.all((e) => e.className === "copy-btn")[0].listeners.click();
assert.equal(selected.length, 2, "no clipboard at all falls back to selecting");
console.log("ok");
