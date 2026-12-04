// The left column: what stands above the filters, a block of filters for each
// property, the button and the key that hide it, and the count of the rows
// shown.
import { h, render } from "preact";
import htm from "htm";
import { all, columnView, filtersOf, isColumnKey, only, parseObject, toggle, toggled } from "./filters.js";

const html = htm.bind(h);

const KEY = "acs.next.column";

// The blocks that are folded until the human opens them.
const FOLDED = ["type", "workflow"];

// A browser can refuse its storage. The column then works for this page only.
function stored() {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

function store(state) {
  try {
    localStorage.setItem(KEY, JSON.stringify(state));
  } catch {
    // Nothing is kept.
  }
}

// restore returns the filters, the folded blocks and whether the column is
// closed, as the browser kept them.
function restore() {
  const { filters, folded, closed } = parseObject(stored());
  return {
    filters: filtersOf(filters),
    folded: Array.isArray(folded) ? folded : FOLDED,
    closed: closed === true,
  };
}

function Value({ facet, value, label, count, on, change }) {
  const keepOnly = (event) => {
    event.stopPropagation();
    change((filters) => only(filters, facet, value));
  };
  return html`<div class="fv${on ? " on" : ""}${count ? "" : " zero"}" data-value=${value} onClick=${() => change((filters) => toggle(filters, facet, value))}>
    <button type="button" class="tick" role="checkbox" aria-checked=${String(on)}><span class="box" aria-hidden="true">✓</span><span class="lbl">${label}</span></button>
    <button type="button" class="only" title="Only this one: untick the others" onClick=${keepOnly}>only</button>
    <span class="n">${count}</span>
  </div>`;
}

function Block({ block, folded, fold, change }) {
  const { facet, name, filtered, values } = block;
  const tickAll = (event) => {
    event.stopPropagation();
    change((filters) => all(filters, facet));
  };
  return html`<section data-facet=${facet}>
    <div class="fh" onClick=${() => fold(facet)}>
      <button type="button" class="fname" aria-expanded=${String(!folded)}><span class="caret" aria-hidden="true">${folded ? "▶" : "▼"}</span>${name}${folded && filtered ? html`<span class="fchip">filtered</span>` : null}</button>
      ${filtered ? html`<button type="button" class="all" title="Tick every value of ${name}" onClick=${tickAll}>all</button>` : null}
    </div>
    ${folded ? null : values.map((v) => html`<${Value} key=${v.value} facet=${facet} ...${v} change=${change} />`)}
    ${folded || values.length ? null : html`<div class="fv zero">nothing to choose</div>`}
  </section>`;
}

// How long the page waits before it asks again for the workflows, after a read
// that failed, in milliseconds.
const RETRY = 2000;

// createColumn draws the column into column and the count of the rows shown
// into count; button and the key "[" hide and show the column. onChange and
// onRead ask for a new drawing of the page, which calls show: onChange after a
// change that the human makes to what the list shows, onRead after the column
// read the workflows. read reads the workflows when a task of the last show has
// a status that the page has not asked about, with the signal that can stop the
// request. again asks for a later call of read, after one that failed.
export function createColumn({ column, button, count, onChange, onRead, again }) {
  const state = restore();
  let workflows = [];
  // Each pair of workflow and status for which the page already asked for the
  // workflows.
  const asked = new Set();
  // The pairs of workflow and status of the tasks that the column showed last.
  let statuses = [];

  function set(changes) {
    Object.assign(state, changes);
    store(state);
    onChange();
  }
  const change = (edit) => set({ filters: edit(state.filters) });
  const fold = (facet) => set({ folded: toggled(state.folded, facet) });

  function closeOrOpen() {
    state.closed = !state.closed;
    store(state);
    drawClosed();
  }
  function drawClosed() {
    document.body.classList.toggle("left-closed", state.closed);
    button.setAttribute("aria-expanded", String(!state.closed));
  }
  button.addEventListener("click", closeOrOpen);
  document.addEventListener("keydown", (event) => {
    if (isColumnKey(event)) closeOrOpen();
  });
  drawClosed();

  // The order of the statuses is that of their workflows, which the page reads
  // again when a task has a status that it has not seen.
  function readWorkflows(signal) {
    const unseen = statuses.filter((s) => !asked.has(s));
    if (!unseen.length) return Promise.resolve();
    for (const s of unseen) asked.add(s);
    return fetch("/api/workflows", { signal })
      .then((res) => {
        if (!res.ok) throw new Error(`/api/workflows: ${res.status}`);
        return res.json();
      })
      .then((answer) => {
        workflows = answer;
        onRead();
      })
      .catch((err) => {
        for (const s of unseen) asked.delete(s);
        console.error("acs dashboard: could not load the workflows", err);
        setTimeout(again, RETRY);
      });
  }

  return {
    read: readWorkflows,
    filters: () => state.filters,
    setFilters: (filters) => set({ filters }),
    // show draws the column for tasks at the time now and returns what
    // columnView returns for them. above gets the values of that result and
    // returns what stands over the filters.
    show(tasks, now, above) {
      statuses = tasks.map((t) => `${t.workflow}/${t.status}`);
      const view = columnView(tasks, state.filters, workflows, now);
      const { shown, blocks } = view;
      render(
        html`${above(view.values)}
          <div class="lh filters"><span>Filters</span>${Object.keys(state.filters).length ? html`<button type="button" onClick=${() => set({ filters: {} })}>show everything</button>` : null}</div>
          ${blocks.map((b) => html`<${Block} key=${b.facet} block=${b} folded=${state.folded.includes(b.facet)} fold=${fold} change=${change} />`)}`,
        column,
      );
      const text = `${shown.size} ${shown.size === 1 ? "task" : "tasks"}`;
      if (count.textContent !== text) count.textContent = text;
      return view;
    },
  };
}
