// label_filter.js: the header's own label filter (ACS-131) — a name added
// with (+), its values picked in a dropdown (OR within a name, AND across
// names), removed with its own ×. Kept apart from app.js, the same as
// workflow_collapse.js, because none of this touches the DOM: a filter is a
// Map<name, Set<value>>, in the order its names were added (the chip
// order), and every function here is pure, so [taskMatchesLabelFilter] and
// the URL round-trip can run under node with no browser at all (see
// ../label_filter_test.mjs, run by TestLabelFilter in label_filter_test.go).

// taskMatchesLabelFilter reports whether task carries, for every name in
// filter, a value among that name's own selected set (an OR within the
// name, an AND across names — the same as `acs list --label` repeated). An
// empty filter matches everything; a name whose own selected set is empty
// matches nothing at all (the OR of nothing), regardless of what task
// carries; a name filter carries that task does not have also fails it.
export function taskMatchesLabelFilter(task, filter) {
  const labels = (task && task.labels) || {};
  for (const [name, values] of filter) {
    if (!values || values.size === 0) return false;
    const v = labels[name];
    if (v === undefined || !values.has(v)) return false;
  }
  return true;
}

// filterNeedsYou applies filter to the "Needs you" view: an item that
// names a task (a waiting item, a silent one, a question, an owned task) whose task in
// tasks does not match leaves its section; an unwatched item names no
// task and always stays. It returns the narrowed view and how many items
// it dropped. The input view is not changed, and an empty filter returns
// it as it is.
export function filterNeedsYou(view, tasks, filter) {
  if (!view || !filter || filter.size === 0) return { view, hidden: 0 };
  const byID = new Map((tasks || []).map((t) => [t.id, t]));
  let hidden = 0;
  const keep = (items) =>
    (items || []).filter((item) => {
      const ok = taskMatchesLabelFilter(byID.get(item.id), filter);
      if (!ok) hidden++;
      return ok;
    });
  return {
    view: { ...view, waiting: keep(view.waiting), silent: keep(view.silent), questions: keep(view.questions), needs: keep(view.needs) },
    hidden,
  };
}

// boardLabelNames returns every distinct label name across tasks, sorted —
// the union [availableFilterNames] narrows to what the (+) menu offers.
export function boardLabelNames(tasks) {
  const set = new Set();
  for (const t of tasks || []) {
    for (const name of Object.keys((t && t.labels) || {})) set.add(name);
  }
  return [...set].sort();
}

// boardLabelValues returns every distinct value name carries across tasks,
// sorted: the values currently on the board, before [dropdownValues] adds
// back any stale selected one that has since disappeared.
export function boardLabelValues(tasks, name) {
  const set = new Set();
  for (const t of tasks || []) {
    const v = ((t && t.labels) || {})[name];
    if (v !== undefined) set.add(v);
  }
  return [...set].sort();
}

// availableFilterNames returns the names the (+) menu offers: every name on
// the board that filter does not already carry.
export function availableFilterNames(tasks, filter) {
  return boardLabelNames(tasks).filter((n) => !filter.has(n));
}

// dropdownValues returns the values a chip's own dropdown lists for name:
// the union of what the board currently carries and selected — a value
// selected has since disappeared from the board stays listed, marked
// present:false, so a link stays meaningful and the dropdown can grey it —
// sorted by value.
export function dropdownValues(tasks, name, selected) {
  const present = new Set(boardLabelValues(tasks, name));
  const all = new Set(present);
  for (const v of selected || []) all.add(v);
  return [...all].sort().map((value) => ({ value, present: present.has(value) }));
}

// narrowDropdownValues narrows values (dropdownValues's own return shape) to
// those whose own value contains query, case-insensitively; an empty (or
// whitespace-only) query leaves values as given — the search box a
// dropdown of more than ten values shows above its list.
export function narrowDropdownValues(values, query) {
  const q = (query || "").trim().toLowerCase();
  if (!q) return values;
  return values.filter((v) => v.value.toLowerCase().includes(q));
}

// withAllSelected returns selected with every value of listedValues added —
// "select all", which acts only on the dropdown's own listed (possibly
// narrowed) values, never on a selected value the narrowing hides.
export function withAllSelected(selected, listedValues) {
  const next = new Set(selected);
  for (const v of listedValues) next.add(v);
  return next;
}

// withNoneSelected is "deselect all", [withAllSelected]'s own opposite.
export function withNoneSelected(selected, listedValues) {
  const next = new Set(selected);
  for (const v of listedValues) next.delete(v);
  return next;
}

// labelChipSummary is the text a chip shows beside its own name: "all" once
// every listed value is selected (dropdownValues's own full list, before
// any search narrows it — a stale, greyed value counts too), the selected
// values themselves, sorted, when there are at most three (including
// none, so a name with nothing selected reads "0 of N" instead of blank),
// or "n of m" once there are more.
export function labelChipSummary(selected, dropdownVals) {
  const total = dropdownVals.length;
  const n = selected.size;
  if (total > 0 && n === total) return "all";
  if (n > 0 && n <= 3) return [...selected].sort().join(", ");
  return `${n} of ${total}`;
}

// encodeLabelFilterParams returns filter as the repeated "label" query
// values this page's own URL keeps it in: one "name:v1,v2" string per name,
// in filter's own order, each value individually encodeURIComponent'd and
// joined with a literal comma — so a value that itself contains a comma or
// a colon round-trips through [decodeLabelFilterParams] unambiguously. The
// caller appends each string under the same "label" key
// (URLSearchParams.append), whose own encoding on top of this is exactly
// what getAll() undoes on the way back in.
export function encodeLabelFilterParams(filter) {
  const parts = [];
  for (const [name, values] of filter) {
    parts.push(`${name}:${[...values].map(encodeURIComponent).join(",")}`);
  }
  return parts;
}

// decodeLabelFilterParams is [encodeLabelFilterParams]'s own inverse: parts
// is what URLSearchParams.getAll("label") already gives back (one decode
// pass undone), each "name:v1,v2" split on its first ":" for the name, then
// its own remainder on "," for the values, each decodeURIComponent'd back
// to the value it was. A part with no ":" at all is not one of ours, and is
// skipped rather than guessed at.
export function decodeLabelFilterParams(parts) {
  const filter = new Map();
  for (const part of parts || []) {
    const i = part.indexOf(":");
    if (i < 0) continue;
    const name = part.slice(0, i);
    const rest = part.slice(i + 1);
    const values = rest === "" ? [] : rest.split(",").map((v) => decodeURIComponent(v));
    filter.set(name, new Set(values));
  }
  return filter;
}
