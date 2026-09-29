// label_filter_test.mjs checks static/label_filter.js, the header's own
// label filter (ACS-131): matching (OR within a name, AND across names),
// the dropdown's own value list and summary, select all/deselect all, and
// the URL round-trip. None of it touches the DOM, so it runs directly under
// node — see TestLabelFilter, which shells out to it.

import assert from "node:assert/strict";
import {
  taskMatchesLabelFilter,
  filterNeedsYou,
  boardLabelNames,
  boardLabelValues,
  availableFilterNames,
  dropdownValues,
  narrowDropdownValues,
  withAllSelected,
  withNoneSelected,
  labelChipSummary,
  encodeLabelFilterParams,
  decodeLabelFilterParams,
} from "./static/label_filter.js";

function filterOf(entries) {
  return new Map(entries.map(([name, values]) => [name, new Set(values)]));
}

// --- taskMatchesLabelFilter -------------------------------------------------

// An empty filter matches everything.
assert.equal(taskMatchesLabelFilter({ labels: {} }, filterOf([])), true);
assert.equal(taskMatchesLabelFilter({ labels: { a: "x" } }, filterOf([])), true);

// OR within a name: any one of the selected values of that name matches.
{
  const f = filterOf([["prio", ["high", "low"]]]);
  assert.equal(taskMatchesLabelFilter({ labels: { prio: "high" } }, f), true);
  assert.equal(taskMatchesLabelFilter({ labels: { prio: "low" } }, f), true);
  assert.equal(taskMatchesLabelFilter({ labels: { prio: "med" } }, f), false);
}

// AND across names: every name in the filter must match its own task label.
{
  const f = filterOf([
    ["a", ["x"]],
    ["b", ["y"]],
  ]);
  assert.equal(taskMatchesLabelFilter({ labels: { a: "x", b: "y" } }, f), true);
  assert.equal(taskMatchesLabelFilter({ labels: { a: "x" } }, f), false, "missing b must fail it");
  assert.equal(taskMatchesLabelFilter({ labels: { a: "x", b: "z" } }, f), false, "wrong value of b must fail it");
}

// A name with no value selected matches no task at all (the OR of nothing).
{
  const f = filterOf([["a", []]]);
  assert.equal(taskMatchesLabelFilter({ labels: { a: "x" } }, f), false);
  assert.equal(taskMatchesLabelFilter({ labels: {} }, f), false);
}

// A name the filter carries that the task does not have fails it.
{
  const f = filterOf([["a", ["x"]]]);
  assert.equal(taskMatchesLabelFilter({ labels: { b: "x" } }, f), false);
  assert.equal(taskMatchesLabelFilter({ labels: {} }, f), false);
}

// A task with no labels object at all is read the same as {}.
assert.equal(taskMatchesLabelFilter({}, filterOf([["a", ["x"]]])), false);
assert.equal(taskMatchesLabelFilter({}, filterOf([])), true);

// --- boardLabelNames / boardLabelValues / availableFilterNames -------------

const tasks = [
  { id: "T-1", labels: { area: "web", prio: "high" } },
  { id: "T-2", labels: { area: "cli" } },
  { id: "T-3", labels: {} },
];

assert.deepEqual(boardLabelNames(tasks), ["area", "prio"]);
assert.deepEqual(boardLabelNames([]), []);
assert.deepEqual(boardLabelValues(tasks, "area"), ["cli", "web"]);
assert.deepEqual(boardLabelValues(tasks, "missing"), []);

assert.deepEqual(availableFilterNames(tasks, filterOf([])), ["area", "prio"]);
assert.deepEqual(availableFilterNames(tasks, filterOf([["area", ["web"]]])), ["prio"]);

// --- dropdownValues: a stale selected value stays listed, greyed ----------

assert.deepEqual(dropdownValues(tasks, "area", new Set(["web"])), [
  { value: "cli", present: true },
  { value: "web", present: true },
]);
assert.deepEqual(dropdownValues(tasks, "area", new Set(["web", "gone"])), [
  { value: "cli", present: true },
  { value: "gone", present: false },
  { value: "web", present: true },
]);

// --- narrowDropdownValues ---------------------------------------------------

const values = [
  { value: "alpha", present: true },
  { value: "beta", present: true },
  { value: "gamma", present: false },
];
assert.deepEqual(narrowDropdownValues(values, ""), values);
assert.deepEqual(narrowDropdownValues(values, "  "), values);
assert.deepEqual(narrowDropdownValues(values, "AL"), [{ value: "alpha", present: true }]);
assert.deepEqual(narrowDropdownValues(values, "a"), values); // every value here contains "a"

// --- withAllSelected / withNoneSelected: only the listed values ------------

{
  const selected = new Set(["kept"]);
  const listed = ["alpha", "beta"];
  assert.deepEqual(withAllSelected(selected, listed), new Set(["kept", "alpha", "beta"]));
  assert.deepEqual(withNoneSelected(new Set(["kept", "alpha"]), listed), new Set(["kept"]));
}

// --- labelChipSummary --------------------------------------------------------

const all3 = [
  { value: "a", present: true },
  { value: "b", present: true },
  { value: "c", present: true },
];
assert.equal(labelChipSummary(new Set(["a", "b", "c"]), all3), "all");
assert.equal(labelChipSummary(new Set(["b", "a"]), all3), "a, b", "sorted, not selection order");
assert.equal(labelChipSummary(new Set(), all3), "0 of 3");
const many = Array.from({ length: 6 }, (_, i) => ({ value: `v${i}`, present: true }));
assert.equal(labelChipSummary(new Set(["v0", "v1", "v2", "v3"]), many), "4 of 6");

// --- encodeLabelFilterParams / decodeLabelFilterParams: the URL round-trip -

function roundTrip(filter) {
  return decodeLabelFilterParams(encodeLabelFilterParams(filter));
}

function assertFilterEqual(actual, expected) {
  assert.deepEqual(
    [...actual].map(([n, v]) => [n, [...v].sort()]),
    [...expected].map(([n, v]) => [n, [...v].sort()])
  );
}

// A simple filter round-trips as itself.
{
  const f = filterOf([
    ["area", ["cli", "web"]],
    ["prio", ["high"]],
  ]);
  assertFilterEqual(roundTrip(f), f);
}

// An empty selection round-trips as an empty set, not a single empty value.
{
  const f = filterOf([["area", []]]);
  const decoded = roundTrip(f);
  assert.equal(decoded.get("area").size, 0);
}

// A value with a comma or a colon (label values may carry any non-blank
// text) survives the round trip unambiguous with the "name:v1,v2" format.
{
  const f = filterOf([["area", ["a,b", "c:d", "plain"]]]);
  assertFilterEqual(roundTrip(f), f);
}

// decodeLabelFilterParams skips a part with no ":" at all rather than guess.
assert.equal(decodeLabelFilterParams(["noColonAtAll"]).size, 0);

// --- filterNeedsYou ---------------------------------------------------------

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
  const r = filterNeedsYou(view, tasks, filterOf([["area", ["cli"]]]));
  assert.equal(r.hidden, 3, "T-2's waiting item, question and owned task");
  assert.deepEqual(r.view.waiting, [{ id: "T-1" }]);
  assert.deepEqual(r.view.questions, [{ id: "T-1" }]);
  assert.deepEqual(r.view.needs, []);
  assert.deepEqual(r.view.unwatched, view.unwatched, "unwatched items always show");
  assert.equal(view.waiting.length, 2, "the input view is not changed");

  const none = filterNeedsYou(view, tasks, filterOf([]));
  assert.equal(none.hidden, 0);
  assert.equal(none.view, view);

  const all = filterNeedsYou(view, tasks, filterOf([["area", ["cli", "web"]]]));
  assert.equal(all.hidden, 0, "nothing hidden when every task matches");
}

console.log("ok");
