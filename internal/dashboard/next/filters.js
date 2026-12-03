// The filters of the left column: which tasks they keep and what each block
// lists. Nothing here touches the page.
//
// Filters are an object by facet. A filter is a list of the values to keep, or
// { not: [...] }: every value but these. A facet with no filter keeps all.
import { NEED_KINDS, needsOf } from "./needs.js";
import { MARKS, sessionKinds } from "./row.js";

const NONE = "—";
const STAGES = { active: "active", todo: "to do", frozen: "frozen", done: "done" };
const SESSIONS = { ...Object.fromEntries(Object.entries(MARKS).map(([kind, mark]) => [kind, mark.title])), none: "no session" };
const SESSION_ORDER = ["working", "waiting", "unknown", "spawned", "idle", "gone", "none"];

// The blocks in the order of the column. get returns the values of a task. A
// facet with an order lists its values in it.
const FACETS = [
  {
    facet: "needs",
    name: "Needs you",
    get: (t, { now }) => {
      const needs = needsOf(t, now).map((n) => n.kind);
      return needs.length ? needs : ["nothing"];
    },
    order: [...NEED_KINDS, "nothing"],
  },
  { facet: "stage", name: "Stage", get: (t) => [t.category], order: Object.keys(STAGES), labels: STAGES },
  { facet: "status", name: "Status", get: (t) => [t.status] },
  { facet: "owner", name: "Owner", get: (t) => [t.category === "done" ? NONE : t.owner === "human" ? "you" : t.owner || NONE] },
  {
    facet: "session",
    name: "Sessions",
    get: (t, { now }) => {
      const kinds = new Set(sessionKinds(t, now));
      return kinds.size ? [...kinds] : ["none"];
    },
    order: SESSION_ORDER,
    labels: SESSIONS,
  },
  {
    facet: "blockers",
    name: "Waits for",
    // A blocker that the list does not have counts as done.
    get: (t, { open }) => [t.category !== "done" && (t.blocked_by || []).some((id) => open.has(id)) ? "other tasks" : "nothing"],
    order: ["nothing", "other tasks"],
  },
  { facet: "initiative", name: "Initiative", get: (t) => [t.labels?.initiative || NONE] },
  { facet: "type", name: "Type", get: (t) => [t.type] },
  { facet: "workflow", name: "Workflow", get: (t) => [t.workflow] },
];

const named = (filter) => (Array.isArray(filter) ? filter : filter.not);
const ticked = (filter, value) => !filter || (Array.isArray(filter) ? filter.includes(value) : !filter.not.includes(value));

// keeps tells whether filters keep a task with these values, a Map by facet.
export const keeps = (values, filters) => [...values].every(([facet, list]) => passes(list, filters[facet]));

// passes tells whether a filter keeps a task with these values of its facet.
const passes = (values, filter) => values.some((v) => ticked(filter, v));

// statusPlaces returns the place of each status that a task has: its lowest
// position in the workflows of the tasks that have it.
function statusPlaces(tasks, workflows) {
  const byName = new Map(workflows.map((w) => [w.name, w.statuses.map((s) => s.name)]));
  const places = new Map();
  for (const t of tasks) {
    const at = byName.get(t.workflow)?.indexOf(t.status) ?? -1;
    if (at >= 0) places.set(t.status, Math.min(at, places.get(t.status) ?? at));
  }
  return places;
}

// columnView returns the IDs of the tasks that filters keep at the time now,
// the values of each task (a Map by task ID of Maps by facet) and the blocks of
// the column. A block counts the tasks that every other block keeps, and lists
// each value that has such a task or that its filter names.
export function columnView(tasks, filters, workflows, now) {
  const context = { now, open: new Set(tasks.filter((t) => t.category !== "done").map((t) => t.id)) };
  // Each task with its values, and the facets whose filters hide it.
  const read = tasks.map((task) => {
    const values = new Map(FACETS.map((f) => [f.facet, f.get(task, context)]));
    const hiddenBy = FACETS.filter((f) => !passes(values.get(f.facet), filters[f.facet])).map((f) => f.facet);
    return { task, values, hiddenBy };
  });
  const places = statusPlaces(tasks, workflows);

  const blocks = FACETS.map(({ facet, name, order, labels }) => {
    const filter = filters[facet];
    const counts = new Map();
    for (const { values, hiddenBy } of read) {
      if (hiddenBy.some((other) => other !== facet)) continue;
      for (const v of values.get(facet)) counts.set(v, (counts.get(v) || 0) + 1);
    }
    const listed = [...new Set([...counts.keys(), ...(filter ? named(filter) : [])])];
    const count = (v) => counts.get(v) || 0;
    if (facet === "status") listed.sort((a, b) => (places.get(a) ?? Infinity) - (places.get(b) ?? Infinity) || 0);
    else if (order) listed.sort((a, b) => order.indexOf(a) - order.indexOf(b));
    else listed.sort((a, b) => (a === NONE) - (b === NONE) || count(b) - count(a) || a.localeCompare(b));
    return {
      facet,
      name,
      filtered: Boolean(filter),
      values: listed.map((v) => ({ value: v, label: labels?.[v] || v, count: count(v), on: ticked(filter, v) })),
    };
  });

  return {
    shown: new Set(read.filter((r) => !r.hiddenBy.length).map((r) => r.task.id)),
    values: new Map(read.map((r) => [r.task.id, r.values])),
    blocks,
  };
}

// toggled returns list without item when it holds it, else with it at the end.
export const toggled = (list, item) => (list.includes(item) ? list.filter((i) => i !== item) : [...list, item]);

// toggle ticks or unticks value. A facet where values were only unticked stays
// a list of values to hide, so that a value that appears later shows.
export function toggle(filters, facet, value) {
  const filter = filters[facet] || { not: [] };
  const list = named(filter);
  const next = toggled(list, value);
  if (Array.isArray(filter)) return { ...filters, [facet]: next };
  return next.length ? { ...filters, [facet]: { not: next } } : all(filters, facet);
}

// only keeps value alone.
export const only = (filters, facet, value) => ({ ...filters, [facet]: [value] });

// all ticks every value of facet.
export function all(filters, facet) {
  const { [facet]: _, ...rest } = filters;
  return rest;
}

const isList = (value) => Array.isArray(value) && value.every((v) => typeof v === "string");
const isFilter = (filter) => isList(filter) || (isList(filter?.not) && filter.not.length > 0);

const isObject = (value) => value !== null && typeof value === "object" && !Array.isArray(value);

// parseObject returns the object that text holds as JSON, else an empty one.
export function parseObject(text) {
  try {
    const value = JSON.parse(text);
    return isObject(value) ? value : {};
  } catch {
    return {};
  }
}

// filtersOf returns the filters that value holds. It leaves out each entry that
// does not have the form of a filter.
export const filtersOf = (value) => Object.fromEntries(Object.entries(isObject(value) ? value : {}).filter(([, f]) => isFilter(f)));

// isPageKey tells whether the key event is a key of the page: typed outside a
// field, with no modifier. A key that is held counts once.
export function isPageKey({ target, metaKey, ctrlKey, altKey, repeat, isComposing }) {
  if (metaKey || ctrlKey || altKey || repeat || isComposing) return false;
  return !/^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName) && !target.isContentEditable;
}

// isColumnKey tells whether the key event hides or shows the column: "[".
export const isColumnKey = (event) => event.key === "[" && isPageKey(event);
