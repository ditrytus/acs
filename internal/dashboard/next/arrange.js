// The controls at the top of the list, "Group by", "Order by" and the switch
// between the two ways to show relations, and what the browser keeps of them
// and of the folded groups.
import { h, render } from "preact";
import htm from "htm";
import { toggled } from "./filters.js";
import { leaveFocus } from "./focus.js";
import { arrangementOf, foldKey, GROUPS, listItems, ORDERS, RELATIONS } from "./groups.js";
import { browserStorage, createStore } from "./store.js";

const html = htm.bind(h);

const KEY = "acs.next.list";

function Choice({ name, choices, value, choose }) {
  // The control gives up the focus, so that the keys of the list act again.
  const chosen = (event) => {
    leaveFocus(event.target);
    choose(event.target.value);
  };
  return html`<label>${name}<select value=${value} onChange=${chosen}>
    ${choices.map(([choice, label]) => html`<option key=${choice} value=${choice}>${label}</option>`)}
  </select></label>`;
}

function Switch({ value, choose }) {
  // A press of the pointer leaves no focus behind, as with the other controls.
  const chosen = (event, way) => {
    if (event.detail) event.currentTarget.blur();
    choose(way);
  };
  return html`<span class="seg" role="group" aria-label="Show relations as">
    ${RELATIONS.map((way) => html`<button key=${way} type="button" aria-pressed=${String(way === value)} onClick=${(event) => chosen(event, way)}>${way}</button>`)}
  </span>`;
}

// createArrangement draws the controls into controls. onChange asks for a new
// drawing of the page, which calls show.
export function createArrangement({ controls, onChange }) {
  const store = createStore(browserStorage, KEY);
  const state = arrangementOf(store.read());

  function set(changes) {
    Object.assign(state, changes);
    store.write(state);
    onChange();
  }

  return {
    // show draws the controls and returns the items of the list, as listItems
    // does. view is what columnView returns for tasks. found is what search
    // returns. With found, each group is open, a header does not fold its
    // group, and the task found.first comes first.
    show(tasks, view, found) {
      render(
        html`<${Choice} name="Group by" choices=${GROUPS} value=${state.group} choose=${(group) => set({ group })} />
          <${Choice} name="Order by" choices=${ORDERS} value=${state.order} choose=${(order) => set({ order })} />
          ${state.order === "dependencies" ? html`<${Switch} value=${state.relationsAs} choose=${(relationsAs) => set({ relationsAs })} />` : null}`,
        controls,
      );
      if (!found) return listItems(tasks, view, state);
      const items = listItems(tasks, view, { ...state, folded: [] }, found.first);
      return items.map((item) => (item.task ? item : { ...item, unfoldable: true }));
    },
    state: () => ({ group: state.group, order: state.order }),
    set,
    // fold folds or opens the group of value.
    fold(value) {
      set({ folded: toggled(state.folded, foldKey(state.group, value)) });
    },
  };
}
