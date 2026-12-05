// The left column: what stands above the filters, a block of filters for each
// property, with a search box in a long one, the button and the key that hide
// it, and the count of the rows shown.
import { h, render } from "preact";
import htm from "htm";
import { all, columnView, filtersOf, isColumnKey, only, parseObject, toggle, toggled } from "./filters.js";
import { hasBox, keptTexts, narrow, needleOf, parts } from "./find.js";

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

// FindBox is the search box of a block. Escape clears its text, and leaves the
// box when it has none.
function FindBox({ name, text, setText }) {
  // No key typed here reaches a key of the page, such as the Escape that closes
  // a move box.
  const keyed = (event) => {
    event.stopPropagation();
    if (event.key !== "Escape" || event.isComposing) return;
    if (text) setText("");
    else event.target.blur();
  };
  const clear = (event) => {
    event.currentTarget.parentElement.querySelector("input").focus();
    setText("");
  };
  return html`<div class="find${text ? " has" : ""}">
    <span class="glass" aria-hidden="true">⌕</span>
    <input type="text" value=${text} placeholder="find in ${name}" aria-label="Find an option of ${name}" autocomplete="off" spellcheck=${false}
      onInput=${(event) => setText(event.target.value)} onKeyDown=${keyed} />
    ${text ? html`<button type="button" class="clear" title="Clear the text (Esc)" aria-label="Clear the text" onClick=${clear}>×</button>` : null}
  </div>`;
}

function Value({ facet, value, label, count, on, change, needle }) {
  const keepOnly = (event) => {
    event.stopPropagation();
    change((filters) => only(filters, facet, value));
  };
  // Preact writes an empty text again on each draw, so an empty part is no child.
  const [before, match, after] = parts(label, needle);
  return html`<div class="fv${on ? " on" : ""}${count ? "" : " zero"}" data-value=${value} onClick=${() => change((filters) => toggle(filters, facet, value))}>
    <button type="button" class="tick" role="checkbox" aria-checked=${String(on)}><span class="box" aria-hidden="true">✓</span><span class="lbl">${before || null}${match ? html`<mark>${match}</mark>` : null}${after || null}</span></button>
    <button type="button" class="only" title="Only this one: untick the others" onClick=${keepOnly}>only</button>
    <span class="n">${String(count)}</span>
  </div>`;
}

function Block({ block, folded, fold, change, text, setText, afterOnly }) {
  const { facet, name, filtered, values } = block;
  const tickAll = (event) => {
    event.stopPropagation();
    change((filters) => all(filters, facet));
  };
  const boxed = hasBox(block, folded);
  const needle = boxed ? needleOf(text) : "";
  const { found, alsoTicked } = needle ? narrow(values, needle, afterOnly) : { found: values, alsoTicked: [] };
  const option = (v) => html`<${Value} key=${v.value} facet=${facet} ...${v} change=${change} needle=${needle} />`;
  return html`<section data-facet=${facet}>
    <div class="fh" onClick=${() => fold(facet)}>
      <button type="button" class="fname" aria-expanded=${String(!folded)}><span class="caret" aria-hidden="true">${folded ? "▶" : "▼"}</span>${name}${folded && filtered ? html`<span class="fchip">filtered</span>` : null}</button>
      ${filtered ? html`<button type="button" class="all" title="Tick every value of ${name}" onClick=${tickAll}>all</button>` : null}
    </div>
    ${boxed ? html`<${FindBox} name=${name} text=${text} setText=${(typed) => setText(facet, typed)} />` : null}
    ${folded ? null : found.map(option)}
    ${needle && !found.length ? html`<div class="fnone">no option has “${needle}”</div>` : null}
    ${alsoTicked.length ? html`<div class="fkept">also ticked</div>${alsoTicked.map(option)}` : null}
    ${folded || values.length ? null : html`<div class="fv zero">nothing to choose</div>`}
  </section>`;
}

// How long the page waits before it asks again for the workflows, after a read
// that failed, in milliseconds.
const RETRY = 2000;

// createColumn draws the column into column and the count of the rows shown
// into count; button and the key "[" hide and show the column. onChange, onText
// and onRead ask for a new drawing of the page, which calls show: onChange
// after a change that the human makes to what the list shows, onText after a
// change of the text of a search box, onRead after the column read the
// workflows. taskTypes returns the task types of the project, empty
// until they are read. read reads the workflows at the start, after
// profileChanged, and when a task of the last show has a status that they do
// not have, with the signal that can stop the request. again asks for a later
// call of read, after one that failed.
export function createColumn({ column, button, count, taskTypes, onChange, onText, onRead, again }) {
  const state = restore();
  let workflows = [];
  let stale = true;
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

  // The text of each search box, by facet. It is no state of the list, so
  // nothing keeps it.
  let texts = new Map();
  function setText(facet, text) {
    texts.set(facet, text);
    onText();
  }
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

  // readWorkflows reads the workflows at the first call, after profileChanged,
  // after a failed read, and when a task has a status that the last read did
  // not give.
  function readWorkflows(signal) {
    const unseen = statuses.filter((s) => !asked.has(s));
    if (!stale && !unseen.length) return Promise.resolve();
    stale = false;
    for (const s of unseen) asked.add(s);
    return fetch("/api/workflows", { signal })
      .then((res) => {
        if (!res.ok) throw new Error(`/api/workflows: ${res.status}`);
        return res.json();
      })
      .then((answer) => {
        workflows = answer;
        for (const w of workflows) for (const s of w.statuses) asked.add(`${w.name}/${s.name}`);
        onRead();
      })
      .catch((err) => {
        stale = true;
        for (const s of unseen) asked.delete(s);
        console.error("acs dashboard: could not load the workflows", err);
        setTimeout(again, RETRY);
      });
  }

  return {
    read: readWorkflows,
    filters: () => state.filters,
    // setFilters sets the filters of a view that opens, with empty search boxes.
    setFilters(filters) {
      texts = new Map();
      set({ filters });
    },
    // profileChanged says that the project can now have another profile, whose
    // workflows the next read gets.
    profileChanged() {
      stale = true;
    },
    // show draws the column for tasks at the time now and returns what
    // columnView returns for them. above gets the values of that result and
    // returns what stands over the filters.
    show(tasks, now, above) {
      statuses = tasks.map((t) => `${t.workflow}/${t.status}`);
      const view = columnView(tasks, state.filters, { workflows, taskTypes: taskTypes() }, now);
      const { shown, blocks } = view;
      texts = keptTexts(texts, blocks, state.folded);
      render(
        html`${above(view.values)}
          <div class="lh filters"><span>Filters</span>${Object.keys(state.filters).length ? html`<button type="button" onClick=${() => set({ filters: {} })}>show everything</button>` : null}</div>
          ${blocks.filter((b) => b.listed).map((b) => html`<${Block} key=${b.facet} block=${b} folded=${state.folded.includes(b.facet)} fold=${fold} change=${change}
            text=${texts.get(b.facet) ?? ""} setText=${setText} afterOnly=${Array.isArray(state.filters[b.facet])} />`)}`,
        column,
      );
      const text = `${shown.size} ${shown.size === 1 ? "task" : "tasks"}`;
      if (count.textContent !== text) count.textContent = text;
      return view;
    },
  };
}
