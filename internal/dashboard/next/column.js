// The left column: what stands above the filters, a search box over the blocks,
// a block of filters for each property, with a search box in a long one, and the
// button and the key that hide it.
import { h, render } from "preact";
import htm from "htm";
import { shows } from "./actions.js";
import { all, columnView, filtersOf, isColumnKey, isFindKey, only, parseObject, toggle, toggled } from "./filters.js";
import { blockFinds, hasBox, keptTexts, narrow, needleOf, parts } from "./find.js";
import { leaveFocus } from "./focus.js";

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

// The least width of the column, in pixels. It has no fixed greatest width: a
// drag stops at the right edge of the window.
const LEAST = 160;

// restore returns the filters, the folded blocks, whether the column is closed
// and the width that the human chose (0 for the default), as the browser kept
// them.
function restore() {
  const { filters, folded, closed, width } = parseObject(stored());
  return {
    filters: filtersOf(filters),
    folded: Array.isArray(folded) ? folded : FOLDED,
    closed: closed === true,
    width: Number.isFinite(width) && width >= LEAST ? Math.round(width) : 0,
  };
}

// The lines that the arrows walk, in the order on the page.
const STOPS = ".find input, .fname, .tick, .fmore";

// stopOf returns the line of the walk that el is on, or null. A control beside a
// line, such as "only" or "all", is on that line.
function stopOf(el) {
  const line = el.closest(".find, .fh, .fv, .fmore");
  return line && (line.matches(STOPS) ? line : line.querySelector(STOPS));
}

// walk moves the focus in column with the arrows down and up. An Escape on a
// line gives the keys back to the list; a search box has its own Escape. The
// page does not draw a hidden option or block, so the walk skips it.
function walk(column, event) {
  const { key, target, metaKey, ctrlKey, altKey, shiftKey, isComposing } = event;
  if (metaKey || ctrlKey || altKey || shiftKey || isComposing) return;
  const stop = stopOf(target);
  if (!stop) return;
  if (key === "ArrowDown" || key === "ArrowUp") {
    event.preventDefault();
    const stops = [...column.querySelectorAll(STOPS)];
    stops[stops.indexOf(stop) + (key === "ArrowDown" ? 1 : -1)]?.focus();
  } else if (key === "Escape" && !target.matches("input")) {
    // The browser still gets the key, and closes an open popover with it.
    leaveFocus(target);
  } else {
    return;
  }
  event.stopPropagation();
}

// keepingFocus runs draw. When draw takes the focus from a line of the walk,
// the focus goes back to the same control, or, if that control is gone, to the
// line that now has its place.
function keepingFocus(column, draw) {
  const held = document.activeElement;
  const at = column.contains(held) ? [...column.querySelectorAll(STOPS)].indexOf(stopOf(held)) : -1;
  draw();
  if (at < 0 || document.activeElement === held) return;
  const stops = column.querySelectorAll(STOPS);
  (held.isConnected ? held : stops[Math.min(at, stops.length - 1)])?.focus();
}

// FindBox is a search box of the column. Escape clears its text, and leaves the
// box when it has none. hint is the key that goes to the box, shown while it is
// empty.
function FindBox({ placeholder, label, hint, text, setText }) {
  // No key typed here reaches a key of the page, such as the Escape that closes
  // a move box.
  const keyed = (event) => {
    event.stopPropagation();
    if (event.key !== "Escape" || event.isComposing) return;
    if (text) setText("");
    else leaveFocus(event.target);
  };
  const clear = (event) => {
    event.currentTarget.parentElement.querySelector("input").focus();
    setText("");
  };
  return html`<div class="find${text ? " has" : ""}">
    <span class="glass" aria-hidden="true">⌕</span>
    <input type="text" value=${text} placeholder=${placeholder} aria-label=${label} autocomplete="off" spellcheck=${false}
      onInput=${(event) => setText(event.target.value)} onKeyDown=${keyed} />
    ${text ? html`<button type="button" class="clear" title="Clear the text (Esc)" aria-label="Clear the text" onClick=${clear}>×</button>` : hint ? html`<kbd aria-hidden="true">${hint}</kbd>` : null}
  </div>`;
}

// marked returns label with the part that holds needle marked.
function marked(label, needle) {
  // Preact writes an empty text again on each draw, so an empty part is no child.
  const [before, match, after] = parts(label, needle);
  return html`${before || null}${match ? html`<mark>${match}</mark>` : null}${after || null}`;
}

function Value({ facet, value, label, count, on, change, needle }) {
  const keepOnly = (event) => {
    event.stopPropagation();
    change((filters) => only(filters, facet, value));
  };
  return html`<div class="fv${on ? " on" : ""}${count ? "" : " zero"}" data-value=${value} onClick=${() => change((filters) => toggle(filters, facet, value))}>
    <button type="button" class="tick" role="checkbox" aria-checked=${String(on)}><span class="box" aria-hidden="true">✓</span><span class="lbl">${marked(label, needle)}</span></button>
    <button type="button" class="only" title="Only this one: untick the others" onClick=${keepOnly}>only</button>
    <span class="n">${String(count)}</span>
  </div>`;
}

// Block draws one block. text is what its own box holds. over is the text of
// the box over the blocks, "" for none, and found says how it found the block.
// A block found by its options is open and, until whole, narrowed to those that
// over keeps; it has no box of its own and does not fold.
function Block({ block, folded, fold, change, text, setText, afterOnly, over, found, whole, showWhole, line }) {
  const { facet, name, filtered, values } = block;
  const tickAll = (event) => {
    event.stopPropagation();
    change((filters) => all(filters, facet));
  };
  const byOptions = found === "options";
  const open = byOptions || !folded;
  const boxed = !byOptions && hasBox(block, folded);
  const needle = byOptions ? over : boxed ? needleOf(text) : "";
  const narrowed = needle && !(byOptions && whole) ? narrow(values, needle, afterOnly) : { found: values, alsoTicked: [] };
  const more = values.length - narrowed.found.length - narrowed.alsoTicked.length;
  const option = (v) => html`<${Value} key=${v.value} facet=${facet} ...${v} change=${change} needle=${needle} />`;
  return html`<section data-facet=${facet}>
    <div class="fh${byOptions ? " held" : ""}" onClick=${byOptions ? null : () => fold(facet)}>
      <button type="button" class="fname" aria-expanded=${String(open)}><span class="caret" aria-hidden="true">${open ? "▼" : "▶"}</span><span>${marked(name, found === "name" ? over : "")}</span>${!open && filtered ? html`<span class="fchip">filtered</span>` : null}</button>
      ${filtered ? html`<button type="button" class="all" title="Tick every value of ${name}" onClick=${tickAll}>all</button>` : null}
    </div>
    ${boxed ? html`<${FindBox} placeholder="find in ${name}" label="Find an option of ${name}" text=${text} setText=${(typed) => setText(facet, typed)} />` : null}
    ${facet === "needs" && line ? html`<div class="fline" data-line="saved-state">${line}</div>` : null}
    ${open ? narrowed.found.map(option) : null}
    ${needle && !narrowed.found.length ? html`<div class="fnone">no option has “${needle}”</div>` : null}
    ${narrowed.alsoTicked.length ? html`<div class="fkept">also ticked</div>${narrowed.alsoTicked.map(option)}` : null}
    ${byOptions && more ? html`<button type="button" class="fmore" onClick=${() => showWhole(facet)}>${more} more in ${name}</button>` : null}
    ${!open || values.length ? null : html`<div class="fv zero">nothing to choose</div>`}
  </section>`;
}

// How long the page waits before it asks again for the workflows, after a read
// that failed, in milliseconds.
const RETRY = 2000;

// createColumn draws the column into column. button and the key "[" hide and
// show the column. The key "\" focuses the search box over the blocks, and first
// shows a hidden column. onChange, onText and onRead ask for a new drawing of
// the page, which calls show: onChange after a change that the human makes to
// what the list shows, onText after a change of the text of a search box, onRead
// after the column read the workflows. onFilter is called before onChange when
// the human changes the filters. needsLine returns the line that the block
// "Needs you" shows about the project, "" for none. taskTypes returns the task types of the
// project, empty until they are read. read reads the workflows at the start,
// after profileChanged, and when a task of the last show has a status that they
// do not have, with the signal that can stop the request. again asks for a later
// call of read, after one that failed.
export function createColumn({ column, button, taskTypes, cardTypes, needsLine = () => "", onChange, onText, onRead, again, onFilter }) {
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
  const filter = (filters) => {
    onFilter();
    set({ filters });
  };
  const change = (edit) => filter(edit(state.filters));

  // The text of each search box of a block, by facet, that of the box over the
  // blocks, and the facets that it found and that the human asked to see whole.
  // None of this is state of the list, so nothing keeps it.
  let texts = new Map();
  let overText = "";
  const whole = new Set();
  function setText(facet, text) {
    texts.set(facet, text);
    onText();
  }
  function setOverText(text) {
    overText = text;
    whole.clear();
    onText();
  }
  // The "N more" button leaves the page, so the name of the block gets its
  // focus.
  function showWhole(facet) {
    whole.add(facet);
    onText();
    column.querySelector(`[data-facet="${CSS.escape(facet)}"] .fname`)?.focus();
  }
  const fold = (facet) => set({ folded: toggled(state.folded, facet) });

  function closeOrOpen() {
    state.closed = !state.closed;
    store(state);
    drawClosed();
  }
  function drawClosed() {
    document.body.classList.toggle("left-closed", state.closed);
    drawWidth();
    button.setAttribute("aria-expanded", String(!state.closed));
  }
  button.addEventListener("click", closeOrOpen);

  // drawWidth gives the page the width of the column. The window that has no
  // room for the column, a list and a detail, each at its least width, gives an
  // open detail the whole width: the body gets the class "whole".
  function drawWidth() {
    const root = document.documentElement;
    if (state.width) root.style.setProperty("--lw", `${state.width}px`);
    else root.style.removeProperty("--lw");
    const size = (name) => parseFloat(getComputedStyle(document.body).getPropertyValue(name));
    const left = state.closed ? 0 : column.getBoundingClientRect().width;
    document.body.classList.toggle("whole", innerWidth < left + size("--list-min") + size("--detail-min"));
  }
  addEventListener("resize", drawWidth);

  // installResize puts a handle on the right edge of the column, which drags its
  // width. A double click puts the default back.
  function installResize() {
    const handle = document.body.appendChild(document.createElement("div"));
    handle.className = "l-resize";
    handle.title = "Drag for the width; double click for the default";
    const draw = (width) => {
      state.width = width;
      drawWidth();
    };
    const keep = (width) => {
      draw(width);
      store(state);
    };
    handle.addEventListener("pointerdown", (down) => {
      if (down.button !== 0) return;
      down.preventDefault();
      handle.setPointerCapture(down.pointerId);
      const from = column.getBoundingClientRect().width;
      const move = (e) => draw(Math.round(Math.max(LEAST, Math.min(from + e.clientX - down.clientX, innerWidth))));
      const end = () => {
        handle.removeEventListener("pointermove", move);
        handle.classList.remove("dragging");
        document.body.classList.remove("resizing-left");
        store(state);
      };
      handle.classList.add("dragging");
      document.body.classList.add("resizing-left");
      handle.addEventListener("pointermove", move);
      handle.addEventListener("lostpointercapture", end, { once: true });
    });
    handle.addEventListener("dblclick", () => keep(0));
  }
  installResize();
  document.addEventListener("keydown", (event) => {
    if (isColumnKey(event)) closeOrOpen();
    if (!isFindKey(event)) return;
    event.preventDefault();
    const wasClosed = state.closed;
    if (wasClosed) closeOrOpen();
    // An open detail that takes the whole window covers the column.
    if (!shows(column)) {
      if (wasClosed) closeOrOpen();
      return;
    }
    const box = column.querySelector(".find-over input");
    box?.focus();
    box?.select();
  });
  drawClosed();
  // The listener runs in the capture phase, because a search box stops the
  // propagation of every key.
  column.addEventListener("keydown", (event) => walk(column, event), true);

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
      overText = "";
      whole.clear();
      filter(filters);
    },
    // profileChanged says that the project can now have another profile, whose
    // workflows the next read gets.
    profileChanged() {
      stale = true;
    },
    // show draws the column for tasks at the time now and returns what
    // columnView returns for them. above gets the values of that result and
    // returns what stands over the filters. everywhere is true for a search of
    // every task. The column then says that its filters are aside, and show
    // returns the view of no filter.
    show(tasks, now, above, everywhere) {
      statuses = tasks.map((t) => `${t.workflow}/${t.status}`);
      const view = columnView(tasks, state.filters, { workflows, taskTypes: taskTypes(), cardTypes: cardTypes() }, now);
      const { blocks } = view;
      texts = keptTexts(texts, blocks, state.folded);
      column.classList.toggle("everywhere", everywhere);
      const over = needleOf(overText);
      const drawn = blocks
        .filter((b) => b.listed)
        .map((block) => ({ block, found: over ? blockFinds(block, over) : "name" }))
        .filter((d) => d.found);
      keepingFocus(column, () =>
        render(
          html`${above(view.values)}
            <div class="lh filters"><span>Filters</span>${everywhere ? html`<span key="everywhere" class="everywherenote">put aside by the search</span>` : null}${!everywhere && Object.keys(state.filters).length ? html`<button key="all" type="button" onClick=${() => filter({})}>show everything</button>` : null}</div>
            <div class="find-over"><${FindBox} placeholder="find a filter" label="Find a filter block or an option" hint="\\" text=${overText} setText=${setOverText} /></div>
            ${drawn.map(({ block: b, found }) => html`<${Block} key=${b.facet} block=${b} folded=${state.folded.includes(b.facet)} fold=${fold} change=${change}
              text=${texts.get(b.facet) ?? ""} setText=${setText} afterOnly=${Array.isArray(state.filters[b.facet])}
              over=${over} found=${found} whole=${whole.has(b.facet)} showWhole=${showWhole} line=${needsLine()} />`)}
            ${drawn.length || !over ? null : html`<div class="fnone over">no block and no option has “${over}”</div>`}`,
          column,
        ),
      );
      return everywhere ? columnView(tasks, {}, { workflows, taskTypes: taskTypes(), cardTypes: cardTypes() }, now) : view;
    },
  };
}
