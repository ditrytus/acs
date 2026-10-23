// label_filter.js: the header's filter (ACS-131, ACS-177) — a property added
// with (+), its values picked in a dropdown (OR within a property, AND
// across properties), removed with its own ×. Kept apart from app.js, the
// same as workflow_collapse.js, because none of this touches the DOM: a
// filter is a Map<key, Set<value>>, in the order its properties were added
// (the chip order), and every function here is pure, so [taskMatchesFilter]
// and the URL round-trip can run under node with no browser at all (see
// ../label_filter_test.mjs, run by TestLabelFilter in label_filter_test.go).
//
// A property key is one of [FIXED_PROPERTIES], or "label:NAME" for the label
// NAME. Every value is a string; the category "done" reads "finished", and a
// task with no priority reads "none".

export const FIXED_PROPERTIES = ["id", "status", "category", "type", "workflow", "needs-you", "priority"];

const CATEGORIES = ["todo", "active", "frozen", "finished"];
const LABEL_PREFIX = "label:";

// labelKey returns the property key of the label name.
export function labelKey(name) {
  return LABEL_PREFIX + name;
}

// isLabelKey reports whether key is a label's property key.
export function isLabelKey(key) {
  return key.startsWith(LABEL_PREFIX);
}

// propertyTitle is the text a chip and the (+) menu show for key: the label's
// name, or the fixed property's own name.
export function propertyTitle(key) {
  return isLabelKey(key) ? key.slice(LABEL_PREFIX.length) : key;
}

// needsYouIDs returns the ids of the tasks some item of view names: a waiting
// item, a silent one, a task that needs a decision, a question, an
// assumption. An unwatched item names an agent type, not a task.
export function needsYouIDs(view) {
  const ids = new Set();
  if (!view) return ids;
  for (const kind of ["waiting", "silent", "needs", "questions", "assumptions"]) {
    for (const item of view[kind] || []) ids.add(item.id);
  }
  return ids;
}

// taskPropertyValue returns the value task has for key, or undefined for a
// label the task does not carry. needs is [needsYouIDs]'s set.
export function taskPropertyValue(task, key, needs) {
  if (!task) return undefined;
  if (isLabelKey(key)) return (task.labels || {})[key.slice(LABEL_PREFIX.length)];
  switch (key) {
    case "id":
      return task.id;
    case "status":
      return task.status;
    case "category":
      return task.category === "done" ? "finished" : task.category;
    case "type":
      return task.type;
    case "workflow":
      return task.workflow;
    case "needs-you":
      return needs && needs.has(task.id) ? "yes" : "no";
    case "priority":
      return task.priority === undefined || task.priority === null ? "none" : String(task.priority);
    default:
      return undefined;
  }
}

// taskMatchesFilter reports whether task has, for every key in filter, a
// value among that key's own selected set (an OR within the property, an AND
// across properties). An empty filter matches everything; a key whose
// selected set is empty matches nothing at all (the OR of nothing); a label
// the task does not carry fails it too.
export function taskMatchesFilter(task, filter, needs) {
  for (const [key, values] of filter) {
    if (!values || values.size === 0) return false;
    const v = taskPropertyValue(task, key, needs);
    if (v === undefined || !values.has(v)) return false;
  }
  return true;
}

// filterNeedsYou applies filter to the "Needs you" view: an item that
// names a task (a waiting item, a silent one, a question, an assumption, an
// owned task) whose task in tasks does not match leaves its section; an
// unwatched item names no task and always stays. It returns the narrowed
// view and how many items it dropped. The input view is not changed, and an
// empty filter returns it as it is. The needs-you property is read from the
// whole view, not the narrowed one.
export function filterNeedsYou(view, tasks, filter) {
  if (!view || !filter || filter.size === 0) return { view, hidden: 0 };
  const byID = new Map((tasks || []).map((t) => [t.id, t]));
  const needs = needsYouIDs(view);
  let hidden = 0;
  const keep = (items) =>
    (items || []).filter((item) => {
      const ok = taskMatchesFilter(byID.get(item.id), filter, needs);
      if (!ok) hidden++;
      return ok;
    });
  return {
    view: {
      ...view,
      waiting: keep(view.waiting),
      silent: keep(view.silent),
      questions: keep(view.questions),
      needs: keep(view.needs),
      assumptions: keep(view.assumptions),
    },
    hidden,
  };
}

// idOrder sorts task ids newest first: by the number after the last "-",
// then by the whole id.
function idOrder(a, b) {
  const n = (id) => Number(id.slice(id.lastIndexOf("-") + 1));
  const d = n(b) - n(a);
  return Number.isNaN(d) || d === 0 ? (a < b ? 1 : a > b ? -1 : 0) : d;
}

// boardPropertyValues returns every value key has across tasks, in the order
// its dropdown lists them: ids newest first, categories in their own order,
// needs-you as yes then no, priorities ascending with none last, anything
// else sorted.
export function boardPropertyValues(tasks, key, needs) {
  if (key === "category") return [...CATEGORIES];
  if (key === "needs-you") return ["yes", "no"];
  const set = new Set();
  for (const t of tasks || []) {
    const v = taskPropertyValue(t, key, needs);
    if (v !== undefined) set.add(v);
  }
  return sortValues(key, [...set]);
}

function sortValues(key, values) {
  if (key === "id") return values.sort(idOrder);
  if (key === "priority") {
    const rank = (v) => (v === "none" ? Infinity : Number(v));
    return values.sort((a, b) => rank(a) - rank(b));
  }
  return values.sort();
}

// boardLabelNames returns every distinct label name across tasks, sorted.
export function boardLabelNames(tasks) {
  const set = new Set();
  for (const t of tasks || []) {
    for (const name of Object.keys((t && t.labels) || {})) set.add(name);
  }
  return [...set].sort();
}

// availableFilterKeys returns the keys the (+) menu offers: the fixed
// properties, then every label name on the board, minus those filter
// already carries.
export function availableFilterKeys(tasks, filter) {
  return [...FIXED_PROPERTIES, ...boardLabelNames(tasks).map(labelKey)].filter((k) => !filter.has(k));
}

// dropdownValues returns the values a chip's own dropdown lists for key: the
// union of what the board currently carries and selected — a value
// selected has since disappeared from the board stays listed, marked
// present:false, so a link stays meaningful and the dropdown can grey it.
export function dropdownValues(tasks, key, selected, needs) {
  const board = boardPropertyValues(tasks, key, needs);
  const present = new Set(board);
  const gone = [...(selected || [])].filter((v) => !present.has(v));
  const all = [...board, ...sortValues(key, gone)];
  return all.map((value) => ({ value, present: present.has(value) }));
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

// idsFromPaste reads text as a list of task ids separated by commas, spaces
// or newlines. It returns the ones of known, or null when text holds fewer
// than two items — a single item is a search query, not a list.
export function idsFromPaste(text, known) {
  const items = (text || "").split(/[\s,]+/).filter(Boolean);
  if (items.length < 2) return null;
  const set = new Set(known);
  return items.filter((id) => set.has(id));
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

// chipSummary is the text a chip shows beside its own title: "all" once
// every listed value is selected (dropdownValues's own full list, before
// any search narrows it — a stale, greyed value counts too), the selected
// values themselves, sorted, when there are at most three (including
// none, so a property with nothing selected reads "0 of N" instead of
// blank), or "n of m" once there are more.
export function chipSummary(selected, dropdownVals) {
  const total = dropdownVals.length;
  const n = selected.size;
  if (total > 0 && n === total) return "all";
  if (n > 0 && n <= 3) return [...selected].sort().join(", ");
  return `${n} of ${total}`;
}

// encodeFilterParams returns filter as the [name, value] pairs this page's
// own URL keeps it in, in filter's own order: a fixed property as
// ["status", "v1,v2"], a label as ["label", "name:v1,v2"]. Each value is
// individually encodeURIComponent'd and the values joined with a literal
// comma, so a value holding a comma or a colon round-trips through
// [decodeFilterParams] unambiguously. The caller appends each pair to
// URLSearchParams, whose own encoding on top of this is what its iteration
// undoes on the way back in.
export function encodeFilterParams(filter) {
  const pairs = [];
  for (const [key, values] of filter) {
    const list = [...values].map(encodeURIComponent).join(",");
    if (isLabelKey(key)) pairs.push(["label", `${propertyTitle(key)}:${list}`]);
    else pairs.push([key, list]);
  }
  return pairs;
}

// decodeFilterParams is [encodeFilterParams]'s own inverse: entries is what
// iterating a URLSearchParams gives (one decode pass undone). Parameters
// that are not the filter's are skipped, and so is a "label" with no ":" —
// not one of ours. Order is the order of entries.
export function decodeFilterParams(entries) {
  const filter = new Map();
  const split = (rest) => (rest === "" ? [] : rest.split(",").map((v) => decodeURIComponent(v)));
  for (const [param, value] of entries) {
    if (param === "label") {
      const i = value.indexOf(":");
      if (i < 0) continue;
      filter.set(labelKey(value.slice(0, i)), new Set(split(value.slice(i + 1))));
    } else if (FIXED_PROPERTIES.includes(param)) {
      filter.set(param, new Set(split(value)));
    }
  }
  return filter;
}
