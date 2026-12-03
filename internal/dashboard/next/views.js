// The block "Views" of the left column: each saved view with its count, what
// the open one offers when the list differs from it, the box for a name, the
// menu of a view and the keys 1 to 9.
import { h } from "preact";
import htm from "htm";
import { browserStorage, createStore } from "./store.js";
import { countOf, NEEDS, sameState, viewKeyOf, viewsOf } from "./views-state.js";

const html = htm.bind(h);

const KEY = "acs.next.views";

// One function for every box, so that Preact calls it only for a new one.
const focusAll = (box) => {
  box?.focus();
  box?.select();
};

// NameBox asks for the name of a view. Enter or a move to another element gives
// done the name; Escape calls cancel.
function NameBox({ name, done, cancel }) {
  const keyed = (event) => {
    if (event.key !== "Enter" && event.key !== "Escape") return;
    if (event.isComposing) return;
    event.preventDefault();
    event.stopPropagation();
    if (event.key === "Enter") done(event.target.value);
    else cancel();
  };
  return html`<input class="vedit" aria-label="Name of the view" placeholder="Name of the view" defaultValue=${name} ref=${focusAll} onKeyDown=${keyed} onBlur=${(event) => done(event.target.value)} />`;
}

// createViews keeps the views of the browser. current returns the filters, the
// group and the order of the list, apply sets them, title gets the name of the
// open view and onChange asks for a new drawing of the page, which calls block.
export function createViews({ title, current, apply, onChange }) {
  const store = createStore(browserStorage, KEY);
  // Which view is open belongs to this window. The views are read at each use,
  // because another window of the dashboard writes them too.
  let { open } = viewsOf(store.read());
  let editing = null;
  let menu = null;
  // The view that the first press of a double click was on, and whether that
  // press was on its name.
  let first = null;

  const read = () => viewsOf(store.read()).views;
  const openOf = (views) => views.find((v) => v.id === open) || views[0];

  function write(views) {
    store.write({ views: views.filter((v) => !v.locked), open });
  }

  function close() {
    editing = null;
    menu = null;
  }

  function openView(id) {
    const views = read();
    const view = views.find((v) => v.id === id);
    if (!view) return;
    close();
    open = id;
    write(views);
    apply(view);
    onChange();
  }

  // choose opens another view. A choice of the open one changes nothing, so
  // that the changes of the list stay.
  function choose(id) {
    if (id !== openOf(read()).id) openView(id);
  }

  function save() {
    const views = read();
    const { id, locked } = openOf(views);
    if (locked) return;
    write(views.map((v) => (v.id === id ? { ...v, ...current() } : v)));
    onChange();
  }

  function remove(id) {
    const views = read().filter((v) => v.id !== id || v.locked);
    menu = null;
    write(views);
    if (open === id) openView(views[0].id);
    else onChange();
  }

  // named ends the box for a name. A box that is already ended does nothing: the
  // browser takes the focus from a box that is removed, which calls named again.
  function named(value) {
    const edit = editing;
    if (!edit) return;
    editing = null;
    const name = value.trim();
    if (name && edit.id) write(read().map((v) => (v.id === edit.id ? { ...v, name } : v)));
    else if (name) {
      open = `v${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
      write([...read(), { id: open, name, ...current() }]);
    }
    onChange();
  }

  function cancel() {
    editing = null;
    onChange();
  }

  function rename(view) {
    if (view.locked) return;
    menu = null;
    editing = { id: view.id };
    onChange();
  }

  function saveAs() {
    menu = null;
    editing = {};
    onChange();
  }

  function showMenu(id) {
    editing = null;
    menu = menu === id ? null : id;
    onChange();
  }

  document.addEventListener("keydown", (event) => {
    const place = viewKeyOf(event);
    const view = place >= 0 && read()[place];
    if (view) choose(view.id);
  });
  // The first press of a double click opens a view, and what is under the
  // pointer can then move. The second press does nothing, wherever it lands.
  document.addEventListener(
    "click",
    (event) => {
      if (event.detail > 1) {
        if (first) event.stopPropagation();
        return;
      }
      const id = event.target.closest("input") ? null : event.target.closest("[data-view]")?.dataset.view;
      first = id ? { id, onName: Boolean(event.target.closest(".vopen")) } : null;
      if (!menu || event.target.closest("[data-viewmenu]")) return;
      menu = null;
      onChange();
    },
    true,
  );
  document.addEventListener("dblclick", () => {
    const view = first?.onName && read().find((v) => v.id === first.id);
    if (view) rename(view);
  });

  function View({ view, place, count, isOpen, changed }) {
    // A press of the pointer leaves no focus behind, so that the keys of the
    // list act again. A press of a key (detail 0) keeps it.
    const pressed = (event) => {
      if (event.detail) document.activeElement?.blur();
      choose(view.id);
    };
    const escaped = (event) => {
      if (event.key !== "Escape" || menu !== view.id) return;
      event.stopPropagation();
      menu = null;
      onChange();
    };
    const attention = view.id === NEEDS.id && count ? " attn" : "";
    const hint = place < 9 ? `Key ${place + 1}` : undefined;
    if (editing?.id === view.id) {
      return html`<div class="view" data-view=${view.id}><${NameBox} name=${view.name} done=${named} cancel=${cancel} /></div>`;
    }
    return html`<div onKeyDown=${escaped}>
      <div class="view${isOpen ? " cur" : ""}${attention}" data-view=${view.id} title=${hint} onClick=${pressed}>
        <button type="button" class="vopen" aria-current=${String(isOpen)}>
          <span class="vname">${view.name}</span>${changed ? html`<span class="dotmod" title="The list differs from the saved view"></span>` : null}
        </button>
        ${view.locked
          ? html`<span class="lock" title="Always here; it cannot be removed">🔒</span>`
          : html`<button type="button" class="more" data-viewmenu aria-haspopup="menu" aria-expanded=${String(menu === view.id)} aria-label="Menu of ${view.name}" onClick=${(event) => {
              event.stopPropagation();
              showMenu(view.id);
            }}>⋯</button>`}
        <span class="n">${String(count)}</span>
      </div>
      ${menu === view.id
        ? html`<div class="vmenu" role="menu" data-viewmenu>
            <button type="button" role="menuitem" onClick=${() => rename(view)}>Rename</button>
            <button type="button" role="menuitem" onClick=${() => remove(view.id)}>Remove</button>
          </div>`
        : null}
    </div>`;
  }

  // The component keeps one identity across the drawings, so that a box keeps
  // its text.
  function Views({ values }) {
    const views = read();
    const opened = openOf(views);
    const changed = !sameState(current(), opened);
    return html`<div class="views">
      <div class="lh"><span>Views</span></div>
      ${views.map(
        (view, place) => html`<div key=${view.id}>
          <${View} view=${view} place=${place} count=${countOf(view, values)} isOpen=${view === opened} changed=${view === opened && changed} />
          ${view === opened && changed
            ? html`<div class="viewmod">changed
                ${view.locked ? null : html`<button type="button" class="pri" onClick=${save}>Save</button>`}
                <button type="button" onClick=${saveAs}>Save as new</button>
                <button type="button" onClick=${() => openView(view.id)}>Reset</button>
              </div>`
            : null}
        </div>`,
      )}
      ${editing && !editing.id ? html`<div class="view" key="new"><${NameBox} name="" done=${named} cancel=${cancel} /></div>` : null}
    </div>`;
  }

  return {
    // block draws the title of the open view and returns the block of the
    // column. values is what columnView returns of the tasks.
    block(values) {
      const { name } = openOf(read());
      if (title.textContent !== name) title.textContent = name;
      return html`<${Views} values=${values} />`;
    },
  };
}
