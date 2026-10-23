// label_filter_test.mjs checks static/label_filter.js, the header's filter
// (ACS-131, ACS-177): matching (OR within a property, AND across
// properties), the fixed properties and their values, the dropdown's own
// value list and summary, select all/deselect all, the id paste, and the URL
// round-trip. None of it touches the DOM, so it runs directly under node —
// see TestLabelFilter, which shells out to it.

import assert from "node:assert/strict";
import {
  taskMatchesFilter,
  taskPropertyValue,
  filterNeedsYou,
  needsYouIDs,
  boardLabelNames,
  boardPropertyValues,
  availableFilterKeys,
  dropdownValues,
  narrowDropdownValues,
  idsFromPaste,
  withAllSelected,
  withNoneSelected,
  chipSummary,
  encodeFilterParams,
  decodeFilterParams,
  labelKey,
  propertyTitle,
} from "./static/label_filter.js";

function filterOf(entries) {
  return new Map(entries.map(([key, values]) => [key, new Set(values)]));
}

const L = labelKey;

// --- taskMatchesFilter: labels ------------------------------------------------

assert.equal(taskMatchesFilter({ labels: {} }, filterOf([])), true);
assert.equal(taskMatchesFilter({ labels: { a: "x" } }, filterOf([])), true);

// OR within a property.
{
  const f = filterOf([[L("prio"), ["high", "low"]]]);
  assert.equal(taskMatchesFilter({ labels: { prio: "high" } }, f), true);
  assert.equal(taskMatchesFilter({ labels: { prio: "low" } }, f), true);
  assert.equal(taskMatchesFilter({ labels: { prio: "med" } }, f), false);
}

// AND across properties.
{
  const f = filterOf([
    [L("a"), ["x"]],
    [L("b"), ["y"]],
  ]);
  assert.equal(taskMatchesFilter({ labels: { a: "x", b: "y" } }, f), true);
  assert.equal(taskMatchesFilter({ labels: { a: "x" } }, f), false, "missing b must fail it");
  assert.equal(taskMatchesFilter({ labels: { a: "x", b: "z" } }, f), false);
}

// A property with no value selected matches no task at all.
{
  const f = filterOf([[L("a"), []]]);
  assert.equal(taskMatchesFilter({ labels: { a: "x" } }, f), false);
  assert.equal(taskMatchesFilter({ labels: {} }, f), false);
  assert.equal(taskMatchesFilter({ id: "T-1" }, filterOf([["status", []]])), false);
}

assert.equal(taskMatchesFilter({}, filterOf([[L("a"), ["x"]]])), false);

// --- the fixed properties ------------------------------------------------------

{
  const t = { id: "T-1", status: "draft", category: "todo", type: "bug", workflow: "delivery", priority: 2 };
  const needs = new Set(["T-1"]);
  assert.equal(taskPropertyValue(t, "id", needs), "T-1");
  assert.equal(taskPropertyValue(t, "status", needs), "draft");
  assert.equal(taskPropertyValue(t, "category", needs), "todo");
  assert.equal(taskPropertyValue(t, "type", needs), "bug");
  assert.equal(taskPropertyValue(t, "workflow", needs), "delivery");
  assert.equal(taskPropertyValue(t, "priority", needs), "2");
  assert.equal(taskPropertyValue(t, "needs-you", needs), "yes");
  assert.equal(taskPropertyValue(t, "needs-you", new Set()), "no");
  assert.equal(taskPropertyValue({ ...t, priority: undefined }, "priority", needs), "none");
  assert.equal(taskPropertyValue({ ...t, priority: null }, "priority", needs), "none");
  assert.equal(taskPropertyValue({ ...t, category: "done" }, "category", needs), "finished");
  assert.equal(taskPropertyValue(t, L("team"), needs), undefined);
}

// A priority of 0 is a priority, not none.
assert.equal(taskPropertyValue({ priority: 0 }, "priority"), "0");

// Fixed properties combine with labels as an AND.
{
  const f = filterOf([
    ["status", ["draft"]],
    ["type", ["bug"]],
  ]);
  assert.equal(taskMatchesFilter({ status: "draft", type: "bug" }, f), true);
  assert.equal(taskMatchesFilter({ status: "draft", type: "feature" }, f), false);
  assert.equal(taskMatchesFilter({ status: "new", type: "bug" }, f), false);
}

// --- boardPropertyValues -------------------------------------------------------

const tasks = [
  { id: "T-2", status: "new", category: "todo", type: "bug", workflow: "delivery", priority: 3, labels: { area: "web", prio: "high" } },
  { id: "T-10", status: "new", category: "todo", type: "ops", workflow: "operations", labels: { area: "cli" } },
  { id: "T-9", status: "parked", category: "frozen", type: "bug", workflow: "delivery", priority: 1, labels: {} },
];

assert.deepEqual(boardPropertyValues(tasks, "id"), ["T-10", "T-9", "T-2"], "newest first, numerically");
assert.deepEqual(boardPropertyValues(tasks, "status"), ["new", "parked"], "one entry per name");
assert.deepEqual(boardPropertyValues(tasks, "category"), ["todo", "active", "frozen", "finished"]);
assert.deepEqual(boardPropertyValues(tasks, "type"), ["bug", "ops"]);
assert.deepEqual(boardPropertyValues(tasks, "workflow"), ["delivery", "operations"]);
assert.deepEqual(boardPropertyValues(tasks, "needs-you"), ["yes", "no"]);
assert.deepEqual(boardPropertyValues(tasks, "priority"), ["1", "3", "none"], "ascending, none last");
assert.deepEqual(boardPropertyValues(tasks, L("area")), ["cli", "web"]);
assert.deepEqual(boardPropertyValues(tasks, L("missing")), []);

assert.deepEqual(boardLabelNames(tasks), ["area", "prio"]);
assert.deepEqual(boardLabelNames([]), []);

// --- availableFilterKeys: the fixed ones first, then the labels ----------------

assert.deepEqual(availableFilterKeys(tasks, filterOf([])), [
  "id",
  "status",
  "category",
  "type",
  "workflow",
  "needs-you",
  "priority",
  "label:area",
  "label:prio",
]);
assert.deepEqual(availableFilterKeys(tasks, filterOf([["status", ["new"]], [L("area"), ["web"]]])), [
  "id",
  "category",
  "type",
  "workflow",
  "needs-you",
  "priority",
  "label:prio",
]);
assert.equal(propertyTitle("label:area"), "area");
assert.equal(propertyTitle("status"), "status");

// --- dropdownValues: a stale selected value stays listed, greyed ---------------

assert.deepEqual(dropdownValues(tasks, L("area"), new Set(["web"])), [
  { value: "cli", present: true },
  { value: "web", present: true },
]);
assert.deepEqual(dropdownValues(tasks, L("area"), new Set(["web", "gone"])), [
  { value: "cli", present: true },
  { value: "web", present: true },
  { value: "gone", present: false },
]);
assert.deepEqual(dropdownValues(tasks, "id", new Set(["T-77"])).at(-1), { value: "T-77", present: false });

// --- narrowDropdownValues -------------------------------------------------------

const values = [
  { value: "alpha", present: true },
  { value: "beta", present: true },
  { value: "gamma", present: false },
];
assert.deepEqual(narrowDropdownValues(values, ""), values);
assert.deepEqual(narrowDropdownValues(values, "  "), values);
assert.deepEqual(narrowDropdownValues(values, "AL"), [{ value: "alpha", present: true }]);

// --- idsFromPaste ---------------------------------------------------------------

{
  const known = ["T-1", "T-2", "T-3"];
  assert.deepEqual(idsFromPaste("T-1, T-3", known), ["T-1", "T-3"]);
  assert.deepEqual(idsFromPaste("T-1 T-2\nT-3", known), ["T-1", "T-2", "T-3"]);
  assert.deepEqual(idsFromPaste("T-1,T-99,T-2", known), ["T-1", "T-2"], "unknown ids are ignored");
  assert.equal(idsFromPaste("T-1", known), null, "one item is a search query");
  assert.equal(idsFromPaste("", known), null);
  assert.equal(idsFromPaste("T-1,", known), null, "a trailing comma is not an item");
  assert.deepEqual(idsFromPaste("T-98 T-99", known), [], "two items, none known");
}

// --- withAllSelected / withNoneSelected: only the listed values ----------------

{
  const selected = new Set(["kept"]);
  const listed = ["alpha", "beta"];
  assert.deepEqual(withAllSelected(selected, listed), new Set(["kept", "alpha", "beta"]));
  assert.deepEqual(withNoneSelected(new Set(["kept", "alpha"]), listed), new Set(["kept"]));
}

// --- chipSummary ---------------------------------------------------------------

const all3 = [
  { value: "a", present: true },
  { value: "b", present: true },
  { value: "c", present: true },
];
assert.equal(chipSummary(new Set(["a", "b", "c"]), all3), "all");
assert.equal(chipSummary(new Set(["b", "a"]), all3), "a, b", "sorted, not selection order");
assert.equal(chipSummary(new Set(), all3), "0 of 3");
const many = Array.from({ length: 6 }, (_, i) => ({ value: `v${i}`, present: true }));
assert.equal(chipSummary(new Set(["v0", "v1", "v2", "v3"]), many), "4 of 6");

// --- encodeFilterParams / decodeFilterParams: the URL round-trip ---------------

function roundTrip(filter) {
  const params = new URLSearchParams();
  for (const [k, v] of encodeFilterParams(filter)) params.append(k, v);
  return decodeFilterParams(new URLSearchParams(params.toString()));
}

function assertFilterEqual(actual, expected) {
  assert.deepEqual(
    [...actual].map(([n, v]) => [n, [...v].sort()]),
    [...expected].map(([n, v]) => [n, [...v].sort()])
  );
}

{
  const f = filterOf([
    [L("area"), ["cli", "web"]],
    [L("prio"), ["high"]],
  ]);
  assertFilterEqual(roundTrip(f), f);
}

// Fixed properties and labels keep the order they were added in.
{
  const f = filterOf([
    ["status", ["new"]],
    [L("team"), ["a"]],
    ["priority", ["1", "none"]],
  ]);
  assert.deepEqual(encodeFilterParams(f), [
    ["status", "new"],
    ["label", "team:a"],
    ["priority", "1,none"],
  ]);
  assertFilterEqual(roundTrip(f), f);
  assert.deepEqual([...roundTrip(f).keys()], ["status", "label:team", "priority"]);
}

// An empty selection round-trips as an empty set, not a single empty value.
assert.equal(roundTrip(filterOf([[L("area"), []]])).get(L("area")).size, 0);
assert.equal(roundTrip(filterOf([["status", []]])).get("status").size, 0);

// A value with a comma or a colon survives the round trip.
{
  const f = filterOf([[L("area"), ["a,b", "c:d", "plain"]]]);
  assertFilterEqual(roundTrip(f), f);
}

// A link of the earlier format keeps working.
assertFilterEqual(decodeFilterParams([["label", "team:a,b"]]), filterOf([[L("team"), ["a", "b"]]]));

// What is not the filter's is skipped.
assert.equal(decodeFilterParams([["label", "noColonAtAll"]]).size, 0);
assert.equal(decodeFilterParams([["view", "workflows"], ["group", "x"]]).size, 0);

// --- filterNeedsYou ---------------------------------------------------------------

{
  const tasks = [
    { id: "T-1", labels: { area: "cli" } },
    { id: "T-2", labels: { area: "web" } },
  ];
  const view = {
    waiting: [{ id: "T-1" }, { id: "T-2" }],
    unwatched: [{ agent: "dev" }],
    questions: [{ id: "T-1" }, { id: "T-2" }],
    needs: [{ id: "T-2" }],
    assumptions: [{ id: "T-2" }],
  };
  const r = filterNeedsYou(view, tasks, filterOf([[L("area"), ["cli"]]]));
  assert.equal(r.hidden, 4, "T-2's waiting item, question, owned task and assumption");
  assert.deepEqual(r.view.assumptions, []);
  assert.deepEqual(r.view.waiting, [{ id: "T-1" }]);
  assert.deepEqual(r.view.questions, [{ id: "T-1" }]);
  assert.deepEqual(r.view.needs, []);
  assert.deepEqual(r.view.unwatched, view.unwatched, "unwatched items always show");
  assert.equal(view.waiting.length, 2, "the input view is not changed");

  const none = filterNeedsYou(view, tasks, filterOf([]));
  assert.equal(none.hidden, 0);
  assert.equal(none.view, view);

  const all = filterNeedsYou(view, tasks, filterOf([[L("area"), ["cli", "web"]]]));
  assert.equal(all.hidden, 0, "nothing hidden when every task matches");

  // needs-you reads the whole view, so a task with an item is yes.
  const yes = filterNeedsYou(view, tasks, filterOf([["needs-you", ["yes"]]]));
  assert.equal(yes.hidden, 0);
}

// --- needsYouIDs -------------------------------------------------------------------

assert.deepEqual(
  needsYouIDs({
    waiting: [{ id: "A" }],
    silent: [{ id: "B" }],
    needs: [{ id: "C" }],
    questions: [{ id: "D" }],
    assumptions: [{ id: "E" }],
    unwatched: [{ agent: "dev" }],
  }),
  new Set(["A", "B", "C", "D", "E"])
);
assert.equal(needsYouIDs(null).size, 0);

console.log("label_filter_test.mjs: ok");
