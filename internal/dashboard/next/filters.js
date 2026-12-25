// The filters of the left column: which tasks they keep and what each block
// lists. Nothing here touches the page.
//
// Filters are an object by facet. A filter is a list of the values to keep, or
// { not: [...] }: every value but these. A facet with no filter keeps all.
import { needKinds, needsOf } from "./needs.js";
import { MARKS, sessionKinds } from "./row.js";

const NONE = "—";
const STAGES = { active: "active", todo: "to do", frozen: "frozen", done: "done" };
const SESSION_ORDER = ["working", "background", "waiting", "unknown", "spawned", "idle", "gone", "none"];
const SESSIONS = {
  ...Object.fromEntries(SESSION_ORDER.map((kind) => [kind, MARKS[kind]?.title])),
  background: "background work",
  none: "no session",
};

// The facet of a label is "label:" and its name, except for initiative, whose
// facet is its name, which saved views hold.
const LABEL = "label:";
const labelFacet = (label) => (label === "initiative" ? label : LABEL + label);
const labelOfFacet = (facet) => (facet === "initiative" ? facet : facet.startsWith(LABEL) ? facet.slice(LABEL.length) : null);

// The labels of a task that can have a block: the emoji is no property.
const labelsOf = (task) => Object.keys(task.labels || {}).filter((label) => label !== "emoji");

const labelValue = (task, label) => (Object.hasOwn(task.labels || {}, label) && task.labels[label]) || NONE;

const priorityOf = (task) => String(task.priority ?? NONE);

const ownerOf = (owner) => (owner === "human" ? "you" : owner || NONE);

// The blocks of the properties that every task has, in the order of the column:
// those before the blocks of the labels and those after. get returns the values
// of a task. A facet with an order or a compare lists its values in that order.
// all returns the values that the block lists whatever their counts are. With
// fromAllOnly, the block lists only the values of all and of its filter, not
// every value that a task has.
const BEFORE_LABELS = [
  {
    facet: "needs",
    name: "Needs you",
    get: (t, { now }) => {
      const needs = needsOf(t, now).map((n) => n.kind);
      return needs.length ? needs : ["nothing"];
    },
    order: ({ cardTypes }) => [...needKinds(cardTypes), "nothing"],
  },
  { facet: "stage", name: "Stage", get: (t) => [t.category], order: Object.keys(STAGES), labels: STAGES },
  { facet: "status", name: "Status", get: (t) => [t.status], all: ({ places }) => [...places.keys()] },
  {
    facet: "owner",
    name: "Owner",
    get: (t) => [t.category === "done" ? NONE : ownerOf(t.owner)],
    all: ({ workflows }) => ["you", ...workflows.flatMap((w) => w.statuses.map((s) => ownerOf(s.owner))), NONE],
  },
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
];

const AFTER_LABELS = [
  { facet: "type", name: "Type", get: (t) => [t.type], all: ({ taskTypes }) => taskTypes },
  { facet: "workflow", name: "Workflow", get: (t) => [t.workflow], all: ({ workflows }) => workflows.map((w) => w.name) },
  {
    facet: "priority",
    name: "Priority",
    get: (t) => [priorityOf(t)],
    all: ({ open }) => [...open.map(priorityOf), NONE],
    fromAllOnly: true,
    // A stored filter can name a value that is not a number.
    compare: (a, b) => (a === NONE) - (b === NONE) || isNaN(a) - isNaN(b) || a - b || a.localeCompare(b),
  },
];

// labelBlocks returns the facets of the labels that a task carries or that a
// filter names, initiative first and the others by name. A facet is listed when
// a task that is not done carries its label or when it has a filter. initiative
// is always here, because the list can be grouped by it.
function labelBlocks(tasks, filters) {
  const carried = new Set(tasks.flatMap(labelsOf));
  const open = new Set(tasks.filter((t) => t.category !== "done").flatMap(labelsOf));
  const filtered = new Set(Object.keys(filters).map(labelOfFacet).filter((label) => label && label !== "emoji"));
  const others = [...new Set([...carried, ...filtered])].filter((label) => label !== "initiative").sort((a, b) => a.localeCompare(b));
  return ["initiative", ...others].map((label) => ({
    facet: labelFacet(label),
    name: label === "initiative" ? "Initiative" : label,
    listed: open.has(label) || filtered.has(label),
    get: (t) => [labelValue(t, label)],
    all: () => [NONE],
  }));
}

const named = (filter) => (Array.isArray(filter) ? filter : filter.not);
const ticked = (filter, value) => !filter || (Array.isArray(filter) ? filter.includes(value) : !filter.not.includes(value));

// keeps tells whether filters keep a task with these values, a Map by facet. A
// label that the Map does not have is one that no task carries. A filter of
// another facet that the Map does not have keeps every task.
export const keeps = (values, filters) =>
  Object.entries(filters).every(([facet, filter]) => {
    const list = values.get(facet) ?? (labelOfFacet(facet) ? [NONE] : null);
    return !list || passes(list, filter);
  });

// passes tells whether a filter keeps a task with these values of its facet.
const passes = (values, filter) => values.some((v) => ticked(filter, v));

// statusPlaces returns the place of each status of workflows: its lowest
// position in them.
function statusPlaces(workflows) {
  const places = new Map();
  for (const { statuses } of workflows) {
    statuses.forEach(({ name }, at) => places.set(name, Math.min(at, places.get(name) ?? at)));
  }
  return places;
}

// columnView returns the IDs of the tasks that filters keep at the time now,
// the values of each task (a Map by task ID of Maps by facet) and the blocks of
// the column. config holds the workflows and the task types of the project. A
// block counts the tasks that every other block keeps. A value is in a block
// when at least one of these is true: the order of the block or config defines
// it, a task has it, or the filter of the block names it. The block of a label
// also always has "—". The block of the priority is different: it lists the
// priorities of the tasks that are not done, "—", and the values that its
// filter names. A block that is not listed is not for the column to draw.
export function columnView(tasks, filters, config, now) {
  const open = tasks.filter((t) => t.category !== "done");
  const context = { now, open: new Set(open.map((t) => t.id)) };
  const facets = [...BEFORE_LABELS, ...labelBlocks(tasks, filters), ...AFTER_LABELS];
  // Each task with its values, and the facets whose filters hide it.
  const read = tasks.map((task) => {
    const values = new Map(facets.map((f) => [f.facet, f.get(task, context)]));
    const hiddenBy = facets.filter((f) => !passes(values.get(f.facet), filters[f.facet])).map((f) => f.facet);
    return { task, values, hiddenBy };
  });
  // A type that a task has an item of counts also before the project is read.
  const held = tasks.flatMap((t) => (t.open_items || []).map((i) => i.type));
  const cardTypes = [...new Set([...(config.cardTypes || []), ...held])].sort();
  const defined = { ...config, cardTypes, open, places: statusPlaces(config.workflows) };

  const blocks = facets.map(({ facet, name, order: fixed, labels, all, compare, fromAllOnly, listed = true }) => {
    const order = typeof fixed === "function" ? fixed(defined) : fixed;
    const filter = filters[facet];
    const counts = new Map();
    for (const { values, hiddenBy } of read) {
      if (hiddenBy.some((other) => other !== facet)) continue;
      for (const v of values.get(facet)) counts.set(v, (counts.get(v) || 0) + 1);
    }
    const held = fromAllOnly ? [] : read.flatMap((r) => r.values.get(facet));
    const every = [...new Set([...(order ?? all(defined)), ...held, ...(filter ? named(filter) : [])])];
    const count = (v) => counts.get(v) || 0;
    if (facet === "status") every.sort((a, b) => (defined.places.get(a) ?? Infinity) - (defined.places.get(b) ?? Infinity) || 0);
    else if (compare) every.sort(compare);
    else if (order) every.sort((a, b) => order.indexOf(a) - order.indexOf(b));
    else every.sort((a, b) => !count(a) - !count(b) || (a === NONE) - (b === NONE) || count(b) - count(a) || a.localeCompare(b));
    return {
      facet,
      name,
      listed,
      filtered: Boolean(filter),
      values: every.map((v) => ({ value: v, label: labels?.[v] || v, count: count(v), on: ticked(filter, v) })),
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

// isFindKey tells whether the key event goes to the search box over the blocks
// of the column: "\".
export const isFindKey = (event) => event.key === "\\" && isPageKey(event);
