// The saved views of the left column: which exist, when the state of the list
// differs from one, and what one counts. Nothing here touches the page.
//
// A view has an id, a name, filters, a group and an order. A locked view cannot
// be saved over, renamed or removed.
import { filtersOf, isPageKey, keeps } from "./filters.js";
import { arrangementOf } from "./groups.js";

// stateOf returns the filters, the group and the order that value holds, with
// the default for each part that it does not hold.
function stateOf(value) {
  const { group, order } = arrangementOf(value);
  return { filters: filtersOf(value.filters), group, order };
}

// The view that every browser has, which the browser cannot change. It hides the
// tasks that need nothing, so that a new kind of need shows with no change to
// the view.
export const NEEDS = {
  id: "needs",
  name: "Needs you",
  locked: true,
  ...stateOf({ filters: { needs: { not: ["nothing"] } } }),
};

// The second view of a browser that kept none, which it can rename and remove.
const ALL = { id: "all", name: "All tasks", ...stateOf({}) };

// viewsOf returns the views that kept holds, "Needs you" first, and the id of
// the open one. A browser that kept no views has the first two, with "All
// tasks" open. A view that is gone leaves "Needs you" open.
export function viewsOf({ views, open }) {
  const first = !Array.isArray(views);
  const byId = new Map([[NEEDS.id, NEEDS]]);
  for (const view of first ? [ALL] : views) {
    const { id, name } = view ?? {};
    if (typeof id !== "string" || typeof name !== "string" || !name || byId.has(id)) continue;
    byId.set(id, { id, name, ...stateOf(view) });
  }
  const found = byId.has(open) ? open : first ? ALL.id : NEEDS.id;
  return { views: [...byId.values()], open: found };
}

// comparable returns the text of a state that does not depend on the order of
// its facets or of their values.
function comparable({ filters, group, order }) {
  const sorted = (filter) => (Array.isArray(filter) ? [...filter].sort() : { not: [...filter.not].sort() });
  const facets = Object.keys(filters).sort();
  return JSON.stringify([facets.map((f) => [f, sorted(filters[f])]), group, order]);
}

// sameState tells whether two states have the same filters, group and order.
export const sameState = (a, b) => comparable(a) === comparable(b);

// countOf returns how many tasks the filters of view keep. values is what
// columnView returns of the tasks.
export const countOf = (view, values) => [...values.values()].filter((v) => keeps(v, view.filters)).length;

// viewKeyOf returns the place, from 0, of the view that the key event opens, or
// -1: the keys 1 to 9, typed outside a field.
export const viewKeyOf = (event) => (/^[1-9]$/.test(event.key) && isPageKey(event) ? Number(event.key) - 1 : -1);
