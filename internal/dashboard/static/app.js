// acs dashboard: the picture (ACS-73) and acting on it (ACS-74). Plain ES
// module, no build step. This file draws only what the API already says —
// which layer and shelf a status sits in (workflow.layers/.shelf), which
// column a task's chip belongs under (task.column), a workflow's own live
// counts for its heading bar (workflow.counts.active/.needs_you, ACS-112),
// whether a move needs a note before it is sent
// (workflow.transitions[].note_mandatory), every
// free-text field rendered as safe HTML in its own "_html" twin (a URL or a
// task ID in it is already a real link — task.body_html/body_human_html/
// last_note_html, a history entry's summary_html, an event's summary_html,
// and needs-you's own message_html/needs_html/excerpt_html/question_html/
// text_html; see [htmlEl], ACS-106) — all computed on the server
// (internal/dashboard/*.go), so nothing here decides a rule the API could
// decide instead, and never looks for a link in plain text itself. Every
// write goes through the same JSON endpoints a script could call; this
// file only builds the buttons.

import { nextClickState, tabForSelection } from "./selection.js";
import { notifyToggleView } from "./notify_toggle.js";
import {
  wireResize,
  NEEDS_YOU_MIN_WIDTH,
  NEEDS_YOU_MAX_WIDTH_RATIO,
  NEEDS_YOU_DEFAULT_WIDTH,
} from "./panel_resize.js";
import { dashboardTitle } from "./tab_title.js";
import { emojiPrefix } from "./emoji_prefix.js";
import { createLoadGate, drawnSequence } from "../next/load_gate.js";
import { applyDoneSelection, renderDoneList } from "./done_list.js";
import { keepFocus, keyFocus } from "./focus_keeper.js";
import { appendRejectControl, rejectKey } from "./assumption_actions.js";
import {
  DEFAULT_FINISHED,
  FINISHED_ALL,
  dependencyEdges,
  dependencyNodes,
  parseFinished,
  BOX_GAP,
  BOX_TITLE_HEIGHT,
  boxElkId,
  elkGraph,
  layoutResult,
  layoutSignature,
  pathData,
  readingOrder,
  statusOf,
} from "./dependency_view.js";
import { decodeGroupParam, encodeGroupParam, groupTree, groupableKeys, toggleGroupKey } from "./grouping.js";
import { clearDrawnArrows, dependencyPairs, dependencyPath, landingOffsets, relatedIds, relationRows } from "./dependency_overlay.js";
import { readCollapsedWorkflows, isWorkflowCollapsed, toggleCollapsedWorkflow } from "./workflow_collapse.js";
import { attachCopyButtons, browserCopyEnv } from "./copy_button.js";
import { buildMoveGroups } from "./move_groups.js";
import { ageText, chipSessionLines, sessionIsLive, silentText, toolAgeText } from "./chip_sessions.js";
import {
  taskMatchesFilter,
  filterNeedsYou,
  needsYouIDs,
  availableFilterKeys,
  boardPropertyValues,
  dropdownValues,
  narrowDropdownValues,
  idsFromPaste,
  isLabelKey,
  FIXED_PROPERTIES,
  withAllSelected,
  withNoneSelected,
  chipSummary,
  encodeFilterParams,
  decodeFilterParams,
  propertyTitle,
} from "./label_filter.js";

const SVG_NS = "http://www.w3.org/2000/svg";

const state = {
  project: null,
  workflows: [],
  tasks: [],
  needsYou: null,
  tasksById: new Map(),
  selectedId: null,
  selectedTask: null, // the full `GET /api/tasks/{id}` view of selectedId, once loaded
  allDeps: false,
  view: "dependencies", // "dependencies" or "workflows": which picture #graphs draws
  finished: DEFAULT_FINISHED, // how many hops from open work the dependency view draws finished tasks: a number, or "all"
  viewChanged: false, // the next render follows a switch of view, so no chip glides to its new place
  groupBy: [], // the property keys the dependency view nests its boxes by, in order
  depView: null, // what the dependency view last drew: {nodes, edges, canvas, svg, sizes, signature}
  depLayout: null, // the last layout ELK returned: {signature, width, height, positions, paths}
  pendingReveal: null, // a task id whose chip scrolls into view once the layout places it
  openDone: new Set(), // names of done statuses whose list the human opened
  rightTab: "needs", // what the right column shows: "needs" or "task" (ACS-146)

  // filter is the filter bar's own selection (ACS-131, ACS-177): a
  // Map<key, Set<value>>, in the order each property was added — the chip
  // order. A key is a fixed property ("status") or "label:NAME". A property
  // in it hides every chip, and filters every event of the event panel,
  // whose own task has no value among its selected set (an OR within the
  // property, an AND across properties — see [taskMatchesFilter],
  // static/label_filter.js). Read from the URL on load
  // ([readFilterFromURL]) and written back to it on every change
  // ([writeFilterToURL]), so a reload or a shared link keeps it.
  filter: new Map(),
};

// ui holds transient, per-interaction state that a data refresh must not
// lose while it is in use: which move's note box or force confirmation is
// open, the text typed into it so far, and the refusal text of the last
// attempt, each keyed by [actionKey]. It is never sent anywhere itself.
const ui = {
  // openSessionGroups holds the grouped session lines of the task tab that
  // the human opened, each keyed by task, agent and state.
  openSessionGroups: new Set(),
  noteFor: null,
  // noteTexts maps the [actionKey] of a move, or the key of a rejection, to
  // the note typed for it and not yet sent.
  noteTexts: new Map(),
  // noteRounds maps the [actionKey] of a typed move note to its task and the
  // time that the task entered the status it then had ([settleNotes]).
  noteRounds: new Map(),
  forceFor: null,
  errorFor: null,
  errorText: "",
  // standaloneNoteTexts maps a task id, and answerTexts an [answerKey], to
  // the text typed there and not yet sent.
  standaloneNoteTexts: new Map(),
  answerTexts: new Map(),
  // answeredElsewhere holds the [answerKey] of each question that was
  // answered elsewhere while its box had the focus or unsent text. The box
  // stays until the human discards it.
  answeredElsewhere: new Set(),
  // sendingAnswers holds the [answerKey] of each answer whose request is in
  // flight.
  sendingAnswers: new Set(),
  // questionsSeen maps an [answerKey] to the question that "Needs you" drew
  // for it, for the box that stays after the question closes.
  questionsSeen: new Map(),
  priorityDraft: null,

  // pendingFor is the actionKey of a move, an answer or a force whose
  // request is in flight, so a long move (one whose transition runs a
  // check) shows that it runs, not a button that looks like nothing is
  // happening.
  pendingFor: null,

  // focusErrorFor/focusErrorText hold a "jump to a window" refusal
  // (ACS-97), keyed by [actionKey] the same as errorFor/errorText. Unlike a
  // move's own error box, nothing else ever revisits a focus button to
  // clear it, so sendFocus times it out for itself instead of leaving it
  // until the next click.
  focusErrorFor: null,
  focusErrorText: "",
  // openErrorFor/openErrorText hold the refusal to open a file link, keyed
  // by [actionKey] of the task and the link's kind.
  openErrorFor: null,
  openErrorText: "",

  // filterOpen names which of the filter's own dropdowns is
  // open — a property key for its chip's own values dropdown, "__add__" for
  // the (+) menu, or null for none; at most one at a time. filterQuery
  // is the text typed into the open chip's own narrowing search box, reset
  // whenever a different dropdown opens ([setFilterOpen]).
  filterOpen: null,
  filterQuery: "",
};

// markPending disables btn and sets its own label to "running…" while
// ui.pendingFor is key; every button a write can come from calls this right
// after it builds it.
function markPending(btn, key, runningLabel) {
  if (ui.pendingFor === key) {
    btn.disabled = true;
    btn.textContent = runningLabel || "running…";
  }
}

const OWNER_KIND_ICON = { human: "H", agent: "A", "project-role": "R", none: "\u2013" };
const OWNER_KIND_LABEL = {
  human: "the human",
  agent: "an agent type",
  "project-role": "a project-wide role",
  none: "no owner",
};

const SESSION_LABEL = {
  spawned: "spawned",
  started: "running",
  waiting: "waits for input",
  stopped: "stopped",
  ended: "ended",
  closed: "closed",
  none: "no session",
};

function applyThemeOverride() {
  const theme = new URLSearchParams(location.search).get("theme");
  if (theme === "dark" || theme === "light") {
    document.documentElement.dataset.theme = theme;
  }
}

// applyDeepLinkOverride reads the same kind of query parameter [applyThemeOverride]
// does, for the same reason: a reproducible screenshot, or a link that opens
// straight to one task. select names a task to select once the first load
// finishes (as if its chip had been clicked, which shows its tab in the
// right column too); open_move names a transition of the
// selected task whose note box to open (as if its "+ note" or "note…"
// control had been clicked). None of these ever sends a request on their
// own — only what a human's own later click sends does — so a link that
// carries them is never more than a deep link into a read state.
function applyDeepLinkOverride() {
  const q = new URLSearchParams(location.search);
  const select = q.get("select");
  if (!select || !state.tasksById.has(select)) return;
  selectTask(select, { toggle: false });
  revealChip(select, { block: "center" });
  if (q.get("open_move")) {
    ui.noteFor = actionKey(select, q.get("open_move"));
  }
  rerenderSelectionUI();
}

// applyEventDeepLinkOverride is [applyDeepLinkOverride] for the event panel:
// &events=1 opens it, the same as a click on the collapsed bar; with it,
// &expand_event=SEQ also opens that event's own output details, as if its
// summary had been clicked (a reproducible screenshot of a check or an
// action event's own output). Run once the panel's first page of events has
// loaded ([reloadEvents]), so the row to expand already exists.
function applyEventDeepLinkOverride() {
  const q = new URLSearchParams(location.search);
  if (q.get("events") !== "1") return;
  eventPanel.open = true;
  const panel = document.getElementById("event-panel");
  if (panel) panel.hidden = false;
  renderEventBar();
  renderEventList();
  const expand = q.get("expand_event");
  if (!expand) return;
  const details = document.querySelector(`.event-row[data-sequence="${expand}"] details`);
  if (details) details.open = true;
}

// applyTaskHashSelection reads a "#task=ID" URL hash and selects that task,
// the same as clicking its own chip does (scrolls to it, shows its
// tab): what a click on a task-link anchor leaves behind, one the
// server renders into a task's body, a note, an assumption, a history
// entry or an event's own summary wherever it finds a task ID in that text
// (ACS-106). The browser's own same-page navigation to a "#" URL already
// sends no request and reloads nothing; this only reacts to the hash it
// leaves behind, on the initial load and on every later "hashchange" (a
// second click on a link already selected does not fire one, since the
// hash does not change, but the task is already selected either way). An
// ID the page has not loaded, or none at all, is left alone.
function applyTaskHashSelection() {
  const m = /^#task=(.+)$/.exec(location.hash);
  if (!m) return;
  const id = decodeURIComponent(m[1]);
  if (!state.tasksById.has(id)) return;
  focusTask(id);
}

// --- attention: the tab title and the favicon (D23, ACS-75, ACS-110) ------

// needsYouCount is the count [renderHeader] puts in the tab title: every
// item the "Needs you" column shows, across its six kinds.
function needsYouCount() {
  const n = state.needsYou;
  if (!n) return 0;
  return (
    (n.waiting || []).length +
    (n.unwatched || []).length +
    (n.silent || []).length +
    (n.needs || []).length +
    (n.questions || []).length +
    (n.assumptions || []).length
  );
}

// drawCountMark paints [ACS-75]'s own count mark — a solid disc with a
// white dot at its own center — on ctx, centered at (cx, cy) with radius r.
function drawCountMark(ctx, cx, cy, r) {
  ctx.fillStyle = "#3860c9";
  ctx.beginPath();
  ctx.arc(cx, cy, r, 0, Math.PI * 2);
  ctx.fill();
  ctx.fillStyle = "#ffffff";
  ctx.beginPath();
  ctx.arc(cx, cy, r * 0.4, 0, Math.PI * 2);
  ctx.fill();
}

// faviconMarkHref is the small canvas-drawn mark [updateAttention] switches
// the favicon to, alone, once the count is not zero on a project with no
// own emoji; built once, since a canvas data URL never changes.
let faviconMarkHref = null;

function faviconMark() {
  if (faviconMarkHref) return faviconMarkHref;
  const canvas = document.createElement("canvas");
  canvas.width = 32;
  canvas.height = 32;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  drawCountMark(ctx, 16, 16, 15);
  faviconMarkHref = canvas.toDataURL("image/png");
  return faviconMarkHref;
}

// projectFaviconHrefs caches the two favicon variants a project's own
// emoji draws (ACS-126) — plain, and with [ACS-75]'s own count mark over
// its own corner — keyed by emoji, since a project's emoji never changes
// while the page runs.
let projectFaviconHrefs = null;

// projectFavicon draws emoji centered on a 64-pixel canvas, in the
// system's own emoji font, with [drawCountMark] over its own bottom-right
// corner when withMark is true — the favicon a project with its own
// emoji shows, regardless of the "Needs you" count, with the mark added
// only once that count is not zero.
function projectFavicon(emoji, withMark) {
  if (!projectFaviconHrefs || projectFaviconHrefs.emoji !== emoji) {
    projectFaviconHrefs = { emoji };
  }
  const key = withMark ? "marked" : "plain";
  if (projectFaviconHrefs[key]) return projectFaviconHrefs[key];
  const canvas = document.createElement("canvas");
  canvas.width = 64;
  canvas.height = 64;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.font = '48px "Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", sans-serif';
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText(emoji, 32, 34);
  if (withMark) drawCountMark(ctx, 50, 50, 13);
  const href = canvas.toDataURL("image/png");
  projectFaviconHrefs[key] = href;
  return href;
}

// updateAttention sets the tab's own title, from the project's name and
// the current "Needs you" count (D23, ACS-110), and the favicon, from the
// project's own emoji, if it has one, and that same count (ACS-126): the
// dashboard interrupts the human so they need not watch it. The title
// never repeats the project's emoji — the favicon already carries it
// (ACS-133).
function updateAttention() {
  const count = needsYouCount();
  document.title = dashboardTitle(state.project.name, count);
  const favicon = document.getElementById("favicon");
  if (!favicon) return;
  if (state.project.emoji) {
    favicon.href = projectFavicon(state.project.emoji, count > 0) || "data:,";
    return;
  }
  const mark = count > 0 ? faviconMark() : null;
  favicon.href = mark || "data:,";
}

// --- notifications (D23, ACS-75, ACS-100) -----------------------------------
//
// The page never asks for the browser's own permission on load — only a
// click on the header's own control does, and that control also turns
// notifications back off; the choice is kept in the browser
// (localStorage), never sent anywhere. Which event notifies, and what it
// says, is decided entirely on the server (eventView.notify/notify_title/
// notify_text — see internal/dashboard/views.go): this file only asks
// whether the human turned the feature on, and whether the browser has
// granted it.
//
// Granted permission does not guarantee a notification reaches the screen:
// the operating system can still block the browser itself from showing one,
// silently, with no error either side of the page can see (the usual case
// on macOS — see docs/dashboard-api.md). So the moment the toggle turns on,
// it fires one test notification, the only way the human can confirm the
// whole chain with their own eyes; a construction error or the
// notification's own error event, when the browser does report one, turns
// the toggle to "on, but the browser showed nothing" instead.

const NOTIFY_STORAGE_KEY = "acs-dashboard-notify";

function notifyWanted() {
  try {
    return localStorage.getItem(NOTIFY_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

function setNotifyWanted(v) {
  try {
    localStorage.setItem(NOTIFY_STORAGE_KEY, v ? "1" : "0");
  } catch {
    // a private window or blocked storage: the choice just does not survive a reload.
  }
}

function notifySupported() {
  return typeof Notification !== "undefined";
}

// notifyBroken is set once, by showTestNotification, when the browser itself
// reports that the toggle's own test notification failed; it is reset every
// time the toggle turns on again.
let notifyBroken = false;

// renderNotifyToggle draws the header's own control from [notifyToggleView],
// fed by what the human asked for (notifyWanted), what the browser has
// actually granted (Notification.permission), and notifyBroken.
function renderNotifyToggle() {
  const btn = document.getElementById("notify-toggle");
  if (!btn) return;
  if (!notifySupported()) {
    btn.hidden = true;
    return;
  }
  const view = notifyToggleView(notifyWanted(), Notification.permission, notifyBroken);
  btn.dataset.state = view.state;
  btn.textContent = view.text;
  btn.title = view.title;
}

// onNotifyToggleClick is the header control's only way to ask for
// permission: never on load, only from this click, per the acceptance
// criteria.
async function onNotifyToggleClick() {
  if (!notifySupported() || Notification.permission === "denied") return;
  if (notifyWanted()) {
    setNotifyWanted(false);
    notifyBroken = false;
    renderNotifyToggle();
    return;
  }
  if (Notification.permission !== "granted") {
    const permission = await Notification.requestPermission();
    if (permission !== "granted") {
      renderNotifyToggle();
      return;
    }
  }
  setNotifyWanted(true);
  notifyBroken = false;
  renderNotifyToggle();
  showTestNotification();
}

// showTestNotification fires once, right after the toggle turns on, so the
// human sees at once whether a notification really reaches the screen. It
// sets notifyBroken, and redraws the toggle, only for a failure the page can
// actually observe: the constructor throwing, or the notification's own
// error event. A system-level block that the browser never reports leaves
// notifyBroken false — the human's own eyes are the only proof either way.
function showTestNotification() {
  let n;
  try {
    n = new Notification("acs dashboard: notifications are on");
  } catch (err) {
    console.error("acs dashboard: the test notification could not be constructed", err);
    notifyBroken = true;
    renderNotifyToggle();
    return;
  }
  n.onerror = () => {
    console.error("acs dashboard: the browser reported an error showing the test notification");
    notifyBroken = true;
    renderNotifyToggle();
  };
}

// maybeNotify raises a browser Notification for ev if, and only if, the
// server marked it notify: true, the human turned notifications on, and
// the browser has granted permission. Clicking it focuses the page and
// selects the event's own task.
function maybeNotify(ev) {
  if (!ev || !ev.notify) return;
  if (!notifySupported() || Notification.permission !== "granted" || !notifyWanted()) return;
  let n;
  try {
    n = new Notification(ev.notify_title || "acs dashboard", { body: ev.notify_text || "" });
  } catch (err) {
    console.error("acs dashboard: could not show a notification", err);
    return;
  }
  n.onclick = () => {
    window.focus();
    if (ev.task) focusTask(ev.task);
    n.close();
  };
}

async function fetchJSON(url, signal) {
  const res = await fetch(url, { signal });
  if (!res.ok) throw new Error(`${url}: ${res.status}`);
  return res.json();
}

// postJSON sends body (an object) as a same-origin, application/json
// request to path, the shape [guard] requires of every write. It never
// throws for a refusal (status 409, 400): the caller reads ok and body
// itself, since a refusal is data the page shows, not an exception.
async function postJSON(path, body) {
  let res;
  try {
    res = await fetch(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body || {}),
    });
  } catch (err) {
    return { ok: false, status: 0, body: { error: String(err) } };
  }
  let data = {};
  try {
    data = await res.json();
  } catch {
    // no body, or not JSON; data stays {}
  }
  return { ok: res.ok, status: res.status, body: data };
}

// fetchRead is [fetchJSON] for a read of the board: it also gives the last
// event of the state the server answered from.
async function fetchRead(url, signal) {
  const res = await fetch(url, { signal });
  if (!res.ok) throw new Error(`${url}: ${res.status}`);
  return { body: await res.json(), sequence: Number(res.headers.get("X-Acs-Sequence")) };
}

// showSequence says on the live status how far the page has drawn: the
// answers it drew last hold every event up to this sequence.
function showSequence(sequence) {
  document.getElementById("live-status").dataset.sequence = String(sequence);
}

const loadAll = createLoadGate(loadBoard);

async function loadBoard(signal) {
  const urls = ["/api/project", "/api/workflows", "/api/tasks", "/api/needs-you"];
  const reads = await Promise.all(urls.map((url) => fetchRead(url, signal)));
  const [project, workflows, tasks, needsYou] = reads.map((read) => read.body);
  state.project = project;
  state.workflows = workflows;
  state.tasks = tasks;
  state.needsYou = needsYou;
  state.tasksById = new Map(tasks.map((t) => [t.id, t]));
  if (state.selectedId) {
    await refreshSelectedTask(signal);
  }
  settleAnswers();
  settleNotes();
  render();
  showSequence(drawnSequence(reads.map((read) => read.sequence)));
}

// settleAnswers decides what stays of an answer box whose question is no
// longer open: a box with the focus or unsent text stays as answered
// elsewhere, and the text of any other is forgotten. It reads the task list,
// which holds the question of each interrupt kind that has an answer box.
// When the return of a task is deferred, its question has an answer, so it is
// not open.
//
// A box whose answer is in flight waits for the response: the board can show
// the question closed by that same answer before the response arrives.
function settleAnswers() {
  const waiting = state.tasks.filter((t) => t.question_sequence && !t.return_deferred);
  const open = new Set(waiting.map((t) => answerKey(t.id, t.question_sequence)));
  const focused = document.activeElement?.dataset?.answerKey;
  const keys = new Set(ui.answerTexts.keys());
  if (focused) keys.add(focused);
  for (const key of keys) {
    if (open.has(key) || ui.answeredElsewhere.has(key) || ui.sendingAnswers.has(key)) continue;
    if (key === focused || ui.answerTexts.get(key).trim()) ui.answeredElsewhere.add(key);
    else ui.answerTexts.delete(key);
  }
}

function forgetAnswer(key) {
  ui.answerTexts.delete(key);
  ui.answeredElsewhere.delete(key);
  ui.questionsSeen.delete(key);
}

// answerTextarea builds the text box of one question. Its focus key names the
// question, so focus never moves to the box of a later one.
function answerTextarea(key, onInput) {
  const textarea = document.createElement("textarea");
  keyFocus(textarea, key);
  textarea.dataset.answerKey = key;
  textarea.rows = 2;
  textarea.placeholder = "your answer (required)";
  textarea.value = ui.answerTexts.get(key) || "";
  textarea.addEventListener("input", () => {
    ui.answerTexts.set(key, textarea.value);
    if (onInput) onInput();
  });
  return textarea;
}

// appendAnsweredElsewhere adds to box what stays of an answer box after its
// question was answered elsewhere: the text, and no way to send it.
function appendAnsweredElsewhere(box, key) {
  box.appendChild(textEl("div", "this question was answered elsewhere; your text was not sent", "answered-note"));
  box.appendChild(answerTextarea(key));
  const discard = document.createElement("button");
  discard.type = "button";
  discard.textContent = "discard";
  discard.addEventListener("click", () => {
    forgetAnswer(key);
    rerenderSelectionUI();
  });
  box.appendChild(discard);
  if (ui.errorFor === key) box.appendChild(textEl("div", ui.errorText, "move-error"));
}

// withAnsweredQuestions adds to view's questions each one that stays as
// answered elsewhere, before the later questions of its task.
function withAnsweredQuestions(view) {
  const stays = [...ui.answeredElsewhere]
    .filter((key) => ui.questionsSeen.has(key))
    .map((key) => ({ ...ui.questionsSeen.get(key), answeredKey: key }));
  if (!stays.length) return view;
  const order = new Map(state.tasks.map((t, i) => [t.id, i]));
  const open = (view.questions || []).filter((q) => !ui.answeredElsewhere.has(answerKey(q.id, q.sequence)));
  const questions = [...stays, ...open].sort((a, b) => order.get(a.id) - order.get(b.id));
  return { ...view, questions };
}

// refreshSelectedTask reloads the full detail view of the selected task —
// its transitions, body and history — which `GET /api/tasks` never carries.
// A failure leaves the previous selectedTask in place rather than blanking
// the panel: a transient read error must not flash the buttons away.
async function refreshSelectedTask(signal) {
  const id = state.selectedId;
  try {
    const detail = await fetchJSON(`/api/tasks/${encodeURIComponent(id)}`, signal);
    if (state.selectedId === id) state.selectedTask = detail;
  } catch (err) {
    console.error("acs dashboard: failed to load task detail", err);
  }
}

// --- rendering ---------------------------------------------------------

function render() {
  return keepFocus(document, renderNow);
}

function renderNow() {
  const oldRects = captureChipRects();
  renderHeader();
  redrawGraphArea();
  renderNeedsYou();
  renderTaskTab();
  renderEventFilters();
  if (state.view === "workflows" && !state.viewChanged) playFlip(oldRects);
  state.viewChanged = false;
}

// redrawGraphArea rebuilds the graphs (which includes the selected chip's
// own action panel — see [renderStatusBox]) and everything positioned
// relative to them: the selection classes, the transition arrows and the
// dependency overlay. Every change that can move or resize a chip — new
// data, or opening a note box that adds a line to its status box — goes
// through this, not through patching the DOM by hand.
function redrawGraphArea() {
  return keepFocus(document, redrawGraphAreaNow);
}

function redrawGraphAreaNow() {
  renderGraphs();
  applySelection();
  renderAllTransitionOverlays();
  drawDependencyOverlay();
  highlightDependencyEdges();
  updateSelectionNote();
}

function captureChipRects() {
  const rects = new Map();
  document.querySelectorAll(".chip[data-chip-id]").forEach((el) => {
    rects.set(el.dataset.chipId, el.getBoundingClientRect());
  });
  return rects;
}

function playFlip(oldRects) {
  document.querySelectorAll(".chip[data-chip-id]").forEach((el) => {
    const before = oldRects.get(el.dataset.chipId);
    if (!before) return;
    const after = el.getBoundingClientRect();
    const dx = before.left - after.left;
    const dy = before.top - after.top;
    if (!dx && !dy) return;
    el.style.transition = "none";
    el.style.transform = `translate(${dx}px, ${dy}px)`;
    requestAnimationFrame(() => {
      el.style.transition = "transform 420ms ease";
      el.style.transform = "";
    });
  });
}

function renderHeader() {
  const name = state.project.name;
  document.getElementById("project-name").textContent = state.project.emoji
    ? `${state.project.emoji} ${name}`
    : name;
  if (state.project.started) {
    const started = new Date(state.project.started);
    document.getElementById("process-started").textContent = `started ${started.toLocaleTimeString()}`;
  }

  renderProjectSessions();

  const countsByCategory = { active: 0, todo: 0, frozen: 0, done: 0 };
  for (const t of state.tasks) {
    if (t.category in countsByCategory) countsByCategory[t.category]++;
  }
  const counts = document.getElementById("counts");
  counts.innerHTML = "";
  for (const cat of ["active", "todo", "frozen", "done"]) {
    const pill = document.createElement("span");
    pill.className = "count-pill";
    pill.innerHTML = `<strong>${countsByCategory[cat]}</strong> ${cat}`;
    counts.appendChild(pill);
  }
  for (const limit of state.project.limits || []) {
    counts.appendChild(limitPill(limit));
  }

  renderViewControls();
  renderLegend();
  renderFilter();
  updateAttention();
}

// limitPill is the header's pill of one entry of `GET /api/project`'s limits.
// Its tooltip lists the tasks that hold a slot.
function limitPill(limit) {
  const pill = document.createElement("span");
  pill.className = "count-pill";
  pill.classList.toggle("limit-full", limit.count >= limit.max);
  pill.dataset.limit = limit.name;
  pill.title = limit.tasks.join(", ");
  const count = document.createElement("strong");
  count.textContent = limit.count;
  pill.append(`${limit.name} `, count, ` of ${limit.max}`);
  return pill;
}

// renderProjectSessions draws the header's own project-scope session
// buttons (ACS-124): one per entry of `GET /api/project`'s sessions that is
// live and can be focused, coordinator first — the order the API already
// gives them in. A session that is not live, or cannot focus, gets no
// button at all, never a disabled one.
function renderProjectSessions() {
  const el = document.getElementById("project-sessions");
  el.innerHTML = "";
  for (const s of state.project.sessions || []) {
    if (!s.can_focus || !s.ref || !sessionIsLive(s.state)) continue;
    el.appendChild(renderProjectSessionButton(s.agent, s.process_gone));
  }
}

// renderProjectSessionButton builds one "<agent> ↗" button, wrapped
// with its own refusal box (see [appendFocusError]): POST
// /api/sessions/focus {agent}, with no task, so [sendFocus] runs
// [board.Project.FocusProject] instead of a task's own [board.Project.Focus].
function renderProjectSessionButton(agent, gone) {
  const wrap = document.createElement("span");
  wrap.className = "project-session";
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "project-session-btn";
  btn.textContent = `${agent} ↗`;
  btn.title = gone ? `jump to ${agent}'s window: its process is gone` : `jump to ${agent}'s window`;
  btn.addEventListener("click", () => sendFocus("", agent, btn));
  wrap.appendChild(btn);
  appendFocusError(wrap, "", agent);
  return wrap;
}

function renderLegend() {
  const legend = document.getElementById("legend");
  if (legend.childElementCount) return; // static, built once
  for (const kind of ["human", "agent", "project-role", "none"]) {
    const item = document.createElement("span");
    item.className = "legend-item";
    item.innerHTML =
      `<span class="swatch owner-${kind}-swatch">${OWNER_KIND_ICON[kind]}</span>` +
      `<span>${OWNER_KIND_LABEL[kind]}</span>`;
    legend.appendChild(item);
  }
  // Each sample is a small box with the arrow landing on its left or right edge.
  for (const [path, label] of [
    ["M0,5 H6 M5,2 L10,5 L5,8 z", "arrow into the left edge: cannot start before it ends"],
    ["M37,12 V5 H35 M35,2 L30,5 L35,8 z", "arrow into the right edge: cannot end before it ends"],
  ]) {
    const item = document.createElement("span");
    item.className = "legend-item";
    item.innerHTML =
      `<svg class="legend-arrow" width="38" height="14" viewBox="0 0 38 14" aria-hidden="true">` +
      `<rect x="10" y="1" width="20" height="8" rx="2"></rect><path d="${path}"></path></svg>` +
      `<span>${label}</span>`;
    legend.appendChild(item);
  }
}

// --- the filter (ACS-131, ACS-177) --------------------------------------

// The query parameters the filter keeps itself in: "label", and one for each
// fixed property.
const FILTER_PARAMS = ["label", ...FIXED_PROPERTIES];

// readFilterFromURL parses the filter's query parameters
// [encodeFilterParams] (static/label_filter.js) wrote — "label" once per
// name, each "name:v1,v2", and one parameter per fixed property, each
// "v1,v2" — into the filter this page starts with, so a reload or a shared
// link keeps exactly what was selected.
function readFilterFromURL() {
  return decodeFilterParams(new URLSearchParams(location.search));
}

// writeFilterToURL keeps the URL's own filter parameters in sync
// with state.filter, with history.replaceState — no navigation, no
// new history entry.
function writeFilterToURL() {
  const url = new URL(location.href);
  for (const param of FILTER_PARAMS) url.searchParams.delete(param);
  for (const [param, value] of encodeFilterParams(state.filter)) {
    url.searchParams.append(param, value);
  }
  history.replaceState(null, "", url);
}

let needsCache = { view: null, ids: new Set() };

// currentNeedsYou returns the ids of the tasks the Needs you column names
// now, the value of the needs-you property.
function currentNeedsYou() {
  if (needsCache.view !== state.needsYou) needsCache = { view: state.needsYou, ids: needsYouIDs(state.needsYou) };
  return needsCache.ids;
}

// taskPassesFilter reports whether t passes the filter bar.
function taskPassesFilter(t) {
  return taskMatchesFilter(t, state.filter, currentNeedsYou());
}

// applyFilterChange follows every change to state.filter itself
// (adding or removing a name, a value, select all/deselect all, clear —
// never opening or closing a dropdown, or typing into its own search box,
// which touch no filter at all): the URL, the picture, and the event
// panel all follow.
function applyFilterChange() {
  writeFilterToURL();
  render();
  reloadEvents().catch((err) => console.error("acs dashboard: could not load events", err));
}

// addFilterName adds the property key to the filter with every one of its
// own values, currently on the board, selected — a freshly added property
// starts by matching every task that has it at all; "deselect all" narrows
// it from there.
function addFilterName(key) {
  state.filter.set(key, new Set(boardPropertyValues(state.tasks, key, currentNeedsYou())));
  ui.filterOpen = null;
  ui.filterQuery = "";
  applyFilterChange();
}

// removeFilterName is a chip's own ×.
function removeFilterName(key) {
  state.filter.delete(key);
  if (ui.filterOpen === key) {
    ui.filterOpen = null;
    ui.filterQuery = "";
  }
  applyFilterChange();
}

// toggleFilterValue flips one value of key's own selection, from a
// click on its checkbox.
function toggleFilterValue(key, value) {
  const values = state.filter.get(key);
  if (!values) return;
  if (values.has(value)) {
    values.delete(value);
  } else {
    values.add(value);
  }
  applyFilterChange();
}

// filterOnlyValue selects value alone in key's own selection, whether
// the search lists the other values or not — a click on a row's "only this".
function filterOnlyValue(key, value) {
  state.filter.set(key, new Set([value]));
  applyFilterChange();
}

// selectPastedIDs reads text, pasted into the id dropdown's search or
// typed there and confirmed with Enter, as a list of task ids. With two or
// more items of which some name a task on the board, it selects exactly
// those ids, clears the search and returns true; otherwise it changes
// nothing and returns false.
function selectPastedIDs(text) {
  const ids = idsFromPaste(text, boardPropertyValues(state.tasks, "id"));
  if (!ids || ids.length === 0) return false;
  ui.filterQuery = "";
  state.filter.set("id", new Set(ids));
  applyFilterChange();
  return true;
}

// filterListedValues returns the value strings key's own dropdown
// currently lists, narrowed by ui.filterQuery the same way the
// dropdown itself is drawn — what "select all"/"deselect all" act on.
function filterListedValues(key) {
  const selected = state.filter.get(key) || new Set();
  return narrowDropdownValues(dropdownValues(state.tasks, key, selected, currentNeedsYou()), ui.filterQuery).map((v) => v.value);
}

// filterSelectAllListed is a chip's own "select all": every value its
// own dropdown currently lists (narrowed by the search box, if open) joins
// the selection; a value the narrowing hides keeps whatever it already
// was.
function filterSelectAllListed(key) {
  const values = state.filter.get(key) || new Set();
  state.filter.set(key, withAllSelected(values, filterListedValues(key)));
  applyFilterChange();
}

// filterDeselectAllListed is [filterSelectAllListed]'s own
// opposite: "deselect all".
function filterDeselectAllListed(key) {
  const values = state.filter.get(key) || new Set();
  state.filter.set(key, withNoneSelected(values, filterListedValues(key)));
  applyFilterChange();
}

// clearFilter is the bar's own "clear": every property leaves the filter
// at once.
function clearFilter() {
  state.filter.clear();
  ui.filterOpen = null;
  ui.filterQuery = "";
  applyFilterChange();
}

// setFilterOpen opens which's own dropdown — a property key, or
// "__add__" for the (+) menu — closing whichever was open before (at most
// one at a time); a click on the one already open closes it instead. This
// changes no filter of its own, so only the bar itself redraws — not the
// picture or the event panel.
function setFilterOpen(which) {
  ui.filterOpen = ui.filterOpen === which ? null : which;
  ui.filterQuery = "";
  renderFilter();
}

// closeFilterDropdown closes whatever is open, from Esc or a click
// outside the bar (see [wireFilterDismiss]); a no-op with nothing
// open, so it never redraws for no reason.
function closeFilterDropdown() {
  if (!ui.filterOpen) return;
  ui.filterOpen = null;
  ui.filterQuery = "";
  renderFilter();
}

// wireFilterDismiss closes an open dropdown on Esc, or on a click
// outside #label-filter — registered once, at load. The click listener
// runs on the capture phase, ahead of a chip's own toggle button (which
// can replace itself with a fresh element as part of the very same click,
// see [renderFilterChip]): by the time it runs, the original click
// target is still attached exactly where it was when the event started, so
// "outside" is judged before that rebuild, never after it.
function wireFilterDismiss() {
  document.addEventListener(
    "click",
    (e) => {
      if (!ui.filterOpen) return;
      const bar = document.getElementById("label-filter");
      if (bar && !bar.contains(e.target)) closeFilterDropdown();
    },
    true
  );
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeFilterDropdown();
  });
}

// renderFilter rebuilds the whole bar from state.filter and the
// values actually seen on state.tasks: one chip per property in filter
// order, the (+) menu's own available properties, and the "clear" button,
// shown only with a selection. The bar itself stays hidden while the board
// has no task and the filter is empty — a filter read from a shared link
// keeps the bar (and its own chips) even once the board's values have
// moved on. [updateFilterHiddenCount], called from [renderGraphs],
// sets the hidden-count badge beside it.
function renderFilter() {
  return keepFocus(document, renderFilterNow);
}

function renderFilterNow() {
  const bar = document.getElementById("label-filter");
  const chipsEl = document.getElementById("label-filter-chips");
  const addBtn = document.getElementById("label-filter-add-btn");
  const addMenu = document.getElementById("label-filter-add-menu");
  const clearBtn = document.getElementById("label-filter-clear");
  if (!bar || !chipsEl || !addBtn || !addMenu || !clearBtn) return;

  bar.hidden = state.tasks.length === 0 && state.filter.size === 0;
  if (bar.hidden) return;

  chipsEl.innerHTML = "";
  for (const [name, selected] of state.filter) {
    chipsEl.appendChild(renderFilterChip(name, selected));
  }

  const available = availableFilterKeys(state.tasks, state.filter);
  addBtn.disabled = available.length === 0;
  addBtn.setAttribute("aria-expanded", String(ui.filterOpen === "__add__"));
  renderFilterAddMenu(addMenu, available);

  clearBtn.hidden = state.filter.size === 0;
}

// renderFilterAddMenu fills menu with one button per name of
// available, or a plain "nothing left to add" line — only while the (+)
// menu is the open one; hidden (and left empty) otherwise.
function renderFilterAddMenu(menu, available) {
  menu.hidden = ui.filterOpen !== "__add__";
  menu.innerHTML = "";
  if (menu.hidden) return;
  if (!available.length) {
    const empty = document.createElement("div");
    empty.className = "label-filter-menu-empty";
    empty.textContent = "every property is already in the filter";
    menu.appendChild(empty);
    return;
  }
  let ruled = false;
  for (const key of available) {
    if (!ruled && isLabelKey(key) && menu.children.length) {
      const rule = document.createElement("div");
      rule.className = "label-filter-menu-rule";
      menu.appendChild(rule);
    }
    if (isLabelKey(key)) ruled = true;
    const item = document.createElement("button");
    item.type = "button";
    item.className = "label-filter-menu-item";
    item.textContent = propertyTitle(key);
    item.addEventListener("click", () => addFilterName(key));
    menu.appendChild(item);
  }
}

// renderFilterChip builds one "name: <summary> ▾ ×" chip: the summary
// [chipSummary] gives from selected against name's own dropdown
// values, a × that removes the name, and — while this is the one open
// dropdown — its own panel ([renderFilterDropdown]) appended right
// after the toggle button.
function renderFilterChip(key, selected) {
  const chip = document.createElement("span");
  chip.className = "label-filter-chip";

  const dropdown = dropdownValues(state.tasks, key, selected, currentNeedsYou());

  const toggle = document.createElement("button");
  toggle.type = "button";
  toggle.className = "label-filter-chip-toggle";
  toggle.textContent = `${propertyTitle(key)}: ${chipSummary(selected, dropdown)} ▾`;
  toggle.setAttribute("aria-haspopup", "true");
  toggle.setAttribute("aria-expanded", String(ui.filterOpen === key));
  toggle.addEventListener("click", () => setFilterOpen(key));
  chip.appendChild(toggle);

  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "label-filter-chip-remove";
  remove.textContent = "×";
  remove.title = `remove ${propertyTitle(key)} from the filter`;
  remove.addEventListener("click", () => removeFilterName(key));
  chip.appendChild(remove);

  if (ui.filterOpen === key) {
    chip.appendChild(renderFilterDropdown(key, selected, dropdown));
  }
  return chip;
}

// renderFilterDropdown builds one chip's own open panel: a narrowing
// search box, but only once dropdown has more than ten values, "select
// all"/"deselect all", and the value list itself
// ([fillFilterDropdownList]) in its own child, given a stable id so a
// keystroke in the search box ([refreshFilterDropdownList]) can
// redraw only that list, never the search input, which would otherwise
// lose focus and its own cursor position on every character typed.
function renderFilterDropdown(key, selected, dropdown) {
  const panel = document.createElement("div");
  panel.className = "label-filter-dropdown";

  if (dropdown.length > 10 || key === "id") {
    const search = document.createElement("input");
    keyFocus(search, "label-filter-query");
    search.type = "search";
    search.className = "label-filter-dropdown-search";
    search.placeholder = "narrow the list…";
    search.value = ui.filterQuery;
    search.addEventListener("input", (e) => {
      ui.filterQuery = e.target.value;
      refreshFilterDropdownList(key);
    });
    if (key === "id") {
      search.addEventListener("paste", (e) => {
        if (selectPastedIDs(e.clipboardData.getData("text"))) e.preventDefault();
      });
      search.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && selectPastedIDs(search.value)) e.preventDefault();
      });
    }
    panel.appendChild(search);
  }

  const actions = document.createElement("div");
  actions.className = "label-filter-dropdown-actions";
  const selectAll = document.createElement("button");
  selectAll.type = "button";
  selectAll.className = "label-filter-dropdown-action";
  selectAll.textContent = "select all";
  selectAll.addEventListener("click", () => filterSelectAllListed(key));
  const deselectAll = document.createElement("button");
  deselectAll.type = "button";
  deselectAll.className = "label-filter-dropdown-action";
  deselectAll.textContent = "deselect all";
  deselectAll.addEventListener("click", () => filterDeselectAllListed(key));
  actions.append(selectAll, deselectAll);
  panel.appendChild(actions);

  const list = document.createElement("div");
  list.id = "label-filter-dropdown-list";
  list.className = "label-filter-dropdown-list";
  panel.appendChild(list);
  fillFilterDropdownList(list, key, selected, dropdown);

  return panel;
}

// fillFilterDropdownList rebuilds list's own checkbox rows from
// dropdown (dropdownValues's own shape — see static/label_filter.js),
// narrowed by ui.filterQuery: one row per listed value, a checkbox for
// whether name's own selection carries it, and the "stale" class (greyed,
// with "(gone)" beside it) for a value no task on the board carries
// anymore — kept selected regardless, so a shared link stays meaningful.
function fillFilterDropdownList(list, key, selected, dropdown) {
  list.innerHTML = "";
  const listed = narrowDropdownValues(dropdown, ui.filterQuery);
  if (!listed.length) {
    const empty = document.createElement("div");
    empty.className = "label-filter-dropdown-empty";
    empty.textContent = "no value matches";
    list.appendChild(empty);
    return;
  }
  for (const { value, present } of listed) {
    const item = document.createElement("label");
    item.className = "label-filter-dropdown-item" + (present ? "" : " stale");
    item.dataset.value = value;
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = selected.has(value);
    cb.addEventListener("change", () => toggleFilterValue(key, value));
    const text = document.createElement("span");
    text.textContent = present ? value : `${value} (gone)`;
    const only = document.createElement("button");
    only.type = "button";
    only.className = "label-filter-only-this";
    only.textContent = "only this";
    only.addEventListener("click", (e) => {
      e.preventDefault();
      filterOnlyValue(key, value);
    });
    item.append(cb, text, only);
    list.appendChild(item);
  }
}

// refreshFilterDropdownList redraws the open dropdown's own value
// list alone, after a keystroke in its search box — see
// [renderFilterDropdown].
function refreshFilterDropdownList(key) {
  const list = document.getElementById("label-filter-dropdown-list");
  const selected = state.filter.get(key);
  if (!list || !selected) return;
  fillFilterDropdownList(list, key, selected, dropdownValues(state.tasks, key, selected, currentNeedsYou()));
}

// updateFilterHiddenCount shows how many tasks the current
// selection hides from the picture — every chip [renderGraph] leaves out
// of tasksByColumn — or hides the badge with an empty filter.
function updateFilterHiddenCount() {
  const el = document.getElementById("label-filter-hidden");
  if (!el) return;
  if (!state.filter.size) {
    el.hidden = true;
    return;
  }
  const hidden = (state.tasks || []).filter((t) => !taskPassesFilter(t)).length;
  el.hidden = hidden === 0;
  el.textContent = `${hidden} hidden`;
}

function formatSince(iso) {
  const then = new Date(iso).getTime();
  const mins = Math.max(0, Math.round((Date.now() - then) / 60000));
  if (mins < 60) return `${mins}m`;
  const hours = Math.round(mins / 60);
  if (hours < 48) return `${hours}h`;
  return `${Math.round(hours / 24)}d`;
}

function workflowByName(name) {
  return (state.workflows || []).find((w) => w.name === name);
}

// transitionMeta looks up the workflow-level facts of one transition — its
// note_mandatory flag, its validators and its actions — that a task's own
// TransitionView (from `GET /api/tasks/{id}`) does not carry, by workflow
// and transition name (unique within a workflow: [noteMandatoryTransitions]).
function transitionMeta(workflowName, transitionName) {
  const wf = workflowByName(workflowName);
  return wf && wf.transitions.find((t) => t.name === transitionName);
}

// --- workflow collapse (ACS-112) ------------------------------------------
//
// Which workflows are folded to their bar alone is kept in localStorage,
// per project and per workflow name, guarded the same way every other
// stored choice is (notifyWanted/setNotifyWanted above): a blocked storage
// just means every workflow stays expanded, the default.
// [readCollapsedWorkflows], [isWorkflowCollapsed] and
// [toggleCollapsedWorkflow] (workflow_collapse.js) hold the actual pure
// logic, so it can be tested without a browser.

const WORKFLOW_COLLAPSED_STORAGE_KEY = "acs-dashboard-collapsed-workflows";

function storedCollapsedWorkflows() {
  try {
    return readCollapsedWorkflows(localStorage.getItem(WORKFLOW_COLLAPSED_STORAGE_KEY));
  } catch {
    return {};
  }
}

function setStoredCollapsedWorkflows(collapsed) {
  try {
    localStorage.setItem(WORKFLOW_COLLAPSED_STORAGE_KEY, JSON.stringify(collapsed));
  } catch {
    // a private window or blocked storage: the choice just does not survive a reload.
  }
}

function workflowCollapsed(name) {
  return isWorkflowCollapsed(storedCollapsedWorkflows(), state.project.name, name);
}

// toggleWorkflowCollapse flips workflow name's own stored collapse choice,
// then redraws the graph area: collapsing or expanding one workflow moves
// every graph below it, so the transition arrows and the dependency
// overlay need the same full redraw a new chip does ([redrawGraphArea]).
function toggleWorkflowCollapse(name) {
  setStoredCollapsedWorkflows(toggleCollapsedWorkflow(storedCollapsedWorkflows(), state.project.name, name));
  redrawGraphArea();
}

// --- graphs --------------------------------------------------------------

function orderedWorkflows() {
  const rank = new Map();
  for (const tt of state.project.task_types || []) {
    rank.set(tt.workflow, (rank.get(tt.workflow) || 0) + 1);
  }
  return [...state.workflows].sort((a, b) => {
    const ra = rank.get(a.name) || 0;
    const rb = rank.get(b.name) || 0;
    if (ra !== rb) return rb - ra;
    return a.name.localeCompare(b.name);
  });
}

function agentByName(name) {
  return (state.project.agents || []).find((a) => a.name === name);
}

function renderGraphs() {
  const root = document.getElementById("graphs");
  root.dataset.view = state.view;
  if (state.view === "dependencies") {
    renderDependencyGraph(root);
    return;
  }
  state.depView = null;
  root.innerHTML = "";
  const ordered = orderedWorkflows();
  ordered.forEach((wf) => {
    root.appendChild(renderGraph(wf));
  });
  // Appended last, so it paints above every status box (an opaque
  // surface) — the same "above the gaps, never over a chip's own text"
  // rule the .workflow-bar heading and the panels docked around #graphs
  // take care of themselves, in style.css, with a higher z-index.
  root.appendChild(createDependencyOverlay());
  updateFilterHiddenCount();
}

// createDependencyOverlay returns a fresh, empty <svg id="dependency-overlay">
// with its marker defs already in place — the graph area's own overlay
// (ACS-122), rebuilt as part of #graphs on every [renderGraphs] so it
// always ends up sized and positioned relative to the current graphs,
// never the viewport. [drawDependencyOverlay] fills it with paths.
function createDependencyOverlay() {
  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("id", "dependency-overlay");
  svg.setAttribute("aria-hidden", "true");
  svg.appendChild(dependencyMarkerDefs());
  return svg;
}

// dependencyMarkerDefs returns the <defs> shared by every dependency and
// transition arrowhead (#dep-arrow, #edge-arrow) — kept alive across a
// single [drawDependencyOverlay] call (which only replaces <path>
// elements) so a marker reference from a transitions-overlay path, drawn
// into a different <svg>, still resolves: an SVG marker URL looks it up
// by id anywhere in the document, not only within its own <svg>.
function dependencyMarkerDefs() {
  const defs = document.createElementNS(SVG_NS, "defs");
  defs.innerHTML = `
    <marker id="dep-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
      <path d="M0,0 L10,5 L0,10 z" fill="var(--accent)"></path>
    </marker>
    <marker id="dep-arrow-blocks" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
      <path d="M0,0 L10,5 L0,10 z" fill="var(--danger)"></path>
    </marker>
    <marker id="edge-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
      <path d="M0,0 L10,5 L0,10 z" fill="var(--border-strong)"></path>
    </marker>
  `;
  return defs;
}

function renderGraph(wf) {
  const statusByName = new Map(wf.statuses.map((s) => [s.name, s]));
  const tasksByColumn = new Map();
  for (const t of state.tasks) {
    if (t.workflow !== wf.name) continue;
    if (!taskPassesFilter(t)) continue;
    const bucket = tasksByColumn.get(t.column) || [];
    bucket.push(t);
    tasksByColumn.set(t.column, bucket);
  }

  // A <details> element, so the heading bar's own chevron and click both
  // fold the workflow to its bar alone with no bespoke show/hide logic:
  // the browser hides every child but the <summary> the moment `open`
  // is false ([workflowCollapsed]), including the transitions overlay
  // below.
  const section = document.createElement("details");
  section.className = "graph";
  section.dataset.workflow = wf.name;
  section.open = !workflowCollapsed(wf.name);

  const bar = document.createElement("summary");
  bar.className = "workflow-bar";
  // The default disclosure toggle is replaced with toggleWorkflowCollapse,
  // which redraws from the stored choice instead — every render rebuilds
  // this element from scratch, so there is no persistent DOM node for the
  // native "toggle" event to stay in sync with. The chevron itself is
  // style.css's own ::before, the same convention renderCollapsedStatus's
  // <details> already uses.
  bar.addEventListener("click", (e) => {
    e.preventDefault();
    toggleWorkflowCollapse(wf.name);
  });

  const h2 = document.createElement("h2");
  h2.textContent = wf.name;
  bar.appendChild(h2);

  const counts = document.createElement("span");
  counts.className = "workflow-bar-counts";
  counts.title = "the workflow's own totals: a filter never changes them";
  const activeCount = document.createElement("span");
  activeCount.textContent = `${wf.counts.active} active`;
  const needYouCount = document.createElement("span");
  needYouCount.className = "workflow-bar-need-you" + (wf.counts.needs_you > 0 ? " has-need-you" : "");
  needYouCount.textContent = `${wf.counts.needs_you} need you`;
  counts.append(activeCount, " · ", needYouCount);
  bar.appendChild(counts);

  section.appendChild(bar);

  // The transitions overlay is the graph's first non-summary child, so it
  // paints behind every status box (an opaque surface): an edge only shows
  // in the gaps between boxes, never drawn over a chip's own text.
  const overlay = document.createElementNS(SVG_NS, "svg");
  overlay.setAttribute("class", "transitions-overlay");
  section.appendChild(overlay);

  const lanes = document.createElement("div");
  lanes.className = "lanes";
  for (const layer of wf.layers) {
    const layerEl = document.createElement("div");
    layerEl.className = "layer";
    for (const name of layer) {
      layerEl.appendChild(
        renderStatusBox(statusByName.get(name), tasksByColumn.get(name) || [])
      );
    }
    lanes.appendChild(layerEl);
  }
  section.appendChild(lanes);

  if (wf.shelf && wf.shelf.length) {
    const shelfRow = document.createElement("div");
    shelfRow.className = "shelf-row";
    const label = document.createElement("div");
    label.className = "shelf-label";
    label.textContent = "shelf";
    shelfRow.appendChild(label);
    const items = document.createElement("div");
    items.className = "shelf-items";
    for (const name of wf.shelf) {
      items.appendChild(
        renderStatusBox(statusByName.get(name), tasksByColumn.get(name) || [])
      );
    }
    shelfRow.appendChild(items);
    section.appendChild(shelfRow);
  }

  return section;
}

function renderStatusBox(status, tasks) {
  const box = document.createElement("div");
  box.className = `status-box owner-${status.owner_kind}`;
  box.dataset.status = status.name;

  const head = document.createElement("div");
  head.className = "status-box-head";
  const name = document.createElement("span");
  name.className = "status-name";
  name.textContent = status.name;
  head.appendChild(name);

  const ownerEl = document.createElement("span");
  ownerEl.className = "status-owner";
  ownerEl.title = OWNER_KIND_LABEL[status.owner_kind];
  const icon = `<span class="owner-kind-icon">${OWNER_KIND_ICON[status.owner_kind]}</span>`;
  if (status.owner) {
    const agent = agentByName(status.owner);
    const wip = agent && agent.limit != null ? ` (${agent.count} of ${agent.limit})` : "";
    ownerEl.innerHTML = `${icon} ${status.owner}${wip}`;
  } else {
    ownerEl.innerHTML = `${icon} unowned`;
  }
  head.appendChild(ownerEl);
  box.appendChild(head);

  if (status.category === "done") {
    box.appendChild(renderCollapsedStatus(status, tasks));
  } else {
    const chips = document.createElement("div");
    chips.className = "chips";
    for (const t of tasks) {
      chips.appendChild(renderChip(t, status));
    }
    box.appendChild(chips);
  }
  return box;
}

function renderCollapsedStatus(status, tasks) {
  return renderDoneList(document, tasks, {
    selectedId: state.selectedId,
    open: state.openDone.has(status.name),
    emojiPrefix,
    onClick: onChipClick,
    onToggle: (isOpen) => {
      if (isOpen) state.openDone.add(status.name);
      else state.openDone.delete(status.name);
    },
  });
}

// renderChip builds task's chip. With opts.flow, as in the dependency view,
// the chip also names the task's workflow and status on a line of its own,
// carries the status's category in data-category, and, with opts.muted, is
// drawn muted.
function renderChip(task, status, opts = {}) {
  const chip = document.createElement("button");
  chip.type = "button";
  chip.className = opts.muted ? "chip muted" : "chip";
  chip.dataset.chipId = task.id;
  if (opts.category) chip.dataset.category = opts.category;
  chip.setAttribute("aria-pressed", String(task.id === state.selectedId));

  const id = document.createElement("span");
  id.className = "chip-id";
  id.textContent = `${emojiPrefix(task.emoji)}${task.id}`;
  chip.appendChild(id);

  const title = document.createElement("span");
  title.className = "chip-title";
  title.textContent = task.title;
  title.title = task.title;
  chip.appendChild(title);

  if (opts.flow) {
    const flow = document.createElement("span");
    flow.className = "chip-flow";
    flow.append(textEl("span", task.workflow, "chip-workflow"), " \u00b7 ", textEl("span", task.column, "chip-status"));
    chip.appendChild(flow);
  }

  const badges = document.createElement("span");
  badges.className = "chip-badges";

  if (task.priority != null) {
    badges.appendChild(makeBadge(`P${task.priority}`, "priority"));
  }
  badges.appendChild(makeBadge(task.type, "type"));
  if (task.open_assumptions) {
    const b = makeBadge(`\u25b3${task.open_assumptions}`, "assumptions");
    b.title = `${task.open_assumptions} open assumption(s)`;
    badges.appendChild(b);
  }
  if (task.column !== task.status) {
    const kind = (status && status.interrupt) || "";
    const b = document.createElement("span");
    b.className = "interrupt-badge";
    b.textContent = kind === "decision" ? "?" : kind === "task" ? "\u23f8" : "\u23f8";
    b.title =
      task.return_deferred ||
      task.open_question ||
      (task.waits_for && task.waits_for.length
        ? `waits for ${task.waits_for.join(", ")}`
        : "waiting");
    badges.appendChild(b);
  }
  chip.appendChild(badges);

  const lines = chipSessionLines(task.sessions, task.stale, task.owner);
  if (lines.length) {
    const sessions = document.createElement("div");
    sessions.className = "chip-sessions";
    for (const line of lines) {
      const row = document.createElement("div");
      row.className = "chip-session-line";
      const text = document.createElement("span");
      text.className = line.tool ? "chip-session-text with-tool" : "chip-session-text";
      text.textContent = sessionLineText(line);
      appendSessionMarks(text, line);
      row.appendChild(text);
      if (line.showFocus) {
        row.appendChild(renderFocusControl(task.id, line.agent, "span"));
        appendFocusError(row, task.id, line.agent);
      }
      sessions.appendChild(row);
    }
    chip.appendChild(sessions);
  }

  chip.addEventListener("click", () => onChipClick(task.id));

  return chip;
}

// sessionLineText is the wording one session's own line reads, on the chip
// and in the task tab alike: "<agent> · <state>", and " ×N" after it for a
// line that groups N sessions. waits, when given, takes the place of the
// state: the words for what the session waits for. A session whose process is
// gone reads that in place of both. A line of a session that runs a tool has
// no state: the tool that [appendSessionMarks] adds says that it runs, and a
// chip has no room for both.
function sessionLineText(line, waits) {
  const state = line.gone ? "its process is gone" : waits || SESSION_LABEL[line.state] || line.state;
  const text = line.tool && !waits ? line.agent : `${line.agent} · ${state}`;
  return line.count ? `${text} \u00d7${line.count}` : text;
}

// appendSessionMarks adds, after a session line's own text, the age of a
// running session's last activity, and the "silent" mark of a stale task's
// line. Each mark carries its own time in a data attribute:
// [rewordSessionMarks] words the age again from it, with no new request.
function appendSessionMarks(parent, line) {
  const now = Date.now();
  if (line.tool) {
    const tool = textEl("span", line.tool, "chip-session-tool");
    tool.title = line.tool;
    const age = textEl("span", ` ${toolAgeText(line.activity, now)}`, "session-age");
    age.dataset.since = line.activity;
    age.dataset.tool = line.tool;
    parent.append(textEl("span", " \u00b7 in ", "session-tool-lead"), tool, age);
  } else if (line.activity) {
    const age = document.createElement("span");
    age.className = "session-age";
    age.dataset.since = line.activity;
    age.textContent = ` \u00b7 ${ageText(line.activity, now)}`;
    parent.appendChild(age);
  }
  if (line.silentSince) {
    const mark = document.createElement("span");
    mark.className = "session-silent";
    mark.dataset.since = line.silentSince;
    mark.textContent = ` \u00b7 ${silentText(line.silentSince, now)}`;
    parent.appendChild(mark);
  }
}

// REWORD_INTERVAL_MS is how often [rewordSessionMarks] runs: the age on a
// page that nothing changes still moves.
const REWORD_INTERVAL_MS = 5000;

// rewordSessionMarks words the age and the silence of every session line
// on the page again from the time each carries. It re-renders nothing else.
function rewordSessionMarks() {
  const now = Date.now();
  for (const el of document.querySelectorAll(".session-age[data-since]")) {
    el.textContent = el.dataset.tool
      ? ` ${toolAgeText(el.dataset.since, now)}`
      : ` \u00b7 ${ageText(el.dataset.since, now)}`;
  }
  for (const el of document.querySelectorAll(".session-silent[data-since]")) {
    el.textContent = (el.dataset.bare ? "" : " \u00b7 ") + silentText(el.dataset.since, now);
  }
}

// onChipClick is what a chip's click does: [nextClickState] decides
// whether it selects id and shows its tab, or — a second click on the
// already-selected chip — clears the selection and returns the column to
// Needs you (ACS-99, ACS-146). It never toggles through [selectTask]
// itself, so this mapping stays the one place that decides it.
function onChipClick(id) {
  const next = nextClickState(state.selectedId, id);
  selectTask(next.selectedId, { toggle: false });
}

function makeBadge(text, cls) {
  const span = document.createElement("span");
  span.className = `badge ${cls}`;
  span.textContent = text;
  return span;
}

// renderFocusControl builds the "jump to a window" button (D23, ACS-75)
// for taskID's own live session of agent: POST /api/sessions/focus {task,
// agent}. tag is "span" for the chip's own badge — a real <button> cannot
// nest inside the chip, which is itself a <button> — or "button" for the
// task tab's own session row, which is not inside one.
function renderFocusControl(taskID, agent, tag) {
  const el = document.createElement(tag);
  if (tag === "button") {
    el.type = "button";
  } else {
    el.setAttribute("role", "button");
    el.tabIndex = 0;
  }
  el.className = "focus-btn";
  el.textContent = tag === "button" ? "jump to window" : "↗";
  el.title = `jump to ${agent}'s window`;
  const run = (e) => {
    e.stopPropagation();
    sendFocus(taskID, agent, el);
  };
  el.addEventListener("click", run);
  if (tag !== "button") {
    el.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        run(e);
      }
    });
  }
  return el;
}

// appendFocusError appends taskID/agent's own focus refusal, if one is
// showing, right after its button — the same "move-error" box a refused
// move shows (see sendMove), beside the control it belongs to rather than
// only in the console.
function appendFocusError(parent, taskID, agent) {
  if (ui.focusErrorFor === actionKey(taskID, agent)) {
    parent.appendChild(textEl("div", ui.focusErrorText, "move-error"));
  }
}

// FOCUS_ERROR_MS is how long a focus refusal stays beside its own button.
// A move's own error box waits for the next click on that same move to
// clear it; a focus button has no such follow-up, so it clears itself.
const FOCUS_ERROR_MS = 4000;
let focusErrorTimer = null;

// sendFocus runs the backend's own focus operation through the API. It
// changes nothing on the board, so unlike every move in this file it never
// calls loadAll(): a plain success touches nothing else either, only a
// refusal — or clearing one a prior click left up — redraws.
async function sendFocus(taskID, agent, el) {
  const original = el.textContent;
  const isButton = el.tagName === "BUTTON";
  el.setAttribute("aria-disabled", "true");
  el.textContent = isButton ? "jumping…" : "…";
  const key = actionKey(taskID, agent);
  const { ok, body } = await postJSON("/api/sessions/focus", { task: taskID, agent });
  el.removeAttribute("aria-disabled");
  el.textContent = original;
  if (ok) {
    if (ui.focusErrorFor !== key) return;
    clearTimeout(focusErrorTimer);
    ui.focusErrorFor = null;
    ui.focusErrorText = "";
    redrawGraphArea();
    renderTaskTab();
    renderProjectSessions();
    renderNeedsYou();
    return;
  }
  clearTimeout(focusErrorTimer);
  ui.focusErrorFor = key;
  ui.focusErrorText = body.error || "could not jump to the window.";
  redrawGraphArea();
  renderTaskTab();
  renderProjectSessions();
  renderNeedsYou();
  focusErrorTimer = setTimeout(() => {
    ui.focusErrorFor = null;
    ui.focusErrorText = "";
    redrawGraphArea();
    renderTaskTab();
    renderProjectSessions();
    renderNeedsYou();
  }, FOCUS_ERROR_MS);
}

// --- selection, keyboard nav & the task tab ---------------------------------

// selectTask sets the selection to id, or clears it if id is already
// selected and toggle is true (a chip click toggles; keyboard navigation
// does not). It closes any open note or force box: it belongs to the move
// of the task that was selected before.
function selectTask(id, { toggle = true } = {}) {
  const next = toggle && state.selectedId === id ? null : id;
  state.selectedId = next;
  state.rightTab = tabForSelection(next);
  state.selectedTask = null;
  resetActionUI();
  redrawGraphArea();
  renderNeedsYou();
  renderTaskTab();
  if (!next) return;
  refreshSelectedTask().then(() => {
    if (state.selectedId !== next) return; // selection moved on while this was in flight
    redrawGraphArea();
    renderTaskTab();
  });
}

function resetActionUI() {
  ui.noteFor = null;
  ui.forceFor = null;
  ui.errorFor = null;
  ui.errorText = "";
}

function noteText(key) {
  return ui.noteTexts.get(key) || "";
}

function setMoveNote(taskID, key, text) {
  ui.noteTexts.set(key, text);
  ui.noteRounds.set(key, { taskID, since: state.tasksById.get(taskID)?.since });
}

function forgetNote(key) {
  ui.noteTexts.delete(key);
  ui.noteRounds.delete(key);
  if (ui.noteFor === key) ui.noteFor = null;
}

// settleNotes forgets the note of each move whose task changed status after
// the note was typed: the same move of a later round is another move.
function settleNotes() {
  for (const [key, { taskID, since }] of ui.noteRounds) {
    if (state.tasksById.get(taskID)?.since !== since) forgetNote(key);
  }
}

function actionKey(taskID, transitionName) {
  return `${taskID}:${transitionName}`;
}

// answerKey names one question: its task and the number of the event that
// asked it.
function answerKey(taskID, askSequence) {
  return actionKey(taskID, `answer:${askSequence}`);
}

function updateSelectionNote() {
  const note = document.getElementById("selection-note");
  if (state.selectedId) {
    note.hidden = false;
    document.getElementById("selection-id").textContent = state.selectedId;
  } else {
    note.hidden = true;
  }
}

function applySelection() {
  applyDoneSelection(document, state.selectedId);
  const chips = document.querySelectorAll(".chip[data-chip-id]");
  if (!state.selectedId) {
    chips.forEach((el) => el.classList.remove("selected", "related", "dimmed"));
    return;
  }
  const task = state.tasksById.get(state.selectedId);
  const related = new Set([state.selectedId]);
  if (task) for (const id of relatedIds(task)) related.add(id);
  chips.forEach((el) => {
    const id = el.dataset.chipId;
    el.classList.toggle("selected", id === state.selectedId);
    el.classList.toggle("related", related.has(id) && id !== state.selectedId);
    el.classList.toggle("dimmed", !related.has(id));
    el.setAttribute("aria-pressed", String(id === state.selectedId));
  });
}

function chipElementById(id) {
  return document.querySelector(`.chip[data-chip-id="${cssAttrEscape(id)}"]`);
}

function cssAttrEscape(value) {
  return window.CSS && CSS.escape ? CSS.escape(value) : value.replace(/["\\]/g, "\\$&");
}

// drawDependencyOverlay fills #graphs's own dependency-overlay: sized to
// #graphs's scroll width and height (it can exceed the visible area; the
// graphs scroll within #graphs in both directions) and
// drawn in #graphs's own coordinates via [dependencyPath], so the lines
// scroll and clip with the graph area instead of the viewport (ACS-122).
// Only the <path> elements are replaced, never the <defs> a marker
// reference needs — see [dependencyMarkerDefs].
function drawDependencyOverlay() {
  const graphsEl = document.getElementById("graphs");
  const svg = document.getElementById("dependency-overlay");
  if (!svg) return; // the dependency view draws its own arrows
  svg.setAttribute("width", graphsEl.scrollWidth);
  svg.setAttribute("height", graphsEl.scrollHeight);
  clearDrawnArrows(svg);

  const pairs = dependencyPairs(state.tasks, state.tasksById.get(state.selectedId), state.allDeps);
  if (pairs.length === 0) return;

  const areaRect = graphsEl.getBoundingClientRect();
  const scrollLeft = graphsEl.scrollLeft;
  const scrollTop = graphsEl.scrollTop;

  const offsets = landingOffsets(pairs);
  for (const [i, { from: fromId, to: toId, kind }] of pairs.entries()) {
    const a = chipElementById(fromId);
    const b = chipElementById(toId);
    if (!a || !b) continue;
    const ra = a.getBoundingClientRect();
    const rb = b.getBoundingClientRect();
    const path = document.createElementNS(SVG_NS, "path");
    const red = toId === state.selectedId || state.allDeps;
    path.setAttribute("class", red ? "blocks" : "");
    path.setAttribute("d", dependencyPath(ra, rb, areaRect, scrollLeft, scrollTop, kind, offsets[i]));
    path.setAttribute("marker-end", red ? "url(#dep-arrow-blocks)" : "url(#dep-arrow)");
    svg.appendChild(path);
  }
}

// --- the dependency view (D47) --------------------------------------------
//
// One graph of every shown task as a chip, left to right as a timeline, laid
// out by ELK ([dependencyNodes], [dependencyEdges], [elkGraph]:
// static/dependency_view.js). ELK runs in a web worker from the two files
// under static/vendor/. The page measures the chips, hands ELK their sizes,
// then places each chip absolutely where ELK says and draws each arrow as one
// SVG path. A chip changes size only when its text changes, so an ELK run
// follows only a change of the nodes, the arrows or a chip's size
// ([layoutSignature]); any other redraw, a selection for one, reuses the
// last layout.

const VIEW_STORAGE_KEY = "acs-dashboard-view";
const VIEWS = ["dependencies", "workflows"];

// readViewChoice returns the view the page opens on: the "view" parameter of
// the address, else the stored choice, else the dependency view.
function readViewChoice() {
  const fromURL = new URLSearchParams(location.search).get("view");
  if (VIEWS.includes(fromURL)) return fromURL;
  try {
    const stored = localStorage.getItem(VIEW_STORAGE_KEY);
    if (VIEWS.includes(stored)) return stored;
  } catch {
    // a private window or blocked storage: the default stands.
  }
  return "dependencies";
}

// setView switches the picture: the choice goes to the storage and to the
// "view" parameter of the address (history.replaceState, like "label"), and
// the page redraws.
function setView(view) {
  if (!VIEWS.includes(view) || view === state.view) return;
  state.view = view;
  state.viewChanged = true;
  try {
    localStorage.setItem(VIEW_STORAGE_KEY, view);
  } catch {
    // a private window or blocked storage: the choice just does not survive a reload.
  }
  const url = new URL(location.href);
  url.searchParams.set("view", view);
  history.replaceState(null, "", url);
  render();
}

const FINISHED_STORAGE_KEY = "acs-dashboard-finished";

// readFinishedChoice returns the finished choice the page opens on: the
// "finished" parameter of the address, else the stored choice, else
// [DEFAULT_FINISHED].
function readFinishedChoice() {
  const fromURL = parseFinished(new URLSearchParams(location.search).get("finished"));
  if (fromURL !== null) return fromURL;
  try {
    const stored = parseFinished(localStorage.getItem(FINISHED_STORAGE_KEY));
    if (stored !== null) return stored;
  } catch {
    // a private window or blocked storage: the default stands.
  }
  return DEFAULT_FINISHED;
}

// setFinished changes how far finished tasks show from open work: the choice
// goes to the storage and to the "finished" parameter of the address
// (history.replaceState, like "view"), and the graph redraws.
function setFinished(value) {
  state.finished = value;
  try {
    localStorage.setItem(FINISHED_STORAGE_KEY, String(value));
  } catch {
    // a private window or blocked storage: the choice just does not survive a reload.
  }
  const url = new URL(location.href);
  url.searchParams.set("finished", String(value));
  history.replaceState(null, "", url);
  renderFinishedField();
  redrawGraphArea();
}

// renderFinishedField puts the finished choice in the number field. A number
// field cannot hold the word "all", so the field is a text field while the
// choice is "all", and a number field again once a number is typed.
function renderFinishedField() {
  const field = document.getElementById("finished-hops");
  const all = state.finished === FINISHED_ALL;
  const type = all ? "text" : "number";
  if (field.type !== type) field.type = type;
  if (parseFinished(field.value) === state.finished) return;
  const typing = document.activeElement === field && parseFinished(field.value) === null;
  if (!typing) field.value = String(state.finished);
}

// renderViewControls shows which view is on, and the controls of that view
// alone: "finished within" belongs to the dependency view, "all dependencies"
// to the workflow view.
function renderViewControls() {
  document.querySelectorAll("#view-switch button[data-view]").forEach((btn) => {
    btn.setAttribute("aria-pressed", String(btn.dataset.view === state.view));
  });
  const dependencies = state.view === "dependencies";
  document.getElementById("finished-control").hidden = !dependencies;
  renderFinishedField();
  document.getElementById("all-deps").hidden = dependencies;
  renderGroupControl();
}

const GROUP_STORAGE_KEY = "acs-dashboard-group";

// readGroupChoice returns the property keys the page groups by when it opens:
// the "group" parameter of the address, else the stored choice, else none.
function readGroupChoice() {
  const fromURL = decodeGroupParam(new URLSearchParams(location.search).get("group"));
  if (fromURL) return fromURL;
  try {
    const stored = decodeGroupParam(localStorage.getItem(GROUP_STORAGE_KEY));
    if (stored) return stored;
  } catch {
    // a private window or blocked storage: no grouping.
  }
  return [];
}

// toggleGroup adds key to the order of the grouping, or removes it, and the
// page redraws.
function toggleGroup(key) {
  state.groupBy = toggleGroupKey(state.groupBy, key);
  persistGroupChoice();
  render();
}

// persistGroupChoice writes the order of the grouping to the storage and to
// the "group" parameter of the address (history.replaceState, like "label").
function persistGroupChoice() {
  const value = encodeGroupParam(state.groupBy);
  try {
    localStorage.setItem(GROUP_STORAGE_KEY, value);
  } catch {
    // a private window or blocked storage: the choice just does not survive a reload.
  }
  const url = new URL(location.href);
  if (value) url.searchParams.set("group", value);
  else url.searchParams.delete("group");
  history.replaceState(null, "", url);
}

// renderGroupControl shows the "group by" row in the dependency view: one
// toggle for each property, the order of the grouping as numbers on them.
// The row is rebuilt only when what it shows changes, so a focus stays.
function renderGroupControl() {
  const row = document.getElementById("group-control");
  const keys = groupableKeys(state.tasks, state.groupBy);
  row.hidden = state.view !== "dependencies";
  const signature = keys.map((k) => `${k}:${state.groupBy.indexOf(k)}`).join("|");
  if (row.dataset.key === signature) return;
  row.dataset.key = signature;
  const holder = document.getElementById("group-control-buttons");
  holder.innerHTML = "";
  for (const key of keys) {
    const place = state.groupBy.indexOf(key);
    const btn = document.createElement("button");
    btn.type = "button";
    btn.dataset.groupName = key;
    btn.setAttribute("aria-pressed", String(place >= 0));
    btn.append(propertyTitle(key));
    if (place >= 0) {
      const order = document.createElement("span");
      order.className = "group-order";
      order.textContent = String(place + 1);
      btn.appendChild(order);
    }
    btn.addEventListener("click", () => toggleGroup(key));
    holder.appendChild(btn);
  }
}

let elk = null;

// elkInstance returns the page's one ELK, started on first use.
function elkInstance() {
  elk ??= new ELK({ workerUrl: "/vendor/elk-worker.min.js" });
  return elk;
}

// renderDependencyGraph rebuilds #graphs as the dependency view: the chips
// at the places of the last layout, the arrows in an <svg>, then the layout
// itself ([settleDependencyLayout]). The scroll of the pane stays.
function renderDependencyGraph(root) {
  const { scrollTop, scrollLeft } = root;
  root.innerHTML = "";

  const nodes = dependencyNodes({
    tasks: state.tasks,
    workflows: state.workflows,
    matches: (t) => taskPassesFilter(t),
    finished: state.finished,
  });
  const edges = dependencyEdges(nodes);
  const tree = groupTree(nodes, state.groupBy, currentNeedsYou());

  const canvas = document.createElement("div");
  canvas.id = "dependency-graph";
  canvas.className = "dependency-graph";
  canvas.dataset.layout = "pending";

  const addBoxes = (level) => {
    for (const box of level.boxes) {
      const el = document.createElement("div");
      el.className = "dep-box";
      el.dataset.boxId = box.id;
      el.dataset.boxTitle = box.title;
      el.dataset.boxName = box.key;
      el.dataset.boxParent = parentBoxIds.get(box.id) || "";
      const title = document.createElement("div");
      title.className = "dep-box-title";
      title.textContent = box.title;
      title.style.top = `${BOX_GAP / 2 - 1}px`;
      title.style.left = `${BOX_GAP - 1}px`;
      title.style.lineHeight = `${BOX_TITLE_HEIGHT}px`;
      el.appendChild(title);
      canvas.appendChild(el);
      for (const inner of box.boxes) parentBoxIds.set(inner.id, box.id);
      addBoxes(box);
    }
  };
  const parentBoxIds = new Map();
  addBoxes(tree);

  const svg = document.createElementNS(SVG_NS, "svg");
  svg.setAttribute("id", "dependency-edges");
  svg.setAttribute("aria-hidden", "true");
  svg.appendChild(dependencyMarkerDefs());
  canvas.appendChild(svg);

  for (const node of nodes) {
    canvas.appendChild(
      renderChip(node.task, statusOf(state.workflows, node.task), {
        flow: true,
        category: node.category,
        muted: node.muted,
      })
    );
  }
  root.appendChild(canvas);

  const view = { nodes, edges, tree, canvas, svg, sizes: new Map(), signature: "" };
  state.depView = view;
  if (state.depLayout) {
    canvas.style.width = `${state.depLayout.width}px`;
    canvas.style.height = `${state.depLayout.height}px`;
  }
  root.scrollTop = scrollTop;
  root.scrollLeft = scrollLeft;
  settleDependencyLayout(view);
  root.scrollTop = scrollTop;
  root.scrollLeft = scrollLeft;
  updateFilterHiddenCount();
}

// settleDependencyLayout measures view's chips. With the same signature as
// the last layout, it places the chips from that layout at once. Otherwise
// it places the chips the last layout knows, hides the others and asks ELK
// for a new layout, after a short wait over a burst of events.
function settleDependencyLayout(view) {
  for (const chip of view.canvas.querySelectorAll(".chip[data-chip-id]")) {
    view.sizes.set(chip.dataset.chipId, { width: chip.offsetWidth, height: chip.offsetHeight });
  }
  for (const box of view.canvas.querySelectorAll(".dep-box")) {
    view.sizes.set(boxElkId(box.dataset.boxId), { width: box.querySelector(".dep-box-title").offsetWidth });
  }
  view.signature = layoutSignature(view.nodes, view.edges, view.sizes, view.tree);
  if (state.depLayout && state.depLayout.signature === view.signature) {
    paintDependencyLayout(view, state.depLayout);
    return;
  }
  paintDependencyLayout(view, null);
  scheduleDependencyLayout();
}

const scheduleDependencyLayout = debounce(() => {
  const view = state.depView;
  if (!view) return;
  const signature = view.signature;
  const graph = elkGraph(view.nodes, view.edges, view.sizes, view.tree);
  elkInstance()
    .layout(graph)
    .then((result) => {
      state.depLayout = { signature, ...layoutResult(result, view.edges, view.tree) };
      const current = state.depView;
      if (current && current.signature === signature) paintDependencyLayout(current, state.depLayout);
    })
    .catch((err) => {
      console.error("acs dashboard: the dependency layout failed", err);
      if (state.depView) state.depView.canvas.dataset.layout = "failed";
    });
}, 30);

// paintDependencyLayout places each chip of view at its position in layout
// and draws the arrows; layout is null, or a layout of other chips, while ELK
// works: the chips it has no place for stay hidden, and no arrow is drawn.
function paintDependencyLayout(view, layout) {
  const exact = layout !== null && layout.signature === view.signature;
  const known = layout || state.depLayout;
  if (known) {
    view.canvas.style.width = `${known.width}px`;
    view.canvas.style.height = `${known.height}px`;
    view.svg.setAttribute("width", known.width);
    view.svg.setAttribute("height", known.height);
  }
  for (const chip of view.canvas.querySelectorAll(".chip[data-chip-id]")) {
    const pos = known && known.positions.get(chip.dataset.chipId);
    chip.style.visibility = pos ? "" : "hidden";
    if (pos) {
      chip.style.left = `${pos.x}px`;
      chip.style.top = `${pos.y}px`;
    }
  }
  const boxPlaces = new Map(((exact && known && known.boxes) || []).map((b) => [b.id, b]));
  for (const el of view.canvas.querySelectorAll(".dep-box")) {
    const place = boxPlaces.get(el.dataset.boxId);
    el.style.visibility = place ? "" : "hidden";
    if (place) {
      el.style.left = `${place.x}px`;
      el.style.top = `${place.y}px`;
      el.style.width = `${place.width}px`;
      el.style.height = `${place.height}px`;
    }
  }
  for (const el of Array.from(view.svg.querySelectorAll("path[data-from]"))) el.remove();
  if (exact) {
    view.edges.forEach((edge, i) => {
      const path = document.createElementNS(SVG_NS, "path");
      path.dataset.from = edge.from;
      path.dataset.to = edge.to;
      path.dataset.kind = edge.kind;
      path.setAttribute("d", pathData(layout.paths[i]));
      view.svg.appendChild(path);
    });
  }
  view.canvas.dataset.layout = exact ? "done" : "pending";
  highlightDependencyEdges();
  if (exact && state.pendingReveal) {
    const id = state.pendingReveal;
    state.pendingReveal = null;
    chipElementById(id)?.scrollIntoView({ block: "center" });
  }
}

// highlightDependencyEdges marks the arrows of the selected task, as the
// overlay of the workflow view does: they stand out, the rest stay quiet.
function highlightDependencyEdges() {
  const svg = document.getElementById("dependency-edges");
  if (!svg) return;
  for (const path of svg.querySelectorAll("path[data-from]")) {
    const on = state.selectedId && (path.dataset.from === state.selectedId || path.dataset.to === state.selectedId);
    path.classList.toggle("highlight", Boolean(on));
    path.setAttribute("marker-end", on ? "url(#dep-arrow)" : "url(#edge-arrow)");
  }
}

// revealChip scrolls id's chip into view. In the dependency view the chip
// has a place only once ELK has laid out, so it waits for that.
function revealChip(id, opts) {
  if (state.view === "dependencies" && state.depView?.canvas.dataset.layout !== "done") {
    state.pendingReveal = id;
    return;
  }
  chipElementById(id)?.scrollIntoView(opts);
}

// --- workflow transition arrows ------------------------------------------

function renderAllTransitionOverlays() {
  document.querySelectorAll(".graph").forEach((graphEl) => {
    const wf = state.workflows.find((w) => w.name === graphEl.dataset.workflow);
    if (wf) renderTransitionsOverlay(graphEl, wf);
  });
}

function renderTransitionsOverlay(graphEl, wf) {
  const svg = graphEl.querySelector("svg.transitions-overlay");
  svg.innerHTML = "";
  const graphRect = graphEl.getBoundingClientRect();

  const boxes = new Map();
  graphEl.querySelectorAll(".status-box[data-status]").forEach((el) => {
    const r = el.getBoundingClientRect();
    boxes.set(el.dataset.status, {
      left: r.left - graphRect.left,
      top: r.top - graphRect.top,
      right: r.right - graphRect.left,
      bottom: r.bottom - graphRect.top,
      cx: r.left - graphRect.left + r.width / 2,
      cy: r.top - graphRect.top + r.height / 2,
    });
  });

  const layerIndex = new Map();
  wf.layers.forEach((layer, i) => layer.forEach((name) => layerIndex.set(name, i)));
  const shelfSet = new Set(wf.shelf || []);

  for (const tr of wf.transitions) {
    const from = boxes.get(tr.from);
    const to = boxes.get(tr.to);
    if (!from || !to) continue; // an interrupt endpoint has no box

    const path = document.createElementNS(SVG_NS, "path");
    let cls = "edge";
    let d;

    if (shelfSet.has(tr.from) || shelfSet.has(tr.to)) {
      cls += " shelf";
      const pathBox = shelfSet.has(tr.from) ? to : from;
      const shelfBox = shelfSet.has(tr.from) ? from : to;
      const downward = shelfSet.has(tr.to);
      const x = (pathBox.cx + shelfBox.cx) / 2;
      d = downward
        ? `M${pathBox.cx},${pathBox.bottom} C${x},${pathBox.bottom + 20} ${x},${shelfBox.top - 20} ${shelfBox.cx},${shelfBox.top}`
        : `M${shelfBox.cx},${shelfBox.top} C${x},${shelfBox.top - 20} ${x},${pathBox.bottom + 20} ${pathBox.cx},${pathBox.bottom}`;
    } else {
      const back = (layerIndex.get(tr.to) ?? 0) <= (layerIndex.get(tr.from) ?? 0);
      if (back) {
        cls += " back";
        const y = Math.max(from.bottom, to.bottom) + 24;
        d = `M${from.cx},${from.bottom} C${from.cx},${y} ${to.cx},${y} ${to.cx},${to.bottom}`;
      } else {
        const mx = (from.right + to.left) / 2;
        d = `M${from.right},${from.cy} C${mx},${from.cy} ${mx},${to.cy} ${to.left},${to.cy}`;
      }
    }

    if (tr.trigger) cls += " triggered";
    path.setAttribute("class", cls);
    path.setAttribute("d", d);
    path.setAttribute("marker-end", "url(#edge-arrow)");
    svg.appendChild(path);

    if (tr.trigger) {
      const text = document.createElementNS(SVG_NS, "text");
      text.setAttribute("class", "edge-label");
      text.setAttribute("x", from.cx + (to.cx - from.cx) * 0.4);
      text.setAttribute("y", Math.min(from.top, to.top) - 6);
      text.setAttribute("text-anchor", "middle");
      text.textContent = tr.trigger;
      svg.appendChild(text);
    }
  }
}

// --- moves: buttons, the note box, refusals and force ---------------------

function textEl(tag, text, cls) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  el.textContent = text;
  return el;
}

// htmlEl is [textEl] for a server-rendered `_html` field: the page's own
// one way to set innerHTML from the API, and never from plain text (D23,
// ACS-106). html is one of those fields — already safe, escaped HTML, with
// a real <a> for a URL or a task ID the server found in the plain text
// beside it.
function htmlEl(tag, html, cls) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  el.innerHTML = html || "";
  addCopyButtons(el);
  return el;
}

// addCopyButtons puts a "copy" button at the top right of each rendered code
// block under root: the page adds it on render, so the server's HTML carries
// no control. Inline code gets none.
function appendBlock(parent, blockHTML) {
  if (blockHTML) parent.appendChild(htmlEl("div", blockHTML, "md summary-block"));
}

function addCopyButtons(root) {
  attachCopyButtons(root, browserCopyEnv());
}

// renderMoveList builds one .move-group per status the moves of task lead
// to, in the workflow's status order, headed by that status. Under a
// heading each move is a row: a button, named by the transition, disabled
// with its reason when the engine refuses it now; a triggered transition
// instead shows "happens by itself"; the answer option (a task in a
// decision interrupt) gets its own text box, and a line takes the place of
// that box when the return of the task is deferred. allowForce adds the
// task-tab-only force control to each row.
function renderMoveList(task, opts) {
  const wrap = document.createElement("div");
  wrap.className = "move-list";
  const wf = workflowByName(task.workflow);
  const closed = ui.answeredElsewhere.has(answerKey(task.id, task.question_sequence));
  // Asking is not a human action from the dashboard, and a question that the
  // board holds closed has no row to send from.
  const noAnswer = closed || !!task.return_deferred;
  const human = (task.transitions || []).filter((tr) => tr.verb !== "ask" && tr.verb !== "ask --blocked-by" && !(noAnswer && tr.verb === "answer"));
  if (task.return_deferred) wrap.appendChild(renderReturnWaits(task, wf));
  const groups = buildMoveGroups(document, human, wf ? wf.statuses : [], (tr) => {
    if (tr.verb === "answer") return renderAnswerRow(task);
    if (tr.on) return textEl("div", `${tr.name || tr.to}: happens by itself: ${tr.on}`, "move-triggered");
    return renderMoveRow(task, tr, opts);
  });
  for (const g of groups) wrap.appendChild(g);
  if (!wrap.childElementCount) {
    wrap.appendChild(textEl("div", "no move is open from this status.", "move-empty"));
  }
  return wrap;
}

// renderReturnWaits says why a task whose return is deferred did not leave its
// interrupt. A task can wait for another task with no question, so only a
// decision interrupt says that there is an answer.
function renderReturnWaits(task, wf) {
  const status = wf && wf.statuses.find((s) => s.name === task.status);
  const answered = status && status.interrupt === "decision" ? "answered; " : "";
  return textEl("div", `${answered}${task.return_deferred}`, "return-waits move-info");
}

function renderMoveRow(task, tr, opts) {
  const row = document.createElement("div");
  row.className = "move-row";
  const key = actionKey(task.id, tr.name);
  const meta = transitionMeta(task.workflow, tr.name);
  const mandatory = !!(meta && meta.note_mandatory);
  const blocked = !!(tr.blocked && tr.blocked.length);

  const btnRow = document.createElement("div");
  btnRow.className = "move-btn-row";

  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "move-btn";
  btn.textContent = tr.name || `move to ${tr.to}`;
  btn.disabled = blocked;
  if (blocked) btn.title = tr.blocked.join("; ");
  btn.addEventListener("click", () => onMoveButtonClick(task, tr, key, mandatory));
  markPending(btn, key);
  btnRow.appendChild(btn);

  if (!blocked && ui.noteFor !== key) {
    const addNote = document.createElement("button");
    addNote.type = "button";
    addNote.className = "add-note-toggle";
    addNote.textContent = mandatory ? "note\u2026" : "+ note";
    addNote.title = mandatory ? "this move needs a note" : "add an optional note";
    addNote.addEventListener("click", () => {
      ui.noteFor = key;
      rerenderSelectionUI();
    });
    btnRow.appendChild(addNote);
  }

  if (opts.allowForce) {
    btnRow.appendChild(renderForceToggle(key));
  }
  row.appendChild(btnRow);

  if (blocked) {
    row.appendChild(textEl("div", tr.blocked.join("; "), "move-reason"));
  }
  if (tr.info && tr.info.length) {
    row.appendChild(textEl("div", tr.info.join("; "), "move-info"));
  }
  if (ui.noteFor === key) {
    row.appendChild(renderNoteBox(task, tr, key, mandatory));
  }
  if (ui.forceFor === key) {
    row.appendChild(renderForceConfirm(task, tr, key, meta));
  }
  if (ui.errorFor === key) {
    row.appendChild(textEl("div", ui.errorText, "move-error"));
  }
  return row;
}

function onMoveButtonClick(task, tr, key, mandatory) {
  if (mandatory) {
    ui.noteFor = key;
    rerenderSelectionUI();
    return;
  }
  const note = ui.noteFor === key ? noteText(key) : "";
  sendMove(task.id, key, tr.to, note, false);
}

function renderNoteBox(task, tr, key, mandatory) {
  const box = document.createElement("div");
  box.className = "note-box";
  const textarea = document.createElement("textarea");
  keyFocus(textarea, key);
  textarea.value = noteText(key);
  textarea.rows = 2;
  textarea.placeholder = mandatory ? "say what to change (required)" : "an optional note";
  textarea.addEventListener("input", (e) => {
    setMoveNote(task.id, key, e.target.value);
    sendBtn.disabled = mandatory && !e.target.value.trim();
  });
  box.appendChild(textarea);

  const actions = document.createElement("div");
  actions.className = "note-box-actions";
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "send";
  sendBtn.disabled = mandatory && !noteText(key).trim();
  sendBtn.addEventListener("click", () => sendMove(task.id, key, tr.to, noteText(key), false));
  markPending(sendBtn, key);
  actions.appendChild(sendBtn);

  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", () => {
    forgetNote(key);
    rerenderSelectionUI();
  });
  actions.appendChild(cancelBtn);
  box.appendChild(actions);
  return box;
}

// renderForceToggle is the task-tab-only "force" control beside a move
// button: it opens a confirmation that repeats what force skips, by name,
// before it sends {force: true}.
function renderForceToggle(key) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "force-toggle";
  btn.textContent = "force\u2026";
  btn.title = "skip the conditions and the checks of this move; its actions run";
  btn.addEventListener("click", () => {
    ui.forceFor = ui.forceFor === key ? null : key;
    rerenderSelectionUI();
  });
  return btn;
}

function renderForceConfirm(task, tr, key, meta) {
  const box = document.createElement("div");
  box.className = "force-confirm";
  const validators = (meta && meta.validators) || [];
  box.appendChild(
    textEl(
      "p",
      validators.length
        ? `Force skips: validators: ${validators.join(", ")}.`
        : "Force skips no condition or check on this move, but still records it as forced.",
      "force-confirm-text"
    )
  );
  const row = document.createElement("div");
  row.className = "force-confirm-actions";
  const confirmBtn = document.createElement("button");
  confirmBtn.type = "button";
  confirmBtn.className = "force-confirm-btn";
  confirmBtn.textContent = "force the move";
  confirmBtn.addEventListener("click", () => {
    const note = ui.noteFor === key ? noteText(key) : "";
    sendMove(task.id, key, tr.to, note, true);
  });
  markPending(confirmBtn, key, "forcing…");
  row.appendChild(confirmBtn);
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", () => {
    ui.forceFor = null;
    rerenderSelectionUI();
  });
  row.appendChild(cancelBtn);
  box.appendChild(row);
  return box;
}

function renderAnswerRow(task) {
  const row = document.createElement("div");
  row.className = "move-row answer-row";
  const key = answerKey(task.id, task.question_sequence);
  row.appendChild(textEl("div", "answer:", "move-label"));
  const textarea = answerTextarea(key, () => {
    sendBtn.disabled = !textarea.value.trim();
  });
  row.appendChild(textarea);
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.className = "move-btn";
  sendBtn.textContent = "send answer";
  sendBtn.disabled = !textarea.value.trim();
  sendBtn.addEventListener("click", () => sendAnswer(task.id, task.question_sequence, textarea.value));
  row.appendChild(sendBtn);
  if (ui.errorFor === key) row.appendChild(textEl("div", ui.errorText, "move-error"));
  return row;
}

// rerenderSelectionUI redraws the graph area, the task tab and the Needs you
// column from the current state, with no data refetch: for a UI-only
// change, such as opening a note box, a force confirmation or a move going
// pending, that never touches the server until its own button is pressed.
// A task's move buttons can appear in more than one of these places at
// once, so a key in ui (noteFor, errorFor, pendingFor) is redrawn in all of
// them together, not just the one the click came from.
function rerenderSelectionUI() {
  return keepFocus(document, rerenderSelectionUINow);
}

function rerenderSelectionUINow() {
  redrawGraphArea();
  renderTaskTab();
  renderNeedsYou();
}

async function sendMove(taskID, key, to, note, force) {
  ui.pendingFor = key;
  ui.errorFor = null;
  rerenderSelectionUI();
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/move`, { to, note, force });
  ui.pendingFor = null;
  if (!ok) {
    ui.errorFor = key;
    ui.errorText = body.error || "the move was refused.";
    rerenderSelectionUI();
    return;
  }
  forgetNote(key);
  ui.forceFor = null;
  ui.errorFor = null;
  await loadAll();
}

// sendAnswer sends text as the answer to the question that the event with
// sequence number question asked. A board that holds that question closed leaves the box as answered
// elsewhere, even before the page has drawn the close.
async function sendAnswer(taskID, question, text) {
  const key = answerKey(taskID, question);
  if (ui.sendingAnswers.has(key)) return;
  ui.sendingAnswers.add(key);
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/answer`, { text, question });
  ui.sendingAnswers.delete(key);
  if (!ok) {
    ui.errorFor = key;
    ui.errorText = body.error || "the answer was refused.";
    if (body.question_closed) ui.answeredElsewhere.add(key);
    settleAnswers();
    rerenderSelectionUI();
    if (body.question_closed) await loadAll();
    return;
  }
  forgetAnswer(key);
  ui.errorFor = null;
  await loadAll();
}

async function sendAck(taskID, sequences) {
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/ack`, { sequences });
  if (!ok) {
    console.error("acs dashboard: ack refused", body.error);
    return;
  }
  await loadAll();
}

async function sendReject(taskID, sequence, key, note, rerender) {
  ui.pendingFor = key;
  ui.errorFor = null;
  rerender();
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/reject`, { sequence, note });
  ui.pendingFor = null;
  if (!ok) {
    ui.errorFor = key;
    ui.errorText = body.error || "the rejection was refused.";
    rerender();
    return;
  }
  forgetNote(key);
  ui.errorFor = null;
  await loadAll();
}

// addRejectControl adds the "reject" control of one open assumption to row,
// with the keyed note box (reject:TASK:SEQ) when it is open. rerender
// redraws the context that owns row.
function addRejectControl(row, taskID, a, rerender) {
  const key = rejectKey(taskID, a.sequence);
  appendRejectControl(document, row, {
    key,
    open: ui.noteFor === key,
    text: noteText(key),
    pending: ui.pendingFor === key,
    error: ui.errorFor === key ? ui.errorText : "",
    focus: keyFocus,
    onToggle: () => {
      ui.noteFor = ui.noteFor === key ? null : key;
      ui.noteTexts.delete(key);
      rerender();
    },
    onInput: (v) => {
      ui.noteTexts.set(key, v);
    },
    onSend: () => sendReject(taskID, a.sequence, key, noteText(key), rerender),
    onCancel: () => {
      ui.noteFor = null;
      ui.noteTexts.delete(key);
      rerender();
    },
  });
}

async function sendNote(taskID, text) {
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/note`, { text });
  if (!ok) {
    console.error("acs dashboard: note refused", body.error);
    return;
  }
  ui.standaloneNoteTexts.delete(taskID);
  await loadAll();
}

async function sendPriority(taskID, priority) {
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/priority`, { priority });
  if (!ok) {
    console.error("acs dashboard: priority refused", body.error);
    return;
  }
  ui.priorityDraft = null;
  await loadAll();
}

// --- the right column: its width, its tabs -----------------------------
//
// The right column (ACS-119) shows one of two tabs at a time: Needs you, or
// the selected task's details (ACS-146). The human drags its inner edge to
// choose one width for both, kept in localStorage like the notifications
// choice: only a pixel number, never sent to the server. [wireResize]
// (panel_resize.js) wires the drag, the double-click reset and the guarded
// storage, and hands back its apply function so a later window resize can
// call it again without dropping the human's chosen width.

const NEEDS_YOU_WIDTH_STORAGE_KEY = "acs-dashboard-needs-you-width";

// PHONE_BREAKPOINT must match the max-width in style.css's own phone-width
// rule: below it, the column keeps its stacked, full-width layout with no
// handle, so no stored or dragged width ever applies to it.
const PHONE_BREAKPOINT = 900;

const applyNeedsYouWidth = wireResize(document.getElementById("needs-you-resize-handle"), document.getElementById("needs-you"), {
  min: NEEDS_YOU_MIN_WIDTH,
  maxRatio: NEEDS_YOU_MAX_WIDTH_RATIO,
  defaultPx: NEEDS_YOU_DEFAULT_WIDTH,
  storageKey: NEEDS_YOU_WIDTH_STORAGE_KEY,
  phoneBreakpoint: PHONE_BREAKPOINT,
});

// showTab switches what the column shows without touching the selection.
function showTab(tab) {
  if (tab === "task" && !state.selectedId) return;
  state.rightTab = tab;
  renderNeedsYou();
  renderTaskTab();
}

// renderTabStrip draws the column's tab strip: "Needs you (N)" always, and
// "<emoji> <task id>" while a task is selected.
function renderTabStrip() {
  const strip = document.getElementById("right-tabs");
  strip.innerHTML = "";
  const add = (tab, text, onClick) => {
    const btn = textEl("button", text, "right-tab");
    btn.type = "button";
    btn.setAttribute("role", "tab");
    btn.setAttribute("aria-selected", String(state.rightTab === tab));
    if (state.rightTab === tab) btn.classList.add("active");
    btn.addEventListener("click", onClick);
    strip.appendChild(btn);
    return btn;
  };
  add("needs", `Needs you (${needsYouCount()})`, () => showTab("needs"));
  if (!state.selectedId) return;
  const task = state.tasksById.get(state.selectedId);
  const label = `${emojiPrefix(task && task.emoji)}${state.selectedId}`;
  add("task", label, () => showTab("task"));
  const close = textEl("button", "\u00d7", "right-tab-close");
  close.type = "button";
  close.setAttribute("aria-label", "close");
  close.addEventListener("click", () => selectTask(null, { toggle: false }));
  strip.appendChild(close);
}

// renderTaskTab is the task tab's one draw path, reached from a chip click,
// a deep link (?select=), the keyboard, and every data refresh alike.
function renderTaskTab() {
  return keepFocus(document, renderTaskTabNow);
}

function renderTaskTabNow() {
  renderTabStrip();
  const showTask = state.rightTab === "task" && !!state.selectedId;
  document.getElementById("needs-you-content").hidden = showTask;
  const content = document.getElementById("task-content");
  content.hidden = !showTask;
  if (!showTask) return;

  content.innerHTML = "";
  const task = state.selectedTask;

  if (!task) {
    content.appendChild(textEl("p", "loading\u2026", "task-loading"));
    return;
  }

  const head = document.createElement("div");
  head.className = "task-head";
  head.appendChild(textEl("div", `${emojiPrefix(task.emoji)}${task.id}`, "task-id"));
  head.appendChild(textEl("h2", task.title, "task-title"));
  head.appendChild(
    textEl(
      "div",
      `${task.status} \u00b7 ${task.type}${task.owner ? " \u00b7 owner: " + task.owner : ""} \u00b7 since ${formatSince(task.since)}`,
      "task-meta"
    )
  );
  content.appendChild(head);

  if (task.body_human_html) {
    const box = document.createElement("div");
    box.className = "task-body-human";
    box.innerHTML = task.body_human_html;
    addCopyButtons(box);
    content.appendChild(box);
  }
  if (task.body_html) {
    const box = document.createElement("div");
    box.className = "task-body";
    box.innerHTML = task.body_html;
    addCopyButtons(box);
    content.appendChild(box);
  }

  if (task.links && Object.keys(task.links).length) {
    content.appendChild(renderTaskLinks(task));
  }

  const rel = renderTaskRelations(task);
  if (rel) content.appendChild(rel);

  if (task.sessions && task.sessions.length) {
    content.appendChild(renderTaskSessions(task.id, task.sessions, task.stale, task.owner));
  }

  content.appendChild(textEl("h3", "Actions", "task-section-heading"));
  for (const key of ui.answeredElsewhere) {
    if (!key.startsWith(`${task.id}:`)) continue;
    const box = document.createElement("div");
    box.className = "answered-item";
    appendAnsweredElsewhere(box, key);
    content.appendChild(box);
  }
  content.appendChild(renderMoveList(task, { allowForce: true }));

  content.appendChild(renderTaskAssumptions(task));
  content.appendChild(renderWithdrawnAssumptions(task));
  content.appendChild(renderTaskPriority(task));
  content.appendChild(renderTaskNote(task));
  content.appendChild(renderTaskHistory(task.history || []));
}

function renderTaskLinks(task) {
  const box = document.createElement("div");
  box.className = "task-links";
  const openable = new Set(task.openable_links || []);
  for (const [kind, url] of Object.entries(task.links)) {
    const row = document.createElement("div");
    row.className = "task-link-row";
    const a = document.createElement("a");
    a.href = url;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.textContent = `${kind}: ${url}`;
    row.appendChild(a);
    if (openable.has(kind)) appendOpenButton(row, task.id, kind);
    box.appendChild(row);
  }
  return box;
}

// appendOpenButton appends the button that has the server open a file link,
// which a page cannot do itself, and the refusal of its last press.
function appendOpenButton(row, taskID, kind) {
  const btn = textEl("button", "open", "open-link-btn");
  btn.type = "button";
  btn.addEventListener("click", () => sendOpen(taskID, kind));
  row.appendChild(btn);
  if (ui.openErrorFor === actionKey(taskID, kind)) {
    row.appendChild(textEl("div", ui.openErrorText, "move-error"));
  }
}

async function sendOpen(taskID, kind) {
  ui.openErrorFor = null;
  const { ok, body } = await postJSON(`/api/tasks/${taskID}/open`, { kind });
  if (!ok) {
    ui.openErrorFor = actionKey(taskID, kind);
    ui.openErrorText = body.error || "could not open the file.";
  }
  renderTaskTab();
}

function renderTaskRelations(task) {
  const rows = relationRows(task);
  if (!rows.length) return null;
  const box = document.createElement("div");
  box.className = "task-relations";
  for (const { label, ids } of rows) box.appendChild(relationRow(label, ids));
  return box;
}

function relationRow(label, ids) {
  const row = document.createElement("div");
  row.className = "relation-row";
  row.appendChild(textEl("span", label + ": ", "relation-label"));
  ids.forEach((id, i) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "relation-link";
    btn.textContent = id;
    btn.addEventListener("click", () => selectTask(id, { toggle: false }));
    row.appendChild(btn);
    if (i < ids.length - 1) row.appendChild(document.createTextNode(", "));
  });
  return row;
}

function renderTaskSessions(taskID, sessions, stale, owner) {
  const box = document.createElement("div");
  box.className = "task-sessions";
  box.appendChild(textEl("h3", "Sessions", "task-section-heading"));
  const lines = chipSessionLines(sessions, stale, owner);
  const all = sessions || [];
  const sessionRow = (line, s, withMarks) => {
    const row = document.createElement("div");
    row.className = "session-row";
    if (s.session_id) row.dataset.sessionId = s.session_id;
    const waits = withMarks ? s.waits : "";
    row.appendChild(document.createTextNode(sessionLineText(line, waits)));
    if (withMarks) appendSessionMarks(row, line);
    if (s.message && !waits) row.appendChild(document.createTextNode(` \u2014 ${s.message}`));
    return row;
  };
  for (const line of lines) {
    if (!line.count) {
      const row = sessionRow(line, all[line.indices[0]] || {}, true);
      if (line.showFocus) {
        row.appendChild(renderFocusControl(taskID, line.agent, "button"));
        appendFocusError(row, taskID, line.agent);
      }
      box.appendChild(row);
      continue;
    }
    const group = document.createElement("details");
    group.className = "session-group";
    const groupKey = `${taskID}:${line.agent}:${line.state}`;
    group.open = ui.openSessionGroups.has(groupKey);
    group.addEventListener("toggle", () => {
      if (group.open) ui.openSessionGroups.add(groupKey);
      else ui.openSessionGroups.delete(groupKey);
    });
    const summary = document.createElement("summary");
    summary.appendChild(document.createTextNode(sessionLineText(line)));
    appendSessionMarks(summary, line);
    group.appendChild(summary);
    const single = { ...line, count: 0 };
    for (const i of line.indices) group.appendChild(sessionRow(single, all[i], false));
    box.appendChild(group);
  }
  return box;
}

function renderTaskAssumptions(task) {
  const box = document.createElement("div");
  box.className = "task-assumptions";
  const open = (state.needsYou && state.needsYou.assumptions) || [];
  const mine = open.filter((a) => a.id === task.id);
  if (!mine.length) return box;
  box.appendChild(textEl("h3", "Open assumptions", "task-section-heading"));
  for (const a of mine) {
    const row = document.createElement("div");
    row.className = "assumption-row";
    row.appendChild(renderAssumptionText(a));
    const ackBtn = document.createElement("button");
    ackBtn.type = "button";
    ackBtn.textContent = "acknowledge";
    ackBtn.addEventListener("click", () => sendAck(task.id, [a.sequence]));
    row.appendChild(ackBtn);
    addRejectControl(row, task.id, a, rerenderSelectionUI);
    box.appendChild(row);
  }
  if (mine.length > 1) {
    const ackAll = document.createElement("button");
    ackAll.type = "button";
    ackAll.className = "ack-all-btn";
    ackAll.textContent = "acknowledge all";
    ackAll.addEventListener("click", () => sendAck(task.id, []));
    box.appendChild(ackAll);
  }
  return box;
}

// renderWithdrawnAssumptions lists each withdrawn assumption with its
// reason. It has no controls: a withdrawal is final.
function renderWithdrawnAssumptions(task) {
  const box = document.createElement("div");
  box.className = "task-assumptions";
  const withdrawn = task.withdrawn_assumptions || [];
  if (!withdrawn.length) return box;
  box.appendChild(textEl("h3", "Withdrawn assumptions", "task-section-heading"));
  for (const a of withdrawn) {
    const row = document.createElement("div");
    row.className = "withdrawn-assumption-row";
    row.appendChild(renderAssumptionText(a));
    const reason = document.createElement("div");
    reason.className = "withdrawn-reason";
    reason.appendChild(document.createTextNode(`withdrawn by ${a.withdrawn_by}: `));
    reason.appendChild(htmlEl("div", a.reason_html, "md"));
    row.appendChild(reason);
    box.appendChild(row);
  }
  return box;
}

function renderTaskPriority(task) {
  const box = document.createElement("div");
  box.className = "task-priority";
  box.appendChild(textEl("h3", "Priority", "task-section-heading"));
  const input = document.createElement("input");
  keyFocus(input, "priority:" + task.id);
  input.type = "number";
  input.value = ui.priorityDraft != null ? ui.priorityDraft : task.priority != null ? task.priority : "";
  input.placeholder = "none";
  input.addEventListener("input", (e) => {
    ui.priorityDraft = e.target.value;
  });
  box.appendChild(input);
  const setBtn = document.createElement("button");
  setBtn.type = "button";
  setBtn.textContent = "set";
  setBtn.addEventListener("click", () => {
    const raw = ui.priorityDraft != null ? ui.priorityDraft : input.value;
    const n = parseInt(raw, 10);
    if (Number.isNaN(n)) return;
    sendPriority(task.id, n);
  });
  box.appendChild(setBtn);
  const clearBtn = document.createElement("button");
  clearBtn.type = "button";
  clearBtn.textContent = "clear";
  clearBtn.addEventListener("click", () => sendPriority(task.id, null));
  box.appendChild(clearBtn);
  return box;
}

function renderTaskNote(task) {
  const box = document.createElement("div");
  box.className = "task-note";
  box.appendChild(textEl("h3", "Notes", "task-section-heading"));
  if (task.last_note) {
    const div = document.createElement("div");
    div.className = "task-last-note";
    div.appendChild(document.createTextNode("last: "));
    div.appendChild(htmlEl("div", task.last_note_html, "md"));
    box.appendChild(div);
  }
  const textarea = document.createElement("textarea");
  textarea.rows = 2;
  keyFocus(textarea, "note:" + task.id);
  textarea.placeholder = "add a note";
  textarea.value = ui.standaloneNoteTexts.get(task.id) || "";
  textarea.addEventListener("input", (e) => {
    ui.standaloneNoteTexts.set(task.id, e.target.value);
  });
  box.appendChild(textarea);
  const addBtn = document.createElement("button");
  addBtn.type = "button";
  addBtn.textContent = "add note";
  addBtn.addEventListener("click", () => {
    if (!textarea.value.trim()) return;
    sendNote(task.id, textarea.value);
  });
  box.appendChild(addBtn);
  return box;
}

function renderTaskHistory(history) {
  const box = document.createElement("div");
  box.className = "task-history";
  box.appendChild(textEl("h3", "History", "task-section-heading"));
  const list = document.createElement("ul");
  list.className = "history-list";
  for (const e of [...history].reverse()) {
    const li = document.createElement("li");
    li.className = "history-entry";
    if (e.output) {
      const details = document.createElement("details");
      const summary = document.createElement("summary");
      summary.appendChild(htmlEl("span", e.summary_html));
      appendBlock(details, e.block_html);
      details.appendChild(summary);
      const pre = document.createElement("pre");
      pre.className = "history-output";
      pre.textContent = e.output;
      details.appendChild(pre);
      li.appendChild(details);
    } else if (e.type === "check.ran" || e.type === "action.ran") {
      const details = document.createElement("details");
      const summary = document.createElement("summary");
      summary.appendChild(htmlEl("span", e.summary_html));
      appendBlock(details, e.block_html);
      details.appendChild(summary);
      li.appendChild(details);
    } else {
      li.appendChild(htmlEl("span", e.summary_html));
      appendBlock(li, e.block_html);
    }
    list.appendChild(li);
  }
  box.appendChild(list);
  return box;
}

// --- the Needs you column --------------------------------------------------

function renderNeedsYou() {
  return keepFocus(document, renderNeedsYouNow);
}

function renderNeedsYouNow() {
  renderTabStrip();
  const aside = document.getElementById("needs-you-content");
  aside.hidden = state.rightTab === "task" && !!state.selectedId;
  aside.innerHTML = "";
  aside.appendChild(textEl("h2", "Needs you", "needs-you-heading"));
  if (!state.needsYou) return;
  const full = withAnsweredQuestions(state.needsYou);
  const { view: n, hidden } = filterNeedsYou(full, state.tasks, state.filter);
  if (hidden > 0) {
    const note = document.createElement("p");
    note.className = "needs-you-hidden";
    note.appendChild(document.createTextNode(`${hidden} hidden by the filter `));
    const clear = document.createElement("button");
    clear.type = "button";
    clear.textContent = "clear";
    clear.addEventListener("click", clearFilter);
    note.appendChild(clear);
    aside.appendChild(note);
  }

  const hasAny =
    (n.waiting && n.waiting.length) ||
    (n.unwatched && n.unwatched.length) ||
    (n.silent && n.silent.length) ||
    (n.questions && n.questions.length) ||
    (n.needs && n.needs.length) ||
    (n.assumptions && n.assumptions.length);
  if (!hasAny) {
    aside.appendChild(textEl("p", "Nothing needs you.", "needs-you-empty"));
    return;
  }

  if (n.waiting && n.waiting.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Waiting for input", "needs-section-heading"));
    for (const w of n.waiting) {
      const row = document.createElement("div");
      row.className = "needs-item waiting-item";
      const link = document.createElement("button");
      link.type = "button";
      link.className = "needs-task-link";
      link.textContent = `${emojiPrefix(w.emoji)}${w.id} \u2014 ${w.title}`;
      link.addEventListener("click", () => focusTask(w.id));
      const head = document.createElement("div");
      head.className = "needs-item-head";
      head.appendChild(link);
      if (!w.process_gone) head.appendChild(renderFocusControl(w.id, w.agent, "button"));
      row.appendChild(head);
      appendFocusError(row, w.id, w.agent);
      const detail = document.createElement("div");
      detail.className = "needs-item-detail";
      const ago = `${formatSince(w.since)} ago`;
      detail.appendChild(
        document.createTextNode(
          w.process_gone
            ? `${w.agent} · its process is gone · it began to wait ${ago}`
            : `${w.agent} ${w.waits || "waits"} in its own window, since ${ago}`
        )
      );
      if (w.message && !w.waits) {
        detail.appendChild(document.createTextNode(": "));
        detail.appendChild(htmlEl("div", w.message_html, "md"));
      }
      row.appendChild(detail);
      section.appendChild(row);
    }
    aside.appendChild(section);
  }

  if (n.unwatched && n.unwatched.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Unwatched", "needs-section-heading"));
    for (const u of n.unwatched) {
      const row = document.createElement("div");
      row.className = "needs-item";
      const head = document.createElement("div");
      head.className = "needs-item-head";
      head.appendChild(textEl("span", `${u.agent}: no wait armed, since ${formatSince(u.since)} ago`));
      head.appendChild(renderFocusControl("", u.agent, "button"));
      row.appendChild(head);
      appendFocusError(row, "", u.agent);
      section.appendChild(row);
    }
    aside.appendChild(section);
  }

  if (n.silent && n.silent.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Silent", "needs-section-heading"));
    for (const s of n.silent) {
      const row = document.createElement("div");
      row.className = "needs-item silent-item";
      const link = document.createElement("button");
      link.type = "button";
      link.className = "needs-task-link";
      link.textContent = `${emojiPrefix(s.emoji)}${s.id} \u2014 ${s.title}`;
      link.addEventListener("click", () => focusTask(s.id));
      const head = document.createElement("div");
      head.className = "needs-item-head";
      head.appendChild(link);
      head.appendChild(renderFocusControl(s.id, s.agent, "button"));
      row.appendChild(head);
      appendFocusError(row, s.id, s.agent);
      const detail = document.createElement("div");
      detail.className = "needs-item-detail";
      detail.appendChild(document.createTextNode(`${s.agent} `));
      const mark = document.createElement("span");
      mark.className = "session-silent";
      mark.dataset.since = s.since;
      mark.dataset.bare = "1";
      mark.textContent = silentText(s.since, Date.now());
      detail.appendChild(mark);
      detail.appendChild(document.createTextNode(`, ${s.state}`));
      row.appendChild(detail);
      section.appendChild(row);
    }
    aside.appendChild(section);
  }

  if (n.questions && n.questions.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Questions", "needs-section-heading"));
    for (const q of n.questions) {
      section.appendChild(renderQuestionItem(q));
    }
    aside.appendChild(section);
  }

  if (n.needs && n.needs.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Your statuses", "needs-section-heading"));
    for (const t of n.needs) {
      section.appendChild(renderNeedsTaskItem(t));
    }
    aside.appendChild(section);
  }

  if (n.assumptions && n.assumptions.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Assumptions", "needs-section-heading"));
    const byTask = new Map();
    for (const a of n.assumptions) {
      if (!byTask.has(a.id)) byTask.set(a.id, []);
      byTask.get(a.id).push(a);
    }
    for (const [taskID, items] of byTask) {
      const group = document.createElement("div");
      group.className = "assumption-group";
      const link = document.createElement("button");
      link.type = "button";
      link.className = "needs-task-link";
      link.textContent = `${emojiPrefix(items[0].emoji)}${taskID}`;
      link.addEventListener("click", () => focusTask(taskID));
      group.appendChild(link);
      for (const a of items) {
        const row = document.createElement("div");
        row.className = "assumption-row";
        row.appendChild(renderAssumptionText(a));
        const ackBtn = document.createElement("button");
        ackBtn.type = "button";
        ackBtn.textContent = "acknowledge";
        ackBtn.addEventListener("click", () => sendAck(taskID, [a.sequence]));
        row.appendChild(ackBtn);
        addRejectControl(row, taskID, a, renderNeedsYou);
        group.appendChild(row);
      }
      if (items.length > 1) {
        const ackAll = document.createElement("button");
        ackAll.type = "button";
        ackAll.className = "ack-all-btn";
        ackAll.textContent = "acknowledge all on " + taskID;
        ackAll.addEventListener("click", () => sendAck(taskID, []));
        group.appendChild(ackAll);
      }
      section.appendChild(group);
    }
    aside.appendChild(section);
  }
}

// renderAssumptionText builds one assumption's own line — "#N actor:
// text", with a link for a URL or a task ID in text ([linkify], ACS-106) —
// shared by the "Needs you" column's own assumptions section and the
// task tab's open and withdrawn ones.
function renderAssumptionText(a) {
  const span = document.createElement("span");
  span.className = "assumption-text";
  span.appendChild(document.createTextNode(`#${a.sequence} ${a.actor}: `));
  span.appendChild(htmlEl("div", a.text_html, "md"));
  return span;
}

// focusTask selects a task from the Needs you column and highlights its
// chip in the graph, per the acceptance criteria ("clicking an item
// highlights its chip in the graph"); it also shows the task's tab, since a
// column item's task tab replaces the column's own list.
function focusTask(id) {
  selectTask(id, { toggle: false });
  revealChip(id, { behavior: "smooth", block: "center" });
}

function renderQuestionItem(q) {
  const box = document.createElement("div");
  box.className = q.answeredKey ? "needs-item answered-item" : "needs-item question-item";
  const link = document.createElement("button");
  link.type = "button";
  link.className = "needs-task-link";
  link.textContent = `${emojiPrefix(q.emoji)}${q.id}`;
  link.addEventListener("click", () => focusTask(q.id));
  box.appendChild(link);
  const detail = document.createElement("div");
  detail.className = "needs-item-detail";
  detail.appendChild(document.createTextNode(`${q.actor} asked: `));
  detail.appendChild(htmlEl("div", q.question_html, "md"));
  box.appendChild(detail);

  if (q.answeredKey) {
    appendAnsweredElsewhere(box, q.answeredKey);
    return box;
  }

  const key = answerKey(q.id, q.sequence);
  ui.questionsSeen.set(key, q);
  const textarea = answerTextarea(key, () => {
    sendBtn.disabled = !textarea.value.trim();
  });
  box.appendChild(textarea);
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "answer";
  sendBtn.disabled = !textarea.value.trim();
  sendBtn.addEventListener("click", () => sendAnswer(q.id, q.sequence, textarea.value));
  box.appendChild(sendBtn);
  if (ui.errorFor === key) box.appendChild(textEl("div", ui.errorText, "move-error"));
  return box;
}

function renderNeedsTaskItem(t) {
  const box = document.createElement("div");
  box.className = "needs-item task-item";
  const link = document.createElement("button");
  link.type = "button";
  link.className = "needs-task-link";
  link.textContent = `${emojiPrefix(t.emoji)}${t.id} \u2014 ${t.title}`;
  link.addEventListener("click", () => focusTask(t.id));
  box.appendChild(link);
  box.appendChild(textEl("div", `${t.status} \u00b7 since ${formatSince(t.since)} ago`, "needs-item-detail"));
  if (t.needs) box.appendChild(htmlEl("div", t.needs_html, "needs-item-needs md"));
  if (t.excerpt) box.appendChild(htmlEl("blockquote", t.excerpt_html, "needs-item-excerpt md"));

  // A "Needs you" item does not name its workflow; the task list does.
  const workflow = state.tasksById.get(t.id)?.workflow;
  const wf = workflowByName(workflow);
  const renderNeedsMove = (move) => {
    const row = document.createElement("div");
    row.className = "move-row";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "move-btn";
    btn.textContent = move.name || `move to ${move.to}`;
    const blocked = !!(move.blocked && move.blocked.length);
    btn.disabled = blocked;
    if (blocked) btn.title = move.blocked.join("; ");
    const meta = transitionMeta(workflow, move.name);
    const mandatory = !!(meta && meta.note_mandatory);
    const key = actionKey(t.id, move.name);
    btn.addEventListener("click", () => {
      if (mandatory) {
        ui.noteFor = key;
        renderNeedsYou();
        return;
      }
      sendMove(t.id, key, move.to, "", false);
    });
    markPending(btn, key);
    row.appendChild(btn);
    if (blocked) row.appendChild(textEl("div", move.blocked.join("; "), "move-reason"));
    if (ui.noteFor === key) {
      row.appendChild(renderNoteBoxStandalone(t.id, move.to, key, mandatory, renderNeedsYou));
    }
    if (ui.errorFor === key) row.appendChild(textEl("div", ui.errorText, "move-error"));
    return row;
  };
  for (const g of buildMoveGroups(document, t.moves || [], wf ? wf.statuses : [], renderNeedsMove)) {
    box.appendChild(g);
  }
  return box;
}

// renderNoteBoxStandalone is [renderNoteBox] for a context that only has
// task.id and the target status, such as a Needs you row, which does not
// carry a full task-detail object to key its own rerender off; onChange
// redraws just that context after opening, canceling or sending.
function renderNoteBoxStandalone(taskID, to, key, mandatory, onChange) {
  const box = document.createElement("div");
  box.className = "note-box";
  const textarea = document.createElement("textarea");
  keyFocus(textarea, key);
  textarea.value = noteText(key);
  textarea.rows = 2;
  textarea.placeholder = mandatory ? "say what to change (required)" : "an optional note";
  textarea.addEventListener("input", (e) => {
    setMoveNote(taskID, key, e.target.value);
    sendBtn.disabled = mandatory && !e.target.value.trim();
  });
  box.appendChild(textarea);

  const actions = document.createElement("div");
  actions.className = "note-box-actions";
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "send";
  sendBtn.disabled = mandatory && !noteText(key).trim();
  sendBtn.addEventListener("click", () => sendMove(taskID, key, to, noteText(key), false));
  markPending(sendBtn, key);
  actions.appendChild(sendBtn);
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", () => {
    forgetNote(key);
    onChange();
  });
  actions.appendChild(cancelBtn);
  box.appendChild(actions);
  return box;
}

// --- the event panel (D23, ACS-75) -----------------------------------------
//
// One line at the bottom with the latest event; pulled up, a list that
// fills live, newest first, with filters for task, actor and kind (several
// values each, an OR — GET /api/events's own comma convention), a text
// search in the summaries, and a pause that holds the view while events
// keep arriving. The decision behind every field this file reads —
// notify, output, the summary itself — is made once, on the server
// (internal/dashboard/views.go); this file only draws it.

// EVENT_KINDS is the fixed vocabulary of event types the kind filter offers:
// a static list, not a rule — the same reasoning SESSION_LABEL above
// already uses for a fixed, small set of engine-defined names.
const EVENT_KINDS = [
  "project.created", "task.created", "task.moved", "task.noted", "task.asked",
  "task.answered", "task.edited", "task.assumed", "task.assumption-acked",
  "task.assumption-rejected", "task.assumption-withdrawn", "approval.given", "check.ran", "action.ran", "task.linked",
  "session.spawned", "session.started", "session.waiting", "session.stopped",
  "session.ended", "session.closed", "session.unwatched", "session.prompt-acked",
];

const EVENTS_PAGE_SIZE = 50;
// EVENTS_MEMORY_CAP bounds eventPanel.events for a dashboard left open for
// a long time: a live event past this count drops the oldest one already
// held, rather than growing the list forever.
const EVENTS_MEMORY_CAP = 2000;
// EVENTS_SENTINEL is larger than any real sequence number: "before" it means
// "the newest events there are," for the panel's own first load.
const EVENTS_SENTINEL = Number.MAX_SAFE_INTEGER;

const eventPanel = {
  open: false,
  paused: false,
  pendingCount: 0,
  loadingMore: false,
  events: [], // newest first
  oldestLoaded: null,
  hasMore: true,
  latest: null, // the very latest event, regardless of the filters below
  filters: { task: [], actor: [], kind: [] },
  search: "",
};

function eventActorOptions() {
  const set = new Set(["human", "coordinator", "system"]);
  for (const a of (state.project && state.project.agents) || []) set.add(a.name);
  return [...set].sort();
}

function eventsQueryURL(extra) {
  const params = new URLSearchParams();
  if (eventPanel.filters.task.length) params.set("task", eventPanel.filters.task.join(","));
  if (eventPanel.filters.actor.length) params.set("actor", eventPanel.filters.actor.join(","));
  if (eventPanel.filters.kind.length) params.set("type", eventPanel.filters.kind.join(","));
  if (eventPanel.search.trim()) params.set("q", eventPanel.search.trim());
  for (const [k, v] of Object.entries(extra)) params.set(k, String(v));
  return `/api/events?${params.toString()}`;
}

// matchesEventFilters also applies the filter bar's own selection
// (state.filter), on top of the panel's task/actor/kind/search
// filters: an event whose own task does not match it is filtered out, the
// same as a hidden chip; an event with no task (a project-scope one)
// always passes this part, since it names no task to check. There is no
// server-side filter query, so [reloadEvents] and [loadOlderEvents] run
// this over what the server already sent, in addition to the live stream
// ([onStreamEvent]).
function matchesEventFilters(ev) {
  const f = eventPanel.filters;
  if (f.task.length && !f.task.includes(ev.task)) return false;
  if (f.actor.length && !f.actor.includes(ev.actor)) return false;
  if (f.kind.length && !f.kind.includes(ev.type)) return false;
  if (state.filter.size && ev.task) {
    const t = state.tasksById.get(ev.task);
    if (!t || !taskPassesFilter(t)) return false;
  }
  const search = eventPanel.search.trim().toLowerCase();
  if (search && !(ev.summary || "").toLowerCase().includes(search)) return false;
  return true;
}

// reloadEvents replaces the displayed list with the newest page that
// matches the current filters: the panel's first load, and every filter or
// search change after that.
async function reloadEvents() {
  const rows = await fetchJSON(eventsQueryURL({ before: EVENTS_SENTINEL, limit: EVENTS_PAGE_SIZE }));
  eventPanel.events = rows.filter(matchesEventFilters).reverse();
  eventPanel.oldestLoaded = rows.length ? rows[0].sequence : null;
  eventPanel.hasMore = rows.length === EVENTS_PAGE_SIZE;
  if (eventPanel.events.length) eventPanel.latest = eventPanel.events[0];
  renderEventBar();
  renderEventList();
}

// loadOlderEvents is "it loads older events on scroll": the events
// immediately before what is already loaded, appended without disturbing
// the rows already on screen or the human's own scroll position.
async function loadOlderEvents() {
  if (!eventPanel.hasMore || eventPanel.oldestLoaded == null || eventPanel.loadingMore) return;
  eventPanel.loadingMore = true;
  updateEventListFooter();
  try {
    const rows = await fetchJSON(eventsQueryURL({ before: eventPanel.oldestLoaded, limit: EVENTS_PAGE_SIZE }));
    const older = rows.filter(matchesEventFilters).reverse();
    eventPanel.events = eventPanel.events.concat(older);
    eventPanel.oldestLoaded = rows.length ? rows[0].sequence : eventPanel.oldestLoaded;
    eventPanel.hasMore = rows.length === EVENTS_PAGE_SIZE;
    appendEventRows(older);
  } catch (err) {
    console.error("acs dashboard: could not load older events", err);
  } finally {
    eventPanel.loadingMore = false;
    updateEventListFooter();
  }
}

// onStreamEvent is every SSE frame, parsed: it always updates the
// collapsed bar's own "latest event" line and runs the notify decision
// (maybeNotify), whether or not the panel is open. While paused, it only
// counts; unpaused and open, a matching event is prepended live, with no
// full list rebuild — the same reasoning [loadOlderEvents] appends rather
// than reloads.
function onStreamEvent(ev) {
  eventPanel.latest = ev;
  maybeNotify(ev);
  if (eventPanel.paused) {
    eventPanel.pendingCount++;
    renderEventBar();
    return;
  }
  renderEventBar();
  if (!matchesEventFilters(ev)) return;
  eventPanel.events.unshift(ev);
  if (eventPanel.events.length > EVENTS_MEMORY_CAP) {
    eventPanel.events.length = EVENTS_MEMORY_CAP;
    eventPanel.hasMore = true; // there is more than what is kept in memory now
  }
  if (eventPanel.open) {
    const list = document.getElementById("event-list");
    if (list) list.prepend(renderEventRow(ev));
  }
}

function formatEventTime(iso) {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

// renderEventRow builds one row of the event list: time, kind, summary, and
// — for a check.ran event, or a failed action.ran event, both of which
// carry an output tail the summary never does in full — an expandable
// output block. Clicking the row selects its own task, unless the click
// came from inside the expand control.
function renderEventRow(ev) {
  const li = document.createElement("li");
  li.className = "event-row";
  li.dataset.sequence = String(ev.sequence);
  li.appendChild(textEl("span", formatEventTime(ev.time), "event-row-time"));
  li.appendChild(textEl("span", ev.type, "event-row-kind"));

  if (ev.output) {
    const details = document.createElement("details");
    details.className = "event-row-summary";
    details.appendChild(htmlEl("summary", ev.summary_html));
    const pre = document.createElement("pre");
    pre.className = "event-row-output";
    pre.textContent = ev.output;
    details.appendChild(pre);
    li.appendChild(details);
  } else if (ev.type === "check.ran" || ev.type === "action.ran") {
    const details = document.createElement("details");
    details.className = "event-row-summary";
    details.appendChild(htmlEl("summary", ev.summary_html));
    li.appendChild(details);
  } else {
    li.appendChild(htmlEl("span", ev.summary_html, "event-row-summary"));
    appendBlock(li, ev.block_html);
  }

  if (ev.task) {
    li.addEventListener("click", (e) => {
      if (e.target.closest("details")) return; // let the expand control toggle on its own
      if (e.target.closest(".task-link")) return; // let its own href select its own task instead
      focusTask(ev.task);
    });
  } else {
    li.classList.add("event-row-no-task");
  }
  return li;
}

function appendEventRows(rows) {
  const list = document.getElementById("event-list");
  if (!list) return;
  const footer = list.querySelector(".event-list-load-more");
  if (footer) footer.remove();
  for (const ev of rows) list.appendChild(renderEventRow(ev));
  updateEventListFooter();
}

function updateEventListFooter() {
  const list = document.getElementById("event-list");
  if (!list) return;
  let footer = list.querySelector(".event-list-load-more");
  if (eventPanel.hasMore) {
    if (!footer) {
      footer = document.createElement("li");
      footer.className = "event-list-load-more";
      list.appendChild(footer);
    }
    footer.textContent = eventPanel.loadingMore ? "loading…" : "scroll for more";
  } else if (footer) {
    footer.remove();
  }
}

function renderEventList() {
  const list = document.getElementById("event-list");
  if (!list) return;
  list.innerHTML = "";
  if (!eventPanel.events.length) {
    list.appendChild(textEl("li", "no events match.", "event-list-empty"));
    return;
  }
  for (const ev of eventPanel.events) list.appendChild(renderEventRow(ev));
  updateEventListFooter();
}

function renderEventBar() {
  const latest = document.getElementById("event-bar-latest");
  if (latest) {
    if (eventPanel.latest) {
      latest.innerHTML = eventPanel.latest.summary_html || "";
    } else {
      latest.textContent = "no events yet";
    }
  }
  const bar = document.getElementById("event-bar");
  if (bar) bar.setAttribute("aria-expanded", String(eventPanel.open));

  let pending = document.getElementById("event-bar-pending");
  if (eventPanel.paused && eventPanel.pendingCount > 0) {
    if (!pending && bar) {
      pending = document.createElement("span");
      pending.id = "event-bar-pending";
      pending.className = "event-bar-pending";
      bar.appendChild(pending);
    }
    if (pending) pending.textContent = `+${eventPanel.pendingCount} new`;
  } else if (pending) {
    pending.remove();
  }
}

// populateMultiSelect rebuilds select's own <option>s only when the option
// set itself changed, so choosing a value does not fight the browser's own
// scroll position inside an open multi-select.
function populateMultiSelect(select, options, selectedValues) {
  const selectedSet = new Set(selectedValues);
  const current = Array.from(select.options).map((o) => o.value);
  const same = current.length === options.length && current.every((v, i) => v === options[i].value);
  if (!same) {
    select.innerHTML = "";
    for (const opt of options) {
      const o = document.createElement("option");
      o.value = opt.value;
      o.textContent = opt.label;
      select.appendChild(o);
    }
  }
  for (const o of select.options) o.selected = selectedSet.has(o.value);
}

function getSelectedValues(select) {
  return Array.from(select.selectedOptions).map((o) => o.value);
}

// renderEventFilters refreshes the three filter selects' own options from
// what is already loaded — the project's own tasks and agent types, plus
// the fixed EVENT_KINDS vocabulary — never a request of its own.
function renderEventFilters() {
  const taskSelect = document.getElementById("event-filter-task");
  const actorSelect = document.getElementById("event-filter-actor");
  const kindSelect = document.getElementById("event-filter-kind");
  if (!taskSelect || !actorSelect || !kindSelect) return;
  populateMultiSelect(
    taskSelect,
    (state.tasks || []).map((t) => ({ value: t.id, label: `${t.id} — ${t.title}` })),
    eventPanel.filters.task
  );
  populateMultiSelect(
    actorSelect,
    eventActorOptions().map((a) => ({ value: a, label: a })),
    eventPanel.filters.actor
  );
  populateMultiSelect(
    kindSelect,
    EVENT_KINDS.map((k) => ({ value: k, label: k })),
    eventPanel.filters.kind
  );
}

function toggleEventPanel() {
  eventPanel.open = !eventPanel.open;
  const panel = document.getElementById("event-panel");
  if (panel) panel.hidden = !eventPanel.open;
  renderEventBar();
  if (eventPanel.open) {
    renderEventList();
  }
}

function wireEventPanel() {
  const bar = document.getElementById("event-bar");
  if (bar) bar.addEventListener("click", toggleEventPanel);

  const onFilterChange = (key) => (e) => {
    eventPanel.filters[key] = getSelectedValues(e.target);
    reloadEvents().catch((err) => console.error("acs dashboard: could not load events", err));
  };
  document.getElementById("event-filter-task")?.addEventListener("change", onFilterChange("task"));
  document.getElementById("event-filter-actor")?.addEventListener("change", onFilterChange("actor"));
  document.getElementById("event-filter-kind")?.addEventListener("change", onFilterChange("kind"));

  const search = document.getElementById("event-search");
  search?.addEventListener(
    "input",
    debounce((e) => {
      eventPanel.search = e.target.value;
      reloadEvents().catch((err) => console.error("acs dashboard: could not load events", err));
    }, 300)
  );

  document.getElementById("event-pause-toggle")?.addEventListener("change", (e) => {
    eventPanel.paused = e.target.checked;
    if (!eventPanel.paused) {
      eventPanel.pendingCount = 0;
      reloadEvents().catch((err) => console.error("acs dashboard: could not load events", err));
    }
    renderEventBar();
  });

  document.getElementById("event-filter-clear")?.addEventListener("click", () => {
    eventPanel.filters = { task: [], actor: [], kind: [] };
    eventPanel.search = "";
    if (search) search.value = "";
    renderEventFilters();
    reloadEvents().catch((err) => console.error("acs dashboard: could not load events", err));
  });

  document.getElementById("event-list")?.addEventListener("scroll", (e) => {
    const el = e.target;
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 40) loadOlderEvents();
  });
}

// --- live stream -----------------------------------------------------------

function setLiveState(s) {
  document.getElementById("live-status").dataset.state = s;
}

function connectStream() {
  const es = new EventSource("/api/stream");
  es.onopen = () => {
    setLiveState("live");
    // An event written between the last load and this connection sends the
    // page no frame, at the start and after a lost connection alike.
    loadAll().catch((err) => console.error("acs dashboard: refresh failed", err));
  };
  es.onerror = () => setLiveState("lost");
  for (const name of ["project", "refresh"]) {
    es.addEventListener(name, () => {
      loadAll().catch((err) => console.error("acs dashboard: refresh failed", err));
    });
  }
  es.onmessage = (msg) => {
    let ev = null;
    try {
      ev = JSON.parse(msg.data);
    } catch (err) {
      console.error("acs dashboard: could not parse a stream event", err);
    }
    if (ev) onStreamEvent(ev);
    loadAll().catch((err) => console.error("acs dashboard: refresh failed", err));
  };
}

// --- keyboard: arrow keys move the selection, Enter shows the task tab,
// Escape deselects -----------------------------------------------------

function orderedChipIds() {
  if (state.view === "dependencies" && state.depLayout) {
    const shown = new Set((state.depView?.nodes || []).map((n) => n.task.id));
    return readingOrder(state.depLayout.positions).filter((id) => shown.has(id));
  }
  return Array.from(document.querySelectorAll(".chip[data-chip-id]")).map((el) => el.dataset.chipId);
}

function moveSelectionBy(delta) {
  const ids = orderedChipIds();
  if (!ids.length) return;
  const idx = state.selectedId ? ids.indexOf(state.selectedId) : -1;
  const next = idx < 0 ? (delta > 0 ? 0 : ids.length - 1) : (idx + delta + ids.length) % ids.length;
  selectTask(ids[next], { toggle: false });
  chipElementById(ids[next])?.focus();
}

function wireKeyboard() {
  document.addEventListener("keydown", (e) => {
    const tag = document.activeElement && document.activeElement.tagName;
    if (tag === "TEXTAREA" || tag === "INPUT") {
      return; // never hijack typing in a note, answer or priority box, Escape included
    }
    switch (e.key) {
      case "ArrowRight":
      case "ArrowDown":
        e.preventDefault();
        moveSelectionBy(1);
        break;
      case "ArrowLeft":
      case "ArrowUp":
        e.preventDefault();
        moveSelectionBy(-1);
        break;
      case "Enter":
        if (state.selectedId) {
          e.preventDefault();
          showTab("task");
        }
        break;
      case "Escape":
        if (state.selectedId) {
          e.preventDefault();
          selectTask(null, { toggle: false });
        }
        break;
    }
  });
}

// --- wiring ----------------------------------------------------------------

function wireControls() {
  document.getElementById("all-deps-toggle").addEventListener("change", (e) => {
    state.allDeps = e.target.checked;
    drawDependencyOverlay();
  });
  document.querySelectorAll("#view-switch button[data-view]").forEach((btn) => {
    btn.addEventListener("click", () => setView(btn.dataset.view));
  });
  const finishedField = document.getElementById("finished-hops");
  finishedField.addEventListener("input", () => {
    const value = parseFinished(finishedField.value);
    if (value === null) return;
    setFinished(value);
  });
  finishedField.addEventListener("blur", renderFinishedField);
  finishedField.addEventListener("focus", () => {
    if (state.finished === FINISHED_ALL) finishedField.select();
  });
  document.getElementById("finished-none").addEventListener("click", () => setFinished(0));
  document.getElementById("finished-all").addEventListener("click", () => setFinished(FINISHED_ALL));
  document.getElementById("clear-selection").addEventListener("click", () => {
    selectTask(null, { toggle: false });
  });
  window.addEventListener("resize", debounce(() => {
    renderAllTransitionOverlays();
    drawDependencyOverlay();
    applyNeedsYouWidth();
  }, 150));
  window.addEventListener("hashchange", applyTaskHashSelection);
  wireKeyboard();
  setInterval(rewordSessionMarks, REWORD_INTERVAL_MS);

  document.getElementById("notify-toggle")?.addEventListener("click", () => {
    onNotifyToggleClick().catch((err) => console.error("acs dashboard: notification permission failed", err));
  });
  document.getElementById("label-filter-add-btn")?.addEventListener("click", () => setFilterOpen("__add__"));
  document.getElementById("label-filter-clear")?.addEventListener("click", clearFilter);
  wireFilterDismiss();
  wireEventPanel();
}

function debounce(fn, ms) {
  let t;
  return (...args) => {
    clearTimeout(t);
    t = setTimeout(() => fn(...args), ms);
  };
}

applyThemeOverride();
state.view = readViewChoice();
state.finished = readFinishedChoice();
state.groupBy = readGroupChoice();
if (state.groupBy.length) persistGroupChoice();
state.filter = readFilterFromURL();
wireControls();
renderNotifyToggle();
loadAll()
  .then(applyDeepLinkOverride)
  .then(applyTaskHashSelection)
  .then(connectStream)
  .then(reloadEvents)
  .then(applyEventDeepLinkOverride)
  .catch((err) => {
    console.error("acs dashboard: initial load failed", err);
    setLiveState("lost");
  });
