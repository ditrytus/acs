import assert from "node:assert/strict";
import { applyDoneSelection, renderDoneList, sortDoneNewestFirst } from "./static/done_list.js";

class El {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.dataset = {};
    this.attrs = {};
    this.listeners = {};
    this.classes = new Set();
    this.parent = null;
    this.open = false;
    this.textContent = "";
    this.classList = {
      add: (c) => this.classes.add(c),
      toggle: (c, on) => (on ? this.classes.add(c) : this.classes.delete(c)),
    };
  }
  set className(v) { this.classes = new Set(v.split(" ")); }
  get className() { return [...this.classes].join(" "); }
  appendChild(c) { c.parent = this; this.children.push(c); return c; }
  setAttribute(k, v) { this.attrs[k] = v; }
  addEventListener(e, f) { this.listeners[e] = f; }
  closest(tag) { for (let e = this; e; e = e.parent) if (e.tag === tag) return e; return null; }
  all(pred, out = []) { for (const c of this.children) { if (pred(c)) out.push(c); c.all(pred, out); } return out; }
  querySelectorAll() { return this.all((e) => e.dataset.doneId !== undefined); }
}
const doc = { createElement: (t) => new El(t), createTextNode: (t) => Object.assign(new El("#text"), { textContent: t }) };
const emojiPrefix = (e) => (e ? `${e} ` : "");

const tasks = [
  { id: "ACS-1", title: "old", since: "2026-10-01T10:00:00Z" },
  { id: "ACS-3", title: "new", since: "2026-10-01T12:00:00Z", emoji: "📜" },
  { id: "ACS-2", title: "mid", since: "2026-10-01T11:00:00Z" },
  { id: "ACS-9", title: "tie-low", since: "2026-10-01T09:00:00Z" },
  { id: "ACS-10", title: "tie-high", since: "2026-10-01T09:00:00Z" },
];
assert.deepEqual(sortDoneNewestFirst(tasks).map((t) => t.id), ["ACS-3", "ACS-2", "ACS-1", "ACS-10", "ACS-9"]);

const clicks = [];
const mk = (selectedId, open = false) =>
  renderDoneList(doc, tasks, { selectedId, open, emojiPrefix, onClick: (id) => clicks.push(id), onToggle() {} });

let d = mk(null);
assert.equal(d.open, false);
const links = d.querySelectorAll();
assert.deepEqual(links.map((l) => l.dataset.doneId), ["ACS-3", "ACS-2", "ACS-1", "ACS-10", "ACS-9"]);
assert.ok(links.every((l) => l.classes.has("needs-task-link")));
const li = links[0].parent;
assert.equal(li.children[0].textContent, "📜 ");
assert.equal(li.children[2].textContent, " — new");
links[1].listeners.click();
assert.deepEqual(clicks, ["ACS-2"]);

d = mk("ACS-1");
assert.equal(d.open, true);
assert.deepEqual(d.querySelectorAll().filter((l) => l.classes.has("selected")).map((l) => l.dataset.doneId), ["ACS-1"]);
assert.equal(mk(null, true).open, true);

d = mk(null);
applyDoneSelection(d, "ACS-2");
assert.equal(d.open, true);
assert.equal(d.querySelectorAll().filter((l) => l.classes.has("selected")).length, 1);
applyDoneSelection(d, null);
assert.equal(d.querySelectorAll().filter((l) => l.classes.has("selected")).length, 0);
