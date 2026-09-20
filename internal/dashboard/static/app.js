// acs dashboard: the picture (ACS-73). Plain ES module, no build step. This
// file draws only what the API already says: which layer and shelf a
// status sits in ([workflow].layers/.shelf), and which column a task's chip
// belongs under (task.column) — both computed on the server
// (internal/dashboard/layout.go and views.go), so nothing here decides a
// rule the API could decide instead.

const SVG_NS = "http://www.w3.org/2000/svg";

const state = {
  project: null,
  workflows: [],
  tasks: [],
  needsYou: null,
  tasksById: new Map(),
  selectedId: null,
  allDeps: false,
};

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

async function fetchJSON(url) {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${url}: ${res.status}`);
  return res.json();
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
  render();
}

// --- rendering ---------------------------------------------------------

function render() {
  const oldRects = captureChipRects();
  renderHeader();
  renderGraphs();
  applySelection();
  renderAllTransitionOverlays();
  drawDependencyOverlay();
  playFlip(oldRects);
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

  const unwatched = document.getElementById("unwatched");
  const list = state.needsYou.unwatched || [];
  if (list.length === 0) {
    unwatched.hidden = true;
  } else {
    unwatched.hidden = false;
    unwatched.textContent =
      "not watching, no wait armed: " +
      list.map((u) => `${u.agent} (since ${formatSince(u.since)})`).join(", ");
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

  chip.addEventListener("click", () => {
    state.selectedId = state.selectedId === task.id ? null : task.id;
    applySelection();
    drawDependencyOverlay();
    updateSelectionNote();
  });

  return chip;
}

function makeBadge(text, cls) {
  const span = document.createElement("span");
  span.className = `badge ${cls}`;
  span.textContent = text;
  return span;
}

// --- selection & dependency highlighting ---------------------------------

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

// --- wiring ----------------------------------------------------------------

function wireControls() {
  document.getElementById("all-deps-toggle").addEventListener("change", (e) => {
    state.allDeps = e.target.checked;
    drawDependencyOverlay();
  });
  document.getElementById("clear-selection").addEventListener("click", () => {
    state.selectedId = null;
    applySelection();
    drawDependencyOverlay();
    updateSelectionNote();
  });
  window.addEventListener("resize", debounce(() => {
    renderAllTransitionOverlays();
    drawDependencyOverlay();
  }, 150));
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
  .then(connectStream)
  .catch((err) => {
    console.error("acs dashboard: initial load failed", err);
    setLiveState("lost");
  });
