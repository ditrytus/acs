// The two controls at the top of the list, "Group by" and "Order by", and what
// the browser keeps of them and of the folded groups.
import { h, render } from "preact";
import htm from "htm";
import { toggled } from "./filters.js";
import { arrangementOf, foldKey, GROUPS, listItems, ORDERS } from "./groups.js";
import { browserStorage, createStore } from "./store.js";

const html = htm.bind(h);

const KEY = "acs.next.list";

function Choice({ name, choices, value, choose }) {
  // The control gives up the focus, so that the keys of the list act again.
  const chosen = (event) => {
    event.target.blur();
    choose(event.target.value);
  };
  return html`<label>${name}<select value=${value} onChange=${chosen}>
    ${choices.map(([choice, label]) => html`<option key=${choice} value=${choice}>${label}</option>`)}
  </select></label>`;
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
    // does. view is what columnView returns for tasks.
    show(tasks, view) {
      render(
        html`<${Choice} name="Group by" choices=${GROUPS} value=${state.group} choose=${(group) => set({ group })} />
          <${Choice} name="Order by" choices=${ORDERS} value=${state.order} choose=${(order) => set({ order })} />`,
        controls,
      );
      return listItems(tasks, view, state);
    },
    state: () => ({ group: state.group, order: state.order }),
    set,
    // fold folds or opens the group of value.
    fold(value) {
      set({ folded: toggled(state.folded, foldKey(state.group, value)) });
    },
  };
}
