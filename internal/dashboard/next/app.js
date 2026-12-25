import { h, render } from "preact";
import htm from "htm";
import { createLoadGate } from "./load_gate.js";
import { closeRowOverlays, installActions, RowActions, shows } from "./actions.js";
import { createArrangement } from "./arrange.js";
import { createBadge } from "./badge.js";
import { createColumn } from "./column.js";
import { createDetail } from "./detail.js";
import { installFocus } from "./focus.js";
import { createFreshness } from "./freshness.js";
import { flashChanges } from "./flash.js";
import { createHold } from "./held.js";
import { createHighlight } from "./highlight.js";
import { createLoader } from "./load.js";
import { Mark, signOf } from "./marks.js";
import { needsOf } from "./needs.js";
import { createRoles } from "./roles.js";
import { formatAge, rowView } from "./row.js";
import { TaskSign, onSending } from "./sending.js";
import { createViews } from "./views.js";
import { createSearch } from "./search-box.js";
import { search } from "./search.js";

const html = htm.bind(h);

// How often the page draws the ages again, in milliseconds.
const TICK = 1000;

// How long the page waits before it reads again after a read that failed, or
// opens a stream that the browser gave up, in milliseconds.
const RETRY = 2000;

// A value that can be empty is drawn as null: Preact writes an empty text node
// again on every draw.
function Row({ task, now, lost, hidden, depth, highlightIds, waitsFor, waiting, left }) {
  const { note, type, owner, pill, session } = rowView(task, now, lost);
  const needs = needsOf(task, now, lost);
  return html`<li class=${`row${needs.length ? " needs" : ""}${task.category === "done" ? " isdone" : ""}${left ? " left" : ""}`} data-task=${task.id} data-depth=${depth || null} data-waits=${highlightIds || null} style=${depth ? `--depth:${depth}` : null} hidden=${hidden}>
    <div key="id" class="s-id">
      <div class="l1"><span key="emoji" class="emo" data-cell="emoji">${task.emoji}</span><span key="id" class="task-id" data-cell="id">${task.id}</span></div>
    </div>
    <div key="main" class="s-main">
      <div class="l1"><${TaskSign} key="sign" id=${task.id} /><span key="title" class="ttl task-title" data-cell="title" title=${task.title}>${task.title}</span></div>
      <div class="l2">
        <span key="mark" class="ns" data-cell="mark">${session && html`<${Mark} kind=${session.kind} label=${session.label} />`}</span>
        <span key="needs" class="chips" data-cell="needs">
          ${needs.length ? needs.map((n) => html`<span key=${n.kind} class=${`chip need ${n.kind.replace(" ", "-")}`} title=${n.title || null}>${n.label}</span>`) : null}
        </span>
        <span key="relations" class="chips" data-cell="relations">
          ${waitsFor ? html`<span key="waits" class="chip rel">${waitsFor}</span>` : null}
          ${waiting ? html`<button key="waiting" type="button" class="chip rel" data-act="map" title="Open the map of this task">${waiting}</button>` : null}
        </span>
        <span key="note" class="txt note" data-cell="note">${note || null}</span>
      </div>
    </div>
    <div key="status" class="s-status">
      <div class="l1"><span key="status" class="pill ${pill}" data-cell="status">${task.status}</span></div>
      <div class="l2"><span key="type" class="type" data-cell="type">${type || null}</span></div>
    </div>
    <div key="session" class="s-sess">
      <div key="agent" class="l1" data-cell="session">
        ${session ? html`<${Mark} kind=${session.kind} label=${session.label} /><span class="sk-${session.kind}">${session.agent}</span>` : owner ? html`<span class="who" title=${owner}>${owner}</span>` : null}
      </div>
      <div key="sign" class="l2 sessline" data-cell="sign" title=${session?.title || null}>
        ${session && signOf(session)}
      </div>
    </div>
    <${RowActions} task=${task} />
  </li>`;
}

function GroupHeader({ value, label, count, needs, folded, unfoldable, fold }) {
  // A press of the pointer leaves no focus behind, so that Enter then opens the
  // selected row. A press of a key (detail 0) keeps it.
  const pressed = (event) => {
    if (event.detail) document.activeElement?.blur();
    fold(value);
  };
  return html`<li class="grp" data-group=${value} onClick=${unfoldable ? null : pressed}>
    <button type="button" aria-expanded=${String(!folded)} disabled=${Boolean(unfoldable)}><span class="caret" aria-hidden="true">${folded ? "▶" : "▼"}</span><span class="gl" title=${label}>${label}</span><span class="gc">${count}</span>${needs ? html`<span class="gn">${needs} ${needs === 1 ? "needs" : "need"} you</span>` : null}</button>
  </li>`;
}

// The headers and the rows are siblings with their own keys, so a row that
// changes its group or its place stays the same element.
function TaskList({ items, now, lost, fold }) {
  return html`<ul>
    ${items.map((item) =>
      item.task
        ? html`<${Row} key=${item.task.id} ...${item} now=${now} lost=${lost} />`
        : html`<${GroupHeader} key=${`group:${item.value}`} ...${item} fold=${fold} />`,
    )}
  </ul>`;
}

// The words about a restart that waits. The header has room for two names; the
// others are in the tooltip.
function RestartWaits({ writes }) {
  const more = writes.length - 2;
  const names = more > 1 ? `${writes.slice(0, 2).join(", ")} and ${more} more writes` : writes.join(", ");
  return html`<span class="waits" title=${writes.join(", ")}>A new version is installed. The restart waits for ${names}.</span>`;
}

// The header's words about the board, and about a new version of the dashboard
// that waits to restart.
function State({ freshness, restartWaits, now }) {
  const state = freshness.state();
  if (state === "live" && restartWaits.length) return html`<${RestartWaits} writes=${restartWaits} />`;
  if (state === "live") return "Up to date";
  if (state === "connecting") return "Reading the board…";
  return html`No answer for <span class="age">${formatAge(now - freshness.answered)}</span>`;
}

// The header's words about the relay. While the board does not answer, they say
// nothing.
function Relay({ relay, now, lost }) {
  if (!relay || lost) return null;
  if (!relay.running) return html`<span class="off" title="Nothing moves a task on an outside event unless a wait polls. acs up starts the relay.">The relay does not run</span>`;
  if (!relay.last_pass) return html`<span class="on">No pass yet</span>`;
  return html`<span class="on" title="The relay runs the poll pass.">Last pass ${formatAge(now - Date.parse(relay.last_pass))} ago</span>`;
}

// The project's emoji and name in the header. A long name is cut, so its
// tooltip has all of it.
function ProjectName({ name, emoji }) {
  if (!name) return null;
  return html`${emoji ? html`<span key="emo" class="emo">${emoji}</span>` : null}<span key="nm" class="nm" title=${name}>${name}</span>`;
}

// While the board does not answer, the banner says so, with the time of the last
// read that worked.
function Banner({ freshness }) {
  if (freshness.state() !== "lost") return null;
  const { readAt } = freshness;
  return html`<div>
    <b>The board does not answer.</b>${" "}
    ${readAt && `This is the board as it was at ${new Date(readAt).toLocaleTimeString()}. What sessions do now is not known. `}The page keeps asking.
  </div>`;
}

// What a search shows under the rows. It says when nothing matches, and how
// many tasks match outside what the filters keep. Its buttons put the filters
// aside and back.
function SearchLines({ query, found, everywhere, searchEverywhere }) {
  return html`${found.shown.size ? null : html`<p key="empty" class="empty">No task ${found.outside ? "in this view " : ""}matches “${query}”.</p>`}
    ${found.outside ? html`<p key="outside" class="tail">${found.outside} more outside this view. <button type="button" onClick=${() => searchEverywhere(true)}>Search every task</button></p>` : null}
    ${everywhere ? html`<p key="everywhere" class="tail">Searching every task, not only this view. <button type="button" onClick=${() => searchEverywhere(false)}>Only this view</button></p>` : null}`;
}

installFocus();

const live = document.getElementById("live-status");
const projectBox = document.getElementById("project");
const banner = document.getElementById("banner");
const relayBox = document.getElementById("relay");
const freshness = createFreshness(Date.now());
const count = document.getElementById("count");
const list = document.getElementById("list");
const roles = createRoles({ element: document.getElementById("roles"), fetch: (path, options) => fetch(path, options) });
// The list and the strip of its pill: the pointer on either holds the list.
const listBox = document.getElementById("listbox");
const pill = document.getElementById("held");
const words = pill.querySelector(".words");

let shown = [];
let loaded = false;
const badge = createBadge({ navigator, document, matchMedia: (query) => window.matchMedia(query) });
// readMore asks for a round of reads. detail and column get it in place of
// readRound, which is made after them.
const readMore = () => readRound();
const detailRegion = document.querySelector('[data-region="detail"]');
const detail = createDetail({ region: detailRegion, again: readMore });
const controls = document.getElementById("arrange");
const select = installActions(list, () => shown, { open: detail.open, escape: detail.close, shown: detail.shown }, controls);

const highlight = createHighlight(list);

// Whether the list has the order of the statuses, which the column reads with
// the workflows. A board with no task has none to wait for.
let ordered = false;
const column = createColumn({
  column: document.getElementById("left"),
  button: document.getElementById("lefttog"),
  taskTypes: roles.taskTypes,
  cardTypes: roles.cardTypes,
  needsLine: roles.savedStateOff,
  onChange: apply,
  // The text of a search box changes no row, so what the list holds stays held.
  onText: () => draw(),
  // The list that was drawn without the order of the statuses is not kept.
  onRead: () => {
    const first = !ordered;
    ordered = true;
    if (first) apply();
    else draw();
  },
  again: readMore,
  onFilter: () => searchBox.searchEverywhere(false),
});

const arrangement = createArrangement({
  controls,
  onChange: apply,
});

const hold = createHold();
flashChanges(list);

// The boxes: of a move or a note, and of a card of the detail.
const BOXES = ".act-box, .ncard";

// A move or note box holds the list while it is open, and a card while its box
// or a button beside it has the focus.
const isHeld = () =>
  listBox.matches(":hover") || Boolean(document.querySelector(".act-box") || document.activeElement?.closest(".ncard:has(textarea)"));

// apply draws the list as it is now. A change that the human makes to what the
// list shows is never held.
function apply() {
  hold.release();
  draw();
}

// showPill writes what the list holds on the pill, and hides the pill when
// nothing is held.
function showPill(held) {
  if (words.textContent !== held) words.textContent = held;
  if (pill.hidden === Boolean(held)) pill.hidden = !held;
}

const showNow = pill.querySelector("button");
showNow.addEventListener("click", apply);
// The cursor stays in the box that holds the list.
showNow.addEventListener("mousedown", (event) => event.preventDefault());
listBox.addEventListener("pointerleave", () => draw());
// The page does not know where the focus goes, or that a box closed, until the
// event is over.
document.addEventListener("focusout", (event) => {
  if (event.target.closest(BOXES)) setTimeout(draw);
});

const views = createViews({
  title: document.getElementById("view-name"),
  current: () => ({ filters: column.filters(), ...arrangement.state() }),
  apply: ({ filters, group, order }) => {
    arrangement.set({ group, order });
    column.setFilters(filters);
  },
  onChange: () => draw(),
});

// When an open detail covers the list, the box and the menu of a row and the
// emoji picker of a view close. The detail changes its size at each switch to
// the whole window.
new ResizeObserver(() => {
  if (shows(list)) return;
  closeRowOverlays();
  views.closePicker();
}).observe(detailRegion);
const searchBox = createSearch({
  field: document.getElementById("search"),
  onChange: () => {
    // A detail of the whole width covers the list that a text narrows.
    if (searchBox.query.trim() && !shows(list)) detail.close();
    apply();
    list.scrollTop = 0;
  },
  openFirst: () => {
    const row = list.querySelector("[data-task]:not([hidden])");
    if (!row) return;
    select(row);
    detail.open(row.dataset.task);
  },
});

function draw(tasks = shown) {
  shown = tasks;
  if (loaded && !tasks.length) ordered = true;
  const now = Date.now();
  const { query, everywhere } = searchBox;
  // The filters keep what they had when the answers stopped, so that no row
  // leaves the list while there is no answer.
  const view = column.show(tasks, freshness.asOf(now), views.block, everywhere);
  const found = search(tasks, view.shown, query);
  const listed = found ? { ...view, shown: found.shown } : view;
  const text = `${listed.shown.size} ${listed.shown.size === 1 ? "task" : "tasks"}`;
  if (count.textContent !== text) count.textContent = text;
  const fresh = arrangement.show(tasks, listed, found);
  // Until the board is read there is no list to keep.
  const { items, words: held } = loaded ? hold.show(fresh, isHeld()) : { items: fresh, words: "" };
  const state = freshness.state();
  const lost = state === "lost";
  if (live.dataset.state !== state) live.dataset.state = state;
  const restartWaits = roles.restartWaits();
  live.classList.toggle("restart-waits", restartWaits.length > 0);
  render(html`<${State} freshness=${freshness} restartWaits=${restartWaits} now=${now} />`, live);
  render(html`<${Banner} freshness=${freshness} />`, banner);
  render(html`<${Relay} relay=${roles.relay()} now=${now} lost=${lost} />`, relayBox);
  render(html`<${ProjectName} name=${roles.name()} emoji=${roles.emoji()} />`, projectBox);
  roles.show(now, lost);
  render(
    html`<${TaskList} items=${items} now=${now} lost=${lost} fold=${arrangement.fold} />
      ${found && loaded ? html`<${SearchLines} query=${query.trim()} found=${found} everywhere=${everywhere} searchEverywhere=${searchBox.searchEverywhere} />` : null}`,
    list,
  );
  highlight();
  showPill(held);
  detail.show(tasks, now, loaded, lost);
  // Until the first read, the badge keeps what an earlier window set. With no
  // answer, it keeps the count of the last one.
  if (loaded) badge(tasks, roles.name(), freshness.asOf(now));
}

onSending(() => draw());

const load = createLoader({
  fetch,
  draw: (tasks) => {
    loaded = true;
    draw(tasks);
  },
  // A write of the same value is a change of the page too.
  mark: (sequence) => {
    if (live.dataset.sequence !== sequence) live.dataset.sequence = sequence;
  },
});

// A silent stream can be a connection that is dead with no error, which gives
// no frame again, so the page opens a new one.
setInterval(() => {
  if (freshness.listen(Date.now())) {
    stream.close();
    connect();
  }
  draw();
}, TICK);

// A read that is waiting for its next try.
let retry;

// Whether the board can have changed since the last round of reads started.
let stale = false;

// Every read that follows a frame of the stream goes through this gate: one
// round of reads runs at a time, and the frames that arrive during a round
// share the next one. A round first reads what the open task and the column lack.
// If the board can have changed, it also reads the list and the project, and
// after the list answers, it reads what the open task and the column lack then.
const readRound = createLoadGate((signal) => {
  const rest = () => (signal.aborted ? null : Promise.all([detail.read(signal), column.read(signal)]));
  const lacked = Promise.resolve().then(rest);
  if (!stale) return lacked;
  stale = false;
  const read = freshness.load();
  const tasks = load(signal);
  const project = roles.load(signal);
  Promise.all([tasks, project]).then(
    () => {
      read.ok(Date.now());
      draw();
    },
    (err) => {
      console.error("acs dashboard: could not load the board", err);
      read.fail(Date.now());
      draw();
      // While the stream is broken, the page reads again when it opens.
      clearTimeout(retry);
      retry = setTimeout(() => freshness.streaming && reload(), RETRY);
    },
  );
  return Promise.allSettled([tasks.finally(() => lacked.then(rest)), project]);
});

function reload() {
  stale = true;
  readRound();
}

function heard() {
  freshness.heard(Date.now());
  reload();
}

// The workflows can differ when the server or the project changed.
function heardProject() {
  column.profileChanged();
  heard();
}

// A sign of life says nothing of a change. After a silence or a break it does
// say that the stream is back, and the board can have changed in between.
function alive() {
  const silent = !freshness.streaming;
  freshness.heard(Date.now());
  if (silent) reload();
}

let stream;

// connect opens the stream. The browser connects it again by itself after a
// network error, but not after an answer that is no stream.
function connect() {
  stream = new EventSource("/api/stream");
  stream.onopen = heardProject;
  stream.onerror = () => {
    freshness.broke(Date.now());
    draw();
    if (stream.readyState === EventSource.CLOSED) setTimeout(connect, RETRY);
  };
  stream.onmessage = heard;
  stream.addEventListener("project", heardProject);
  stream.addEventListener("refresh", heard);
  stream.addEventListener("alive", alive);
}

connect();
draw();
reload();
