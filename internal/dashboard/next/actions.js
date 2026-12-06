// What the human can do on a task from its row: the overlay of actions, the box
// of a move's note or of a note alone, the menu, the selection and the keys. The
// server says which moves there are and which of them need a note.

import { h, render } from "preact";
import htm from "htm";
import { createDrafts, draftKey } from "./drafts.js";
import { leaveFocus } from "./focus.js";
import { OVER } from "./row.js";
import { SendButton, during, onSending, sendingOf } from "./sending.js";
import { elapsedLine } from "./sending-state.js";
import { browserStorage } from "./store.js";

const html = htm.bind(h);

// How long a refusal with no box of its own stays on the page, in milliseconds.
const NOTICE_FOR = 6000;

// isWeb says whether the page can open url itself.
export const isWeb = (url) => /^https?:\/\//i.test(url || "");

// windows returns the sessions of task whose window the server can show, the
// status owner's first.
export const windows = (task) =>
  (task.sessions || [])
    .filter((s) => s.can_focus && s.ref && !OVER.has(s.state))
    .sort((a, b) => (b.agent === task.owner) - (a.agent === task.owner));

// onRow returns the moves that the row of task offers, in the order that the
// server numbers them.
const onRow = (task) => (task.moves || []).filter((m) => m.shortcut).sort((a, b) => a.shortcut - b.shortcut);

// RowActions is the overlay of one row.
export function RowActions({ task }) {
  const [session] = windows(task);
  const pr = task.links?.pr;
  const moves = onRow(task).map(
    (m) => html`<button key=${`move:${m.name}`} type="button" class="mv" data-act="move" data-move=${m.name} title=${`Move to ${m.to}; you can add a note`}>→ ${m.name}</button>`,
  );
  // The moves of a list give way in a narrow row. With no list, the actions are
  // as wide as they are.
  const listed = task.shortcuts_listed;
  return html`<div key="actions" class=${listed ? "s-act listed" : "s-act"} data-cell="actions">
    ${listed && moves.length > 0 ? html`<span key="moves" class="moves">${moves}</span>` : moves}
    <button key="note" type="button" class="mv ghost" data-act="note" title="Write a note on this task (n)">✎ note</button>
    <span key="sep" class="vsep" />
    ${session && html`<${SendButton} key="window" class="nav" data-act="window" title=${`Go to the ${session.agent} session's window (f)`} busy=${Boolean(sendingOf(focusKey(task.id, session.agent)))} action="open">⧉ window<//>`}
    ${isWeb(pr) && html`<a key="pr" class="nav" data-act="pr" href=${pr} target="_blank" rel="noopener noreferrer" title=${`${pr} (p)`}>↗ PR</a>`}
    <button key="more" type="button" class="nav" data-act="more" title="Every move and link" aria-label="Every move and link">⋯</button>
  </div>`;
}

const drafts = createDrafts(browserStorage);

let list;
let tasks = () => [];
let detail;
let controls;
let layer;
let box = null;
let menu = null;
let notice = "";
let noticeTimer;

const taskOf = (id) => tasks().find((t) => t.id === id);

// post sends body to path of the API. The error of a refusal has the server's
// message, and its property answer has the whole body of the reply.
export async function post(path, body) {
  const res = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (res.ok) return;
  const answer = await res.json().catch(() => ({}));
  throw Object.assign(new Error(answer.error || `${path}: ${res.status}`), { answer });
}

// say shows text on the page for a time, or with "" takes it away.
export function say(text) {
  clearTimeout(noticeTimer);
  notice = text;
  if (text) noticeTimer = setTimeout(() => say(""), NOTICE_FOR);
  draw();
}

const tell = (promise) => promise.catch((err) => say(err.message));

// copyId writes the id of a task to the clipboard and says whether it did. A
// page that is not served from a secure origin has no clipboard at all.
async function copyId(id) {
  try {
    await navigator.clipboard.writeText(id);
    say(`Copied ${id}`);
  } catch {
    say(`Could not copy ${id}`);
  }
}

// taskPath returns the API path of the task with the given id.
export const taskPath = (id) => `/api/tasks/${encodeURIComponent(id)}`;

// opening runs send, a request that opens something of task, unless the one of
// key runs already, and shows a refusal.
function opening(key, task, send) {
  if (!sendingOf(key)) tell(during(key, { task: task.id, action: "open" }, send));
}

// focusKey, linkKey and folderKey name the requests that open something of the
// task with the given id.
export const focusKey = (id, agent) => `focus:${id}:${agent}`;
export const linkKey = (id, kind) => `link:${id}:${kind}`;
export const folderKey = (id, way) => `folder:${id}:${way}`;

// focusWindow asks the server to show the window of session, one of task.
export function focusWindow(task, session = windows(task)[0]) {
  if (session) opening(focusKey(task.id, session.agent), task, () => post("/api/sessions/focus", { task: task.id, agent: session.agent }));
}

// openLink opens a link of task: a web page in a new tab, and a file through the
// server, which the page cannot open itself.
export function openLink(task, kind) {
  if (task.openable_links?.includes(kind)) opening(linkKey(task.id, kind), task, () => post(`${taskPath(task.id)}/open`, { kind }));
  else if (isWeb(task.links?.[kind])) window.open(task.links[kind], "_blank", "noopener,noreferrer");
}

// onMac says whether the file manager of this system is Finder.
const onMac = /Mac/i.test(navigator.platform || "");

// FOLDER_WAYS are the ways to open a task's working folder, each with the words
// of its action.
export const FOLDER_WAYS = [
  { way: "files", label: onMac ? "Open in Finder" : "Open folder" },
  { way: "terminal", label: "Open in terminal" },
];

// openFolder asks the server to open the working folder of task, in the file
// manager (way "files") or in a terminal (way "terminal"). The request names no
// path: the server opens the folder that the task records.
export function openFolder(task, way) {
  if (task.openable_workdir?.includes(way)) opening(folderKey(task.id, way), task, () => post(`${taskPath(task.id)}/open`, { workdir: way }));
}

// openBox opens the box of a move of task, or with no move that of a note, under
// the rectangle of what the human pressed. ofRow says that a row opened it.
export function openBox(task, move, anchor, ofRow = false) {
  const key = draftKey(task.id, move?.name);
  box = { key, task: task.id, move, from: task.status, text: drafts.get(key), error: "", ofRow };
  menu = null;
  draw();
  const el = layer.querySelector(".act-box");
  place(el, anchor.right - el.offsetWidth, anchor.bottom + 6, anchor.top - 6);
  const area = el.querySelector("textarea");
  area.focus();
  area.setSelectionRange(area.value.length, area.value.length);
}

// place puts el at left and top, inside the window. When el does not fit
// below top, place puts the bottom edge of el at the height above.
function place(el, left, top, above) {
  const below = top + el.offsetHeight <= innerHeight - 8;
  el.style.left = `${Math.max(8, Math.min(left, innerWidth - el.offsetWidth - 8))}px`;
  el.style.top = `${Math.max(8, below ? top : above - el.offsetHeight)}px`;
}

function closeBox() {
  box = null;
  draw();
}

// needsText says whether the box b needs a text: a note alone does, and a move
// does when the server says so.
export const needsText = (b) => !b.move || b.move.note_mandatory;

async function send() {
  const sent = box;
  // A box that the human closes and opens again stays off until the answer.
  if (!sent || sendingOf(sent.key) || (needsText(sent) && !sent.text.trim())) return;
  const path = taskPath(sent.task);
  const text = sent.text;
  sent.error = "";
  const facts = { task: sent.task, action: sent.move ? "move" : "note", move: sent.move?.name, seen: () => box?.key === sent.key };
  try {
    // The name of the move makes the server refuse it for a task that left the
    // status of the box, where the target alone could make another move.
    await during(sent.key, facts, () =>
      sent.move ? post(`${path}/move`, { to: sent.move.to, transition: sent.move.name, note: text.trim() }) : post(`${path}/note`, { text: text.trim() }),
    );
    drafts.drop(sent.key, text);
    if (box?.key === sent.key) closeBox();
  } catch (err) {
    if (box?.key === sent.key) {
      box.error = err.message;
      draw();
    } else {
      say(`${sent.task}: ${err.message}`);
    }
  }
}

function typed(e) {
  box.text = e.target.value;
  drafts.set(box.key, box.text);
  draw();
}

function Box({ box }) {
  const { move } = box;
  const must = needsText(box);
  const request = sendingOf(box.key);
  const busy = Boolean(request);
  const elapsed = request && elapsedLine(request, Date.now());
  return html`<div class="act-box" role="dialog" aria-label=${move ? move.name : "Note"} data-task=${box.task} data-move=${move?.name}>
    <div class="ph"><b>${move ? `→ ${move.name}` : "✎ Note"}</b><span>${move ? `${box.task}: ${box.from} → ${move.to}` : box.task}</span></div>
    <textarea value=${box.text} readOnly=${busy} onInput=${typed}
      onKeyDown=${(e) => {
        if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
          e.preventDefault();
          send();
        }
      }}
      placeholder=${must ? (move ? "This one needs a note: say why" : "The note") : "A note, if you want one"} />
    ${box.error && html`<div class="pe" role="alert">${box.error}</div>`}
    <div class="pf">
      <span class="hint">${elapsed || `${move && must ? "note required · " : ""}⌘↵ sends · esc keeps the text`}</span>
      <button type="button" class="mini" onClick=${closeBox}>${busy ? "Close" : "Cancel"}</button>
      <${SendButton} class="mini pri" data-act="send" busy=${busy} action=${move ? "move" : "note"} disabled=${must && !box.text.trim()} onClick=${send}>${move ? "Move" : "Add the note"}<//>
    </div>
  </div>`;
}

function openMenu(task, left, top) {
  menu = { task: task.id, left, top };
  box = null;
  draw();
  place(layer.querySelector(".act-menu"), left, top, top);
}

// closeMenu is outside Menu, whose prop hides the variable of the open menu.
function closeMenu() {
  menu = null;
  draw();
}

function Menu({ menu }) {
  const task = taskOf(menu.task);
  if (!task) return null;
  const anchor = { right: menu.left + 400, top: menu.top, bottom: menu.top };
  const item = (props, label, hint, run) =>
    html`<button type="button" role="menuitem" ...${props}
      onClick=${() => {
        closeMenu();
        run?.();
      }}>${label}${hint && html`<span>${hint}</span>`}</button>`;
  const moves = [...onRow(task), ...(task.moves || []).filter((m) => !m.shortcut)];
  return html`<div class="act-menu" role="menu">
    <div role="group">
      <div class="mh">Moves from ${task.status}</div>
      ${moves.map((m) => item({ "data-move": m.name }, `→ ${m.name}`, m.to, () => openBox(task, m, anchor, true)))}
      ${!moves.length && item({ disabled: true }, "No move is yours here")}
      ${item({}, "✎ Note", "n", () => openBox(task, null, anchor, true))}
    </div>
    <div class="sep" />
    <div role="group">
      <div class="mh">Go to</div>
      ${Object.entries(task.links || {}).map(([kind, url]) =>
        item(
          { "data-link": kind, title: url, disabled: !isWeb(url) && !task.openable_links?.includes(kind) },
          `↗ ${kind}`,
          url.replace(/^[a-z]+:\/\//i, "").slice(-30),
          () => openLink(task, kind),
        ),
      )}
      ${task.workdir &&
      FOLDER_WAYS.map(({ way, label }) =>
        item({ "data-folder": way, title: task.workdir, disabled: !task.openable_workdir?.includes(way) }, `▤ ${label}`, "", () => openFolder(task, way)),
      )}
      ${windows(task).map((s) =>
        item({}, `⧉ ${s.agent}`, "window", () => focusWindow(task, s)),
      )}
    </div>
    <div class="sep" />
    ${item({}, "Copy the id", null, () => copyId(task.id))}
  </div>`;
}

function draw() {
  render(
    html`${box && html`<${Box} key=${box.key} box=${box} />`}
      ${menu && html`<${Menu} menu=${menu} />`}
      ${notice && html`<div class="act-notice" role="status">${notice}</div>`}`,
    layer,
  );
}

// The selection is an attribute of the row, which a new drawing of the list
// leaves in place.
const selected = () => list.querySelector("[data-task][data-selected]");

function select(row) {
  const old = selected();
  if (old === row) return;
  old?.removeAttribute("data-selected");
  row?.setAttribute("data-selected", "");
  row?.scrollIntoView({ block: "nearest" });
}

// shows says whether el is drawn for the human. A filter can hide a row, and an
// open detail that takes the whole window hides the column and the list.
export const shows = (el) => el.checkVisibility({ visibilityProperty: true });

// step selects the next row that shows after the selected one, or before it
// when by is negative. A selected row that does not show keeps its place: with
// no row that way, the nearest one on the other side takes the selection. With
// no row that shows, the selection stays.
function step(by) {
  const rows = [...list.querySelectorAll("[data-task]")];
  const current = selected();
  const at = rows.indexOf(current);
  if (at < 0) {
    select(rows.find(shows));
    return;
  }
  const after = rows.slice(at + 1);
  const before = rows.slice(0, at).reverse();
  const [ahead, behind] = by > 0 ? [after, before] : [before, after];
  select(ahead.find(shows) ?? (shows(current) ? current : (behind.find(shows) ?? current)));
}

function act(button, row) {
  const task = taskOf(row.dataset.task);
  if (!task) return;
  const rect = button.getBoundingClientRect();
  switch (button.dataset.act) {
    case "move": {
      const move = task.moves?.find((m) => m.name === button.dataset.move);
      if (move) openBox(task, move, rect, true);
      break;
    }
    case "note":
      openBox(task, null, rect, true);
      break;
    case "window":
      focusWindow(task);
      break;
    case "map":
      select(row);
      detail.open(task.id, "map");
      break;
    case "more":
      openMenu(task, rect.left, rect.bottom + 4);
      break;
  }
}

// closeRowOverlays closes the menu of a row, and a box that a row opened. The
// text of the box stays in the drafts.
export function closeRowOverlays() {
  if (!menu && !box?.ofRow) return;
  menu = null;
  closeBox();
}

const inOverlay = (el) => el.closest(".act-box, .act-menu");

// Whether the last press closed the box or the menu.
let dismissed = false;

// A press outside closes the box or the menu. A click cannot tell: a selection
// of text that starts in the box and ends outside it clicks outside. The pill
// of the held list leaves them: it only brings the list up to date.
function pressed(e) {
  dismissed = false;
  if (inOverlay(e.target) || e.target.closest("#held") || !(menu || box)) return;
  dismissed = true;
  menu = null;
  closeBox();
}

// A control of a row, whose click is no click on the row.
const CONTROL = "[data-act], a, button, input, select, textarea, label, summary";

// selectsText says whether text of el is selected, as after a drag over it.
function selectsText(el) {
  const selection = getSelection();
  return !selection.isCollapsed && selection.containsNode(el, true);
}

function clicked(e) {
  if (inOverlay(e.target)) return;
  const row = list.contains(e.target) && e.target.closest("[data-task]");
  if (!row) return;
  const control = e.target.closest(CONTROL);
  if (control) {
    if (control.matches("[data-act]")) act(control, row);
    return;
  }
  if (selectsText(row)) return;
  // A click that closed a box or a menu only selects its row.
  if (dismissed) {
    select(row);
    return;
  }
  if (detail.shown() === row.dataset.task) {
    detail.escape();
    select(null);
    return;
  }
  select(row);
  detail.open(row.dataset.task);
}

function rightClicked(e) {
  const row = e.target.closest("[data-task]");
  const task = row && taskOf(row.dataset.task);
  if (!task) return;
  e.preventDefault();
  openMenu(task, e.clientX, e.clientY);
}

const isTyping = (el) => el.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(el.tagName);

const ROW_KEYS = new Set(["j", "k", "m", "n", "f", "p"]);

function keyed(e) {
  if (e.isComposing) return;
  const modified = e.metaKey || e.ctrlKey || e.altKey;
  // A select of the list that the human closes with no choice keeps the focus,
  // and the browser says nothing about it. So Escape or a row key there gives
  // the focus up, and the same press of a row key acts on the list.
  const left = e.target.tagName === "SELECT" && controls.contains(e.target) && !modified && (e.key === "Escape" || ROW_KEYS.has(e.key));
  if (left) {
    e.preventDefault();
    leaveFocus(e.target);
  }
  if (e.key === "Escape") {
    // The browser closes an open popover itself.
    if (document.querySelector(":popover-open")) return;
    if (menu || box) {
      menu = null;
      closeBox();
    } else if (!isTyping(e.target) && !detail.escape()) {
      select(null);
    }
    return;
  }
  if ((isTyping(e.target) && !left) || modified) return;
  if (e.key === "j" || e.key === "k") {
    e.preventDefault();
    step(e.key === "j" ? 1 : -1);
    return;
  }
  const row = selected();
  // A row that does not show stays selected, and no key acts on it.
  const task = row && shows(row) && taskOf(row.dataset.task);
  if (!task) return;
  // Enter on a button or a link is a press of that.
  if (e.key === "Enter" && !e.target.closest("button, a, summary")) {
    e.preventDefault();
    detail.open(task.id);
    return;
  }
  const rect = row.getBoundingClientRect();
  // preventDefault keeps the key out of the box that it opens.
  if (e.key === "m" && task.moves?.length) {
    e.preventDefault();
    openBox(task, task.moves[0], rect, true);
  } else if (e.key === "n") {
    e.preventDefault();
    openBox(task, null, rect, true);
  } else if (e.key === "f") {
    focusWindow(task);
  } else if (e.key === "p" && isWeb(task.links?.pr)) {
    openLink(task, "pr");
  }
}

// installActions makes the rows of listElement selectable and their actions
// work. shown returns the tasks that the list draws. detailOfRows.open opens
// the detail of a task by its id, at the tab that a second argument names.
// detailOfRows.escape, which Escape calls, closes the detail and says whether
// one was open. detailOfRows.shown returns the id of the task whose detail is
// open, or "". controlsElement holds the controls of the list; a row key
// pressed on a select there acts on the list. installActions returns the
// function that selects a row.
export function installActions(listElement, shown, detailOfRows, controlsElement) {
  list = listElement;
  tasks = shown;
  detail = detailOfRows;
  controls = controlsElement;
  layer = document.body.appendChild(document.createElement("div"));
  onSending(draw);
  document.addEventListener("pointerdown", pressed);
  document.addEventListener("click", clicked);
  document.addEventListener("keydown", keyed);
  list.addEventListener("contextmenu", rightClicked);
  return select;
}
