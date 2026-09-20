// acs dashboard: the picture (ACS-73) and acting on it (ACS-74). Plain ES
// module, no build step. This file draws only what the API already says —
// which layer and shelf a status sits in (workflow.layers/.shelf), which
// column a task's chip belongs under (task.column), whether a move needs a
// note before it is sent (workflow.transitions[].note_mandatory), a task's
// body as safe HTML (task.body_html/body_human_html) — all computed on the
// server (internal/dashboard/*.go), so nothing here decides a rule the API
// could decide instead. Every write goes through the same JSON endpoints a
// script could call; this file only builds the buttons.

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
  drawerOpen: false,
};

// ui holds transient, per-interaction state that a data refresh must not
// lose while it is in use: which move's note box or force confirmation is
// open, the text typed into it so far, and the refusal text of the last
// attempt, each keyed by [actionKey]. It is never sent anywhere itself.
const ui = {
  noteFor: null,
  noteText: "",
  forceFor: null,
  errorFor: null,
  errorText: "",
  standaloneNoteText: "",
  answerText: "",
  priorityDraft: null,

  // pendingFor is the actionKey of a move, an answer or a force whose
  // request is in flight, so a long move (one whose transition runs a
  // check) shows that it runs, not a button that looks like nothing is
  // happening.
  pendingFor: null,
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
// finishes (as if its chip had been clicked); drawer=1 also opens the
// drawer; open_move names a transition of the selected task whose note box
// to open (as if its "+ note" or "note…" control had been clicked). None of
// these ever sends a request on their own — only what a human's own later
// click sends does — so a link that carries them is never more than a deep
// link into a read state.
function applyDeepLinkOverride() {
  const q = new URLSearchParams(location.search);
  const select = q.get("select");
  if (!select || !state.tasksById.has(select)) return;
  selectTask(select, { toggle: false });
  if (q.get("open_move")) {
    ui.noteFor = actionKey(select, q.get("open_move"));
    ui.noteText = "";
  }
  if (q.get("drawer") === "1") {
    state.drawerOpen = true;
  }
  rerenderSelectionUI();
}

async function fetchJSON(url) {
  const res = await fetch(url);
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

async function loadAll() {
  const [project, workflows, tasks, needsYou] = await Promise.all([
    fetchJSON("/api/project"),
    fetchJSON("/api/workflows"),
    fetchJSON("/api/tasks"),
    fetchJSON("/api/needs-you"),
  ]);
  state.project = project;
  state.workflows = workflows;
  state.tasks = tasks;
  state.needsYou = needsYou;
  state.tasksById = new Map(tasks.map((t) => [t.id, t]));
  if (state.selectedId) {
    await refreshSelectedTask();
  }
  render();
}

// refreshSelectedTask reloads the full detail view of the selected task —
// its transitions, body and history — which `GET /api/tasks` never carries.
// A failure leaves the previous selectedTask in place rather than blanking
// the panel: a transient read error must not flash the buttons away.
async function refreshSelectedTask() {
  const id = state.selectedId;
  try {
    const detail = await fetchJSON(`/api/tasks/${encodeURIComponent(id)}`);
    if (state.selectedId === id) state.selectedTask = detail;
  } catch (err) {
    console.error("acs dashboard: failed to load task detail", err);
  }
}

// --- rendering ---------------------------------------------------------

function render() {
  const oldRects = captureChipRects();
  renderHeader();
  redrawGraphArea();
  renderNeedsYou();
  renderDrawer();
  playFlip(oldRects);
}

// redrawGraphArea rebuilds the graphs (which includes the selected chip's
// own action panel — see [renderStatusBox]) and everything positioned
// relative to them: the selection classes, the transition arrows and the
// dependency overlay. Every change that can move or resize a chip — new
// data, or opening a note box that adds a line to its status box — goes
// through this, not through patching the DOM by hand.
function redrawGraphArea() {
  renderGraphs();
  applySelection();
  renderAllTransitionOverlays();
  drawDependencyOverlay();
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
  document.getElementById("project-name").textContent = state.project.name;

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

  renderLegend();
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
  root.innerHTML = "";
  const ordered = orderedWorkflows();
  ordered.forEach((wf, i) => {
    root.appendChild(renderGraph(wf, i > 0));
  });
}

function renderGraph(wf, compact) {
  const statusByName = new Map(wf.statuses.map((s) => [s.name, s]));
  const tasksByColumn = new Map();
  for (const t of state.tasks) {
    if (t.workflow !== wf.name) continue;
    const bucket = tasksByColumn.get(t.column) || [];
    bucket.push(t);
    tasksByColumn.set(t.column, bucket);
  }

  const section = document.createElement("section");
  section.className = "graph" + (compact ? " compact" : "");
  section.dataset.workflow = wf.name;

  // The transitions overlay is the graph's first child, so it paints behind
  // every status box (an opaque surface): an edge only shows in the gaps
  // between boxes, never drawn over a chip's own text.
  const overlay = document.createElementNS(SVG_NS, "svg");
  overlay.setAttribute("class", "transitions-overlay");
  section.appendChild(overlay);

  const h2 = document.createElement("h2");
  h2.textContent = wf.name;
  section.appendChild(h2);

  const lanes = document.createElement("div");
  lanes.className = "lanes";
  for (const layer of wf.layers) {
    const layerEl = document.createElement("div");
    layerEl.className = "layer";
    for (const name of layer) {
      layerEl.appendChild(
        renderStatusBox(statusByName.get(name), tasksByColumn.get(name) || [], compact)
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
        renderStatusBox(statusByName.get(name), tasksByColumn.get(name) || [], compact)
      );
    }
    shelfRow.appendChild(items);
    section.appendChild(shelfRow);
  }

  return section;
}

function renderStatusBox(status, tasks, compact) {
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
    box.appendChild(renderCollapsedStatus(tasks));
  } else {
    const chips = document.createElement("div");
    chips.className = "chips";
    for (const t of tasks) {
      chips.appendChild(renderChip(t, status, compact));
      if (t.id === state.selectedId) {
        chips.appendChild(renderChipActions(t));
      }
    }
    box.appendChild(chips);
  }
  return box;
}

function renderCollapsedStatus(tasks) {
  const details = document.createElement("details");
  details.className = "collapsed-status";
  const summary = document.createElement("summary");
  summary.textContent = `${tasks.length}`;
  details.appendChild(summary);
  const list = document.createElement("ul");
  list.className = "collapsed-list";
  for (const t of tasks) {
    const li = document.createElement("li");
    li.textContent = `${t.id} \u2014 ${t.title}`;
    list.appendChild(li);
  }
  details.appendChild(list);
  return details;
}

function renderChip(task, status, compact) {
  const chip = document.createElement("button");
  chip.type = "button";
  chip.className = "chip";
  chip.dataset.chipId = task.id;
  chip.setAttribute("aria-pressed", String(task.id === state.selectedId));

  const id = document.createElement("span");
  id.className = "chip-id";
  id.textContent = task.id;
  chip.appendChild(id);

  if (!compact) {
    const title = document.createElement("span");
    title.className = "chip-title";
    title.textContent = task.title;
    title.title = task.title;
    chip.appendChild(title);
  }

  const badges = document.createElement("span");
  badges.className = "chip-badges";

  if (task.priority != null) {
    badges.appendChild(makeBadge(`P${task.priority}`, "priority"));
  }
  badges.appendChild(makeBadge(task.type, "type"));
  for (const s of task.sessions || []) {
    badges.appendChild(makeBadge(SESSION_LABEL[s.state] || s.state, `session-${s.state}`));
  }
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
      task.open_question ||
      (task.waits_for && task.waits_for.length
        ? `waits for ${task.waits_for.join(", ")}`
        : "waiting");
    badges.appendChild(b);
  }
  chip.appendChild(badges);

  chip.addEventListener("click", () => selectTask(task.id));

  return chip;
}

function makeBadge(text, cls) {
  const span = document.createElement("span");
  span.className = `badge ${cls}`;
  span.textContent = text;
  return span;
}

// --- selection, keyboard nav & the drawer ---------------------------------

// selectTask sets the selection to id, or clears it if id is already
// selected and toggle is true (a chip click toggles; keyboard navigation
// does not). It resets any open note or force box: it belongs to the move
// of the task that was selected before.
function selectTask(id, { toggle = true } = {}) {
  const next = toggle && state.selectedId === id ? null : id;
  state.selectedId = next;
  state.selectedTask = null;
  resetActionUI();
  redrawGraphArea();
  renderDrawer();
  if (!next) return;
  refreshSelectedTask().then(() => {
    if (state.selectedId !== next) return; // selection moved on while this was in flight
    redrawGraphArea();
    renderDrawer();
  });
}

function resetActionUI() {
  ui.noteFor = null;
  ui.noteText = "";
  ui.forceFor = null;
  ui.errorFor = null;
  ui.errorText = "";
}

function actionKey(taskID, transitionName) {
  return `${taskID}:${transitionName}`;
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
  const chips = document.querySelectorAll(".chip[data-chip-id]");
  if (!state.selectedId) {
    chips.forEach((el) => el.classList.remove("selected", "related", "dimmed"));
    return;
  }
  const task = state.tasksById.get(state.selectedId);
  const related = new Set([state.selectedId]);
  if (task) {
    for (const id of blockerIdsOf(task)) related.add(id);
    for (const id of task.blocks || []) related.add(id);
  }
  chips.forEach((el) => {
    const id = el.dataset.chipId;
    el.classList.toggle("selected", id === state.selectedId);
    el.classList.toggle("related", related.has(id) && id !== state.selectedId);
    el.classList.toggle("dimmed", !related.has(id));
    el.setAttribute("aria-pressed", String(id === state.selectedId));
  });
}

// blockerIdsOf returns every task id that task waits on: its declared
// blocked_by, plus waits_for — which also carries the one task a task in a
// [profile.InterruptTask] interrupt waits on (task.column !== task.status),
// a relationship blocked_by alone does not show.
function blockerIdsOf(task) {
  return new Set([...(task.blocked_by || []), ...(task.waits_for || [])]);
}

function chipElementById(id) {
  return document.querySelector(`.chip[data-chip-id="${cssAttrEscape(id)}"]`);
}

function cssAttrEscape(value) {
  return window.CSS && CSS.escape ? CSS.escape(value) : value.replace(/["\\]/g, "\\$&");
}

function drawDependencyOverlay() {
  const svg = document.getElementById("dependency-overlay");
  svg.innerHTML = "";
  let pairs = [];
  if (state.allDeps) {
    for (const t of state.tasks) {
      for (const b of blockerIdsOf(t)) pairs.push([b, t.id]);
    }
  } else if (state.selectedId) {
    const t = state.tasksById.get(state.selectedId);
    if (t) {
      for (const b of blockerIdsOf(t)) pairs.push([b, t.id]);
      for (const bl of t.blocks || []) pairs.push([t.id, bl]);
    }
  }
  if (pairs.length === 0) return;

  for (const [fromId, toId] of pairs) {
    const a = chipElementById(fromId);
    const b = chipElementById(toId);
    if (!a || !b) continue;
    const ra = a.getBoundingClientRect();
    const rb = b.getBoundingClientRect();
    const x1 = ra.right, y1 = ra.top + ra.height / 2;
    const x2 = rb.left, y2 = rb.top + rb.height / 2;
    const mx = (x1 + x2) / 2;
    const path = document.createElementNS(SVG_NS, "path");
    path.setAttribute("class", toId === state.selectedId || state.allDeps ? "blocks" : "");
    path.setAttribute("d", `M${x1},${y1} C${mx},${y1} ${mx},${y2} ${x2},${y2}`);
    path.setAttribute("marker-end", "url(#dep-arrow)");
    svg.appendChild(path);
  }
}

// --- workflow transition arrows ------------------------------------------

function ensureMarkers() {
  const svg = document.getElementById("dependency-overlay");
  const defs = document.createElementNS(SVG_NS, "defs");
  defs.innerHTML = `
    <marker id="dep-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
      <path d="M0,0 L10,5 L0,10 z" fill="var(--accent)"></path>
    </marker>
    <marker id="edge-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
      <path d="M0,0 L10,5 L0,10 z" fill="var(--border-strong)"></path>
    </marker>
  `;
  svg.appendChild(defs);
}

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

// renderChipActions builds the button strip that appears beside the
// selected chip, right in the graph (ACS-74's acceptance criterion 1): one
// button per transition open from the task's status, in workflow order,
// each named by its transition. It has no force control — that is in the
// drawer only.
function renderChipActions(task) {
  const panel = document.createElement("div");
  panel.className = "chip-actions";
  if (!state.selectedTask || state.selectedTask.id !== task.id) {
    panel.appendChild(textEl("span", "loading\u2026", "chip-actions-loading"));
    return panel;
  }
  panel.appendChild(renderMoveList(state.selectedTask, { allowForce: false }));
  const openBtn = document.createElement("button");
  openBtn.type = "button";
  openBtn.className = "open-drawer-btn";
  openBtn.textContent = "open \u2192";
  openBtn.addEventListener("click", openDrawer);
  panel.appendChild(openBtn);
  return panel;
}

function textEl(tag, text, cls) {
  const el = document.createElement(tag);
  if (cls) el.className = cls;
  el.textContent = text;
  return el;
}

// renderMoveList builds one row per move a human can make from task's
// status: a button, named by the transition, disabled with its reason when
// the engine refuses it now; a triggered transition instead shows "happens
// by itself"; the answer option (a task in a decision interrupt) gets its
// own text box. allowForce adds the drawer-only force control to each row.
function renderMoveList(task, opts) {
  const wrap = document.createElement("div");
  wrap.className = "move-list";
  for (const tr of task.transitions || []) {
    if (tr.verb === "ask" || tr.verb === "ask --blocked-by") continue; // not a human action from the dashboard
    if (tr.verb === "answer") {
      wrap.appendChild(renderAnswerRow(task));
      continue;
    }
    if (tr.on) {
      wrap.appendChild(textEl("div", `${tr.name || tr.to}: happens by itself: ${tr.on}`, "move-triggered"));
      continue;
    }
    wrap.appendChild(renderMoveRow(task, tr, opts));
  }
  if (!wrap.childElementCount) {
    wrap.appendChild(textEl("div", "no move is open from this status.", "move-empty"));
  }
  return wrap;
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
      ui.noteText = "";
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
    ui.noteText = ui.noteText || "";
    rerenderSelectionUI();
    return;
  }
  const note = ui.noteFor === key ? ui.noteText : "";
  sendMove(task.id, key, tr.to, note, false);
}

function renderNoteBox(task, tr, key, mandatory) {
  const box = document.createElement("div");
  box.className = "note-box";
  const textarea = document.createElement("textarea");
  textarea.value = ui.noteText;
  textarea.rows = 2;
  textarea.placeholder = mandatory ? "say what to change (required)" : "an optional note";
  textarea.addEventListener("input", (e) => {
    ui.noteText = e.target.value;
    sendBtn.disabled = mandatory && !ui.noteText.trim();
  });
  box.appendChild(textarea);

  const actions = document.createElement("div");
  actions.className = "note-box-actions";
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "send";
  sendBtn.disabled = mandatory && !ui.noteText.trim();
  sendBtn.addEventListener("click", () => sendMove(task.id, key, tr.to, ui.noteText, false));
  markPending(sendBtn, key);
  actions.appendChild(sendBtn);

  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", () => {
    ui.noteFor = null;
    ui.noteText = "";
    rerenderSelectionUI();
  });
  actions.appendChild(cancelBtn);
  box.appendChild(actions);
  return box;
}

// renderForceToggle is the drawer-only "force" control beside a move
// button: it opens a confirmation that repeats what force skips, by name,
// before it sends {force: true}.
function renderForceToggle(key) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "force-toggle";
  btn.textContent = "force\u2026";
  btn.title = "skip the validators and actions of this move";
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
  const actions = (meta && meta.actions) || [];
  const skipped = [];
  if (validators.length) skipped.push(`validators: ${validators.join(", ")}`);
  if (actions.length) skipped.push(`actions: ${actions.join(", ")}`);
  box.appendChild(
    textEl(
      "p",
      skipped.length
        ? `Force skips: ${skipped.join("; ")}.`
        : "Force skips nothing declared on this move, but still records it as forced.",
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
    const note = ui.noteFor === key ? ui.noteText : "";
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
  const key = actionKey(task.id, "answer");
  row.appendChild(textEl("div", "answer:", "move-label"));
  const textarea = document.createElement("textarea");
  textarea.rows = 2;
  textarea.placeholder = "your answer (required)";
  textarea.value = ui.answerText;
  textarea.addEventListener("input", (e) => {
    ui.answerText = e.target.value;
    sendBtn.disabled = !ui.answerText.trim();
  });
  row.appendChild(textarea);
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.className = "move-btn";
  sendBtn.textContent = "send answer";
  sendBtn.disabled = !ui.answerText.trim();
  sendBtn.addEventListener("click", () => sendAnswer(task.id, key, ui.answerText));
  row.appendChild(sendBtn);
  if (ui.errorFor === key) row.appendChild(textEl("div", ui.errorText, "move-error"));
  return row;
}

// rerenderSelectionUI redraws the graph area, the drawer and the Needs you
// column from the current state, with no data refetch: for a UI-only
// change, such as opening a note box, a force confirmation or a move going
// pending, that never touches the server until its own button is pressed.
// A task's move buttons can appear in more than one of these places at
// once, so a key in ui (noteFor, errorFor, pendingFor) is redrawn in all of
// them together, not just the one the click came from.
function rerenderSelectionUI() {
  redrawGraphArea();
  renderDrawer();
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
  ui.noteFor = null;
  ui.noteText = "";
  ui.forceFor = null;
  ui.errorFor = null;
  await loadAll();
}

async function sendAnswer(taskID, key, text) {
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/answer`, { text });
  if (!ok) {
    ui.errorFor = key;
    ui.errorText = body.error || "the answer was refused.";
    rerenderSelectionUI();
    return;
  }
  ui.answerText = "";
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

async function sendNote(taskID, text) {
  const { ok, body } = await postJSON(`/api/tasks/${encodeURIComponent(taskID)}/note`, { text });
  if (!ok) {
    console.error("acs dashboard: note refused", body.error);
    return;
  }
  ui.standaloneNoteText = "";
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

// --- the drawer -------------------------------------------------------

function openDrawer() {
  if (!state.selectedId) return;
  state.drawerOpen = true;
  document.getElementById("drawer").hidden = false;
  document.getElementById("drawer-backdrop").hidden = false;
  renderDrawer();
}

function closeDrawer() {
  state.drawerOpen = false;
  document.getElementById("drawer").hidden = true;
  document.getElementById("drawer-backdrop").hidden = true;
}

function renderDrawer() {
  const drawerEl = document.getElementById("drawer");
  const backdropEl = document.getElementById("drawer-backdrop");
  drawerEl.hidden = !state.drawerOpen;
  backdropEl.hidden = !state.drawerOpen;
  if (!state.drawerOpen) return;

  const content = document.getElementById("drawer-content");
  content.innerHTML = "";
  const task = state.selectedTask;

  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "drawer-close";
  closeBtn.setAttribute("aria-label", "close");
  closeBtn.textContent = "\u00d7";
  closeBtn.addEventListener("click", closeDrawer);
  content.appendChild(closeBtn);

  if (!task) {
    content.appendChild(textEl("p", "loading\u2026", "drawer-loading"));
    return;
  }

  const head = document.createElement("div");
  head.className = "drawer-head";
  head.appendChild(textEl("h2", `${task.id} \u2014 ${task.title}`, "drawer-title"));
  head.appendChild(
    textEl(
      "div",
      `${task.status} \u00b7 ${task.type}${task.owner ? " \u00b7 owner: " + task.owner : ""} \u00b7 since ${formatSince(task.since)}`,
      "drawer-meta"
    )
  );
  content.appendChild(head);

  if (task.body_human_html) {
    const box = document.createElement("div");
    box.className = "drawer-body-human";
    box.innerHTML = task.body_human_html;
    content.appendChild(box);
  }
  if (task.body_html) {
    const box = document.createElement("div");
    box.className = "drawer-body";
    box.innerHTML = task.body_html;
    content.appendChild(box);
  }

  if (task.links && Object.keys(task.links).length) {
    content.appendChild(renderDrawerLinks(task.links));
  }

  const rel = renderDrawerRelations(task);
  if (rel) content.appendChild(rel);

  if (task.sessions && task.sessions.length) {
    content.appendChild(renderDrawerSessions(task.sessions));
  }

  content.appendChild(textEl("h3", "Actions", "drawer-section-heading"));
  content.appendChild(renderMoveList(task, { allowForce: true }));

  content.appendChild(renderDrawerAssumptions(task));
  content.appendChild(renderDrawerPriority(task));
  content.appendChild(renderDrawerNote(task));
  content.appendChild(renderDrawerHistory(task.history || []));
}

function renderDrawerLinks(links) {
  const box = document.createElement("div");
  box.className = "drawer-links";
  for (const [kind, url] of Object.entries(links)) {
    const a = document.createElement("a");
    a.href = url;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.textContent = `${kind}: ${url}`;
    box.appendChild(a);
    box.appendChild(document.createElement("br"));
  }
  return box;
}

function renderDrawerRelations(task) {
  const blockedBy = task.blocked_by || [];
  const blocks = task.blocks || [];
  if (!blockedBy.length && !blocks.length) return null;
  const box = document.createElement("div");
  box.className = "drawer-relations";
  if (blockedBy.length) box.appendChild(relationRow("blocked by", blockedBy));
  if (blocks.length) box.appendChild(relationRow("blocks", blocks));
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

function renderDrawerSessions(sessions) {
  const box = document.createElement("div");
  box.className = "drawer-sessions";
  box.appendChild(textEl("h3", "Sessions", "drawer-section-heading"));
  for (const s of sessions) {
    const row = document.createElement("div");
    row.className = "session-row";
    let text = `${s.agent}: ${SESSION_LABEL[s.state] || s.state}`;
    if (s.message) text += ` \u2014 ${s.message}`;
    row.textContent = text;
    box.appendChild(row);
  }
  return box;
}

function renderDrawerAssumptions(task) {
  const box = document.createElement("div");
  box.className = "drawer-assumptions";
  const open = (state.needsYou && state.needsYou.assumptions) || [];
  const mine = open.filter((a) => a.id === task.id);
  if (!mine.length) return box;
  box.appendChild(textEl("h3", "Open assumptions", "drawer-section-heading"));
  for (const a of mine) {
    const row = document.createElement("div");
    row.className = "assumption-row";
    row.appendChild(textEl("span", `#${a.sequence} ${a.actor}: ${a.text}`, "assumption-text"));
    const ackBtn = document.createElement("button");
    ackBtn.type = "button";
    ackBtn.textContent = "acknowledge";
    ackBtn.addEventListener("click", () => sendAck(task.id, [a.sequence]));
    row.appendChild(ackBtn);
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

function renderDrawerPriority(task) {
  const box = document.createElement("div");
  box.className = "drawer-priority";
  box.appendChild(textEl("h3", "Priority", "drawer-section-heading"));
  const input = document.createElement("input");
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

function renderDrawerNote(task) {
  const box = document.createElement("div");
  box.className = "drawer-note";
  box.appendChild(textEl("h3", "Notes", "drawer-section-heading"));
  if (task.last_note) {
    box.appendChild(textEl("div", `last: ${task.last_note}`, "drawer-last-note"));
  }
  const textarea = document.createElement("textarea");
  textarea.rows = 2;
  textarea.placeholder = "add a note";
  textarea.value = ui.standaloneNoteText;
  textarea.addEventListener("input", (e) => {
    ui.standaloneNoteText = e.target.value;
  });
  box.appendChild(textarea);
  const addBtn = document.createElement("button");
  addBtn.type = "button";
  addBtn.textContent = "add note";
  addBtn.addEventListener("click", () => {
    if (!ui.standaloneNoteText.trim()) return;
    sendNote(task.id, ui.standaloneNoteText);
  });
  box.appendChild(addBtn);
  return box;
}

function renderDrawerHistory(history) {
  const box = document.createElement("div");
  box.className = "drawer-history";
  box.appendChild(textEl("h3", "History", "drawer-section-heading"));
  const list = document.createElement("ul");
  list.className = "history-list";
  for (const e of [...history].reverse()) {
    const li = document.createElement("li");
    li.className = "history-entry";
    if (e.output) {
      const details = document.createElement("details");
      const summary = document.createElement("summary");
      summary.textContent = `#${e.sequence} ${e.summary}`;
      details.appendChild(summary);
      const pre = document.createElement("pre");
      pre.className = "history-output";
      pre.textContent = e.output;
      details.appendChild(pre);
      li.appendChild(details);
    } else if (e.type === "check.ran" || e.type === "action.ran") {
      const details = document.createElement("details");
      const summary = document.createElement("summary");
      summary.textContent = `#${e.sequence} ${e.summary}`;
      details.appendChild(summary);
      li.appendChild(details);
    } else {
      li.textContent = `#${e.sequence} ${e.summary}`;
    }
    list.appendChild(li);
  }
  box.appendChild(list);
  return box;
}

// --- the Needs you column --------------------------------------------------

function renderNeedsYou() {
  const aside = document.getElementById("needs-you");
  aside.innerHTML = "";
  aside.appendChild(textEl("h2", "Needs you", "needs-you-heading"));
  const n = state.needsYou;
  if (!n) return;

  const hasAny =
    (n.waiting && n.waiting.length) ||
    (n.unwatched && n.unwatched.length) ||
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
      link.textContent = `${w.id} \u2014 ${w.title}`;
      link.addEventListener("click", () => focusTask(w.id));
      row.appendChild(link);
      row.appendChild(
        textEl("div", `${w.agent} waits in its own window, since ${formatSince(w.since)} ago${w.message ? ": " + w.message : ""}`, "needs-item-detail")
      );
      section.appendChild(row);
    }
    aside.appendChild(section);
  }

  if (n.unwatched && n.unwatched.length) {
    const section = document.createElement("section");
    section.className = "needs-section";
    section.appendChild(textEl("h3", "Unwatched", "needs-section-heading"));
    for (const u of n.unwatched) {
      section.appendChild(
        textEl("div", `${u.agent}: no wait armed, since ${formatSince(u.since)} ago`, "needs-item")
      );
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
      link.textContent = taskID;
      link.addEventListener("click", () => focusTask(taskID));
      group.appendChild(link);
      for (const a of items) {
        const row = document.createElement("div");
        row.className = "assumption-row";
        row.appendChild(textEl("span", `#${a.sequence} ${a.actor}: ${a.text}`, "assumption-text"));
        const ackBtn = document.createElement("button");
        ackBtn.type = "button";
        ackBtn.textContent = "acknowledge";
        ackBtn.addEventListener("click", () => sendAck(taskID, [a.sequence]));
        row.appendChild(ackBtn);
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

// focusTask selects a task from the Needs you column and highlights its
// chip in the graph, per the acceptance criteria ("clicking an item
// highlights its chip in the graph"); it also opens the drawer, since a
// column item is rarely already visible without scrolling.
function focusTask(id) {
  selectTask(id, { toggle: false });
  const chip = chipElementById(id);
  if (chip) chip.scrollIntoView({ behavior: "smooth", block: "center" });
  openDrawer();
}

function renderQuestionItem(q) {
  const box = document.createElement("div");
  box.className = "needs-item question-item";
  const link = document.createElement("button");
  link.type = "button";
  link.className = "needs-task-link";
  link.textContent = q.id;
  link.addEventListener("click", () => focusTask(q.id));
  box.appendChild(link);
  box.appendChild(textEl("div", `${q.actor} asked: ${q.question}`, "needs-item-detail"));

  const key = actionKey(q.id, "answer");
  const textarea = document.createElement("textarea");
  textarea.rows = 2;
  textarea.placeholder = "your answer (required)";
  textarea.value = ui.answerText;
  textarea.addEventListener("input", (e) => {
    ui.answerText = e.target.value;
    sendBtn.disabled = !ui.answerText.trim();
  });
  box.appendChild(textarea);
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "answer";
  sendBtn.disabled = !ui.answerText.trim();
  sendBtn.addEventListener("click", () => sendAnswer(q.id, key, ui.answerText));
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
  link.textContent = `${t.id} \u2014 ${t.title}`;
  link.addEventListener("click", () => focusTask(t.id));
  box.appendChild(link);
  box.appendChild(textEl("div", `${t.status} \u00b7 since ${formatSince(t.since)} ago`, "needs-item-detail"));
  if (t.needs) box.appendChild(textEl("div", t.needs, "needs-item-needs"));
  if (t.excerpt) box.appendChild(textEl("blockquote", t.excerpt, "needs-item-excerpt"));

  for (const move of t.moves || []) {
    const row = document.createElement("div");
    row.className = "move-row";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "move-btn";
    btn.textContent = move.name || `move to ${move.to}`;
    const blocked = !!(move.blocked && move.blocked.length);
    btn.disabled = blocked;
    if (blocked) btn.title = move.blocked.join("; ");
    const meta = transitionMeta(t.workflow, move.name);
    const mandatory = !!(meta && meta.note_mandatory);
    const key = actionKey(t.id, move.name);
    btn.addEventListener("click", () => {
      if (mandatory) {
        ui.noteFor = key;
        ui.noteText = "";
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
    box.appendChild(row);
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
  textarea.value = ui.noteText;
  textarea.rows = 2;
  textarea.placeholder = mandatory ? "say what to change (required)" : "an optional note";
  textarea.addEventListener("input", (e) => {
    ui.noteText = e.target.value;
    sendBtn.disabled = mandatory && !ui.noteText.trim();
  });
  box.appendChild(textarea);

  const actions = document.createElement("div");
  actions.className = "note-box-actions";
  const sendBtn = document.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = "send";
  sendBtn.disabled = mandatory && !ui.noteText.trim();
  sendBtn.addEventListener("click", () => sendMove(taskID, key, to, ui.noteText, false));
  markPending(sendBtn, key);
  actions.appendChild(sendBtn);
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", () => {
    ui.noteFor = null;
    ui.noteText = "";
    onChange();
  });
  actions.appendChild(cancelBtn);
  box.appendChild(actions);
  return box;
}

// --- live stream -----------------------------------------------------------

function setLiveState(s) {
  document.getElementById("live-status").dataset.state = s;
}

function connectStream() {
  const es = new EventSource("/api/stream");
  es.onopen = () => setLiveState("live");
  es.onerror = () => setLiveState("lost");
  es.onmessage = () => {
    loadAll().catch((err) => console.error("acs dashboard: refresh failed", err));
  };
}

// --- keyboard: arrow keys move the selection, Enter opens the drawer,
// Escape closes it -----------------------------------------------------

function orderedChipIds() {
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
      if (e.key === "Escape" && state.drawerOpen) {
        e.preventDefault();
        closeDrawer();
      }
      return; // never hijack typing in a note, answer or priority box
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
          openDrawer();
        }
        break;
      case "Escape":
        if (state.drawerOpen) {
          e.preventDefault();
          closeDrawer();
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
  document.getElementById("clear-selection").addEventListener("click", () => {
    selectTask(null, { toggle: false });
  });
  document.getElementById("drawer-backdrop").addEventListener("click", closeDrawer);
  window.addEventListener("resize", debounce(() => {
    renderAllTransitionOverlays();
    drawDependencyOverlay();
  }, 150));
  wireKeyboard();
}

function debounce(fn, ms) {
  let t;
  return (...args) => {
    clearTimeout(t);
    t = setTimeout(() => fn(...args), ms);
  };
}

applyThemeOverride();
ensureMarkers();
wireControls();
loadAll()
  .then(applyDeepLinkOverride)
  .then(connectStream)
  .catch((err) => {
    console.error("acs dashboard: initial load failed", err);
    setLiveState("lost");
  });
