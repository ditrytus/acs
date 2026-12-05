// The detail of one task, beside the list: its head, the moves, the links and
// the tabs. The task's item in the answer of `GET /api/tasks` gives all but the
// text of the body, which the page reads for the open task when that item
// changes. The address names the open task and its tab.

import { h, render } from "preact";
import htm from "htm";
import { createAsked } from "./asked.js";
import { Cards } from "./cards.js";
import { FOLDER_WAYS, focusKey, focusWindow, folderKey, isWeb, linkKey, openBox, openFolder, openLink, say, taskPath, windows } from "./actions.js";
import { historyTab } from "./detail-history.js";
import { mapTab } from "./detail-map.js";
import { notesTab } from "./detail-notes.js";
import { holdPlace } from "./detail-place.js";
import { createMemory, readAddress, stepsOf, writeAddress } from "./detail-state.js";
import { taskTab } from "./detail-task.js";
import { Mark, signOf } from "./marks.js";
import { MARKS, formatAge, rowView } from "./row.js";
import { SendButton, TaskSign, sendingOf } from "./sending.js";
import { browserStorage } from "./store.js";

const html = htm.bind(h);

// The tabs of the bar. Each has a name for the address, a label and a View.
const TABS = [taskTab, notesTab, historyTab, mapTab];

// How long the page waits before it asks again for a task that it could not
// read, in milliseconds.
const RETRY = 5000;

const memory = createMemory(browserStorage);

function Owner({ task, now, lost }) {
  const { owner, session } = rowView(task, now, lost);
  if (!session) {
    if (task.category === "done") return html`<span class="quiet">finished</span>`;
    return task.owner === "human"
      ? html`<span class="sk-waiting">waits for you</span>`
      : html`<span class="quiet">${owner ? `${owner} has it · ` : ""}${lost ? MARKS.unknown.title : "no session"}</span>`;
  }
  return html`<${Mark} kind=${session.kind} label=${session.label} />
    <span class="sk-${session.kind}">${session.agent}</span>
    <span class="sline" title=${session.title || null}>${signOf(session)}</span>`;
}

function Head({ task, now, lost, close }) {
  return html`<div class="d-head">
    <div class="d-line">
      <span class="emo">${task.emoji}</span>
      <span class="task-id">${task.id}</span>
      <span class="quiet d-type" title=${`type ${task.type}, workflow ${task.workflow}`}>${task.type}</span>
      <span class="pill ${rowView(task, now).pill}">${task.status}</span>
      <span class="quiet d-since" title="How long the task has had this status">for <span class="age">${formatAge(now - Date.parse(task.since))}</span></span>
      <${TaskSign} id=${task.id} />
      <button type="button" class="xbtn" title="Close (esc)" aria-label="Close" onClick=${close}>✕</button>
    </div>
    <div class="d-line d-owner"><${Owner} task=${task} now=${now} lost=${lost} /></div>
    <h2>${task.title}</h2>
  </div>`;
}

const under = (e) => e.currentTarget.getBoundingClientRect();

function Moves({ task }) {
  const moves = task.moves || [];
  return html`<div class="d-moves">
    ${moves.map(
      (m) => html`<button key=${m.name} type="button" class="mv" data-act="move" data-move=${m.name} title=${`Move to ${m.to}; you can add a note`} onClick=${(e) => openBox(task, m, under(e))}>→ ${m.name}</button>`,
    )}
    ${moves.length ? null : html`<span class="quiet">No move is yours here.</span>`}
    <button key="note" type="button" class="mv ghost" data-act="note" title="Write a note on this task" onClick=${(e) => openBox(task, null, under(e))}>✎ note</button>
  </div>`;
}

function Link({ task, kind, url }) {
  if (!task.openable_links?.includes(kind) && isWeb(url)) {
    return html`<a class="nav" data-link=${kind} href=${url} title=${url} target="_blank" rel="noopener noreferrer">↗ ${kind}</a>`;
  }
  return html`<${SendButton} class="nav" data-link=${kind} title=${url} busy=${Boolean(sendingOf(linkKey(task.id, kind)))} action="open" disabled=${!task.openable_links?.includes(kind)} onClick=${() => openLink(task, kind)}>↗ ${kind}<//>`;
}

function Links({ task }) {
  return html`<div class="d-links">
    ${Object.entries(task.links || {}).map(([kind, url]) => html`<${Link} key=${`link:${kind}`} task=${task} kind=${kind} url=${url} />`)}
    ${task.workdir ? html`<span key="workdir" class="d-dir" title=${task.workdir}>▤ ${task.workdir}</span>` : null}
    ${task.workdir
      ? FOLDER_WAYS.map(
          ({ way, label }) =>
            html`<${SendButton} key=${`folder:${way}`} class="nav" data-folder=${way} title=${task.workdir} busy=${Boolean(sendingOf(folderKey(task.id, way)))} action="open" disabled=${!task.openable_workdir?.includes(way)} onClick=${() => openFolder(task, way)}>${label}<//>`,
        )
      : null}
    ${windows(task).map(
      (s) => html`<${SendButton} key=${`window:${s.ref}`} class="nav" data-window=${s.agent} title=${`Go to the ${s.agent} session's window`} busy=${Boolean(sendingOf(focusKey(task.id, s.agent)))} action="open" onClick=${() => focusWindow(task, s)}>⧉ ${s.agent}<//>`,
    )}
  </div>`;
}

// createDetail draws the detail into region. The returned show gives it the
// tasks of the list; loaded says that the list has arrived, so that a task
// that is not in it is not on the board, and lost that the board does not
// answer. When the list has an item of the open task that the detail has not
// read for, read reads the text of the task and what waits on it, with the
// signal that can stop the requests. again asks for a later call of read: after
// the human opened a task, and for a read that failed.
export function createDetail({ region, again }) {
  let { task: open, tab } = readAddress(location.hash);
  let tasks = [];
  let now = Date.now();
  let loaded = false;
  let lost = false;
  // The answer of the read of the open task, and the item of the list that it
  // was read for.
  let full = null;
  let readFor = null;
  let failed = false;
  let asked = 0;
  let head = null;
  // The sequence numbers of the notes of the open task that the human opened.
  let opened = new Set();

  const headSize = new ResizeObserver(() => region.style.setProperty("--d-head", `${head.offsetHeight}px`));

  const entry = () => tasks.find((t) => t.id === open);
  const needsYou = createAsked({ fetch: (path, options) => fetch(path, options), draw: () => draw(), again });

  async function readTask(task, signal) {
    const mine = ++asked;
    readFor = task;
    try {
      const res = await fetch(taskPath(task.id), { signal });
      if (!res.ok) throw new Error(`${taskPath(task.id)}: ${res.status}`);
      const answer = await res.json();
      if (mine !== asked) return;
      full = answer;
      failed = false;
      draw();
      region.dataset.sequence = res.headers.get("X-Acs-Sequence");
    } catch (err) {
      console.error("acs dashboard: could not load the task", err);
      if (mine === asked) {
        failed = true;
        draw();
      }
      setTimeout(() => {
        if (mine !== asked) return;
        readFor = null;
        again();
      }, RETRY);
    }
  }

  function draw() {
    const task = open ? entry() : null;
    if (open && !task && loaded) {
      say(`${open} is not on the board`);
      show("");
      return;
    }
    document.body.classList.toggle("detail-open", Boolean(task));
    if (!task) {
      render(null, region);
      return;
    }
    const current = TABS.find((t) => t.name === tab) || TABS[0];
    render(
      html`<div key=${task.id}>
        <${Head} task=${task} now=${now} lost=${lost} close=${() => show("")} />
        <${Moves} task=${task} />
        <${Links} task=${task} />
        <${Cards} task=${task} asked=${needsYou.of(task)} now=${now} lost=${lost} />
        <div class="d-tabs" role="tablist">
          ${TABS.map(
            (t) => html`<button key=${t.name} type="button" role="tab" aria-selected=${String(t === current)} onClick=${() => show(task.id, t.name)}>${t.label}</button>`,
          )}
        </div>
        <div class="d-body" role="tabpanel">
          <${current.View} task=${task} tasks=${tasks} walk=${walk} full=${full?.id === task.id ? full : null} failed=${failed} now=${now} lost=${lost} memory=${memory} opened=${opened} />
        </div>
      </div>`,
      region,
    );
    const drawn = region.querySelector(".d-head");
    if (drawn !== head) {
      headSize.disconnect();
      head = drawn;
      headSize.observe(head);
    }
  }

  // show opens the detail of the task id at the tab name, or with no id closes
  // the detail. The history gets an entry when a detail opens and no detail was
  // open, and for each step of a walk. It keeps that entry when the detail
  // otherwise changes to another task. A change that comes from the address
  // (Back, Forward, a typed address) writes nothing.
  function show(id, name = TABS[0].name, { fromAddress = false, step = false } = {}) {
    const wasOpen = Boolean(open);
    const another = id !== open;
    if (another) {
      open = id;
      full = null;
      readFor = null;
      failed = false;
      opened = new Set();
      asked++;
      delete region.dataset.sequence;
      region.scrollTop = 0;
      if (id) needsYou.open(entry());
    }
    tab = name;
    if (!fromAddress) writeHistory(wasOpen, step);
    draw();
    if (another && id) again();
  }

  // walk shows the Map of the task id. After a key, the focus goes to the card
  // of the task that the human came from, so that the walk goes on from there.
  function walk(id, byKey) {
    const from = open;
    show(id, mapTab.name, { step: true });
    if (!byKey) return;
    const back = region.querySelector(`.map button[data-card="${CSS.escape(from)}"]`);
    (back || region.querySelector(".map button[data-card]"))?.focus();
  }

  // writeHistory puts the address of the open detail into the history. The
  // state of an entry that the page made says how far a close steps back, by
  // the rules of [stepsOf], so that Back does not open the detail again. A
  // detail that the address opened has no entry of its own. Its close steps
  // back over the steps of a walk, if there are any, and then takes the task
  // out of the address.
  function writeHistory(wasOpen, step) {
    const url = writeAddress({ task: open, tab }) || location.pathname + location.search;
    const { back, walk: walked } = stepsOf(history.state);
    if (step) history.pushState(back ? { detail: back + 1 } : { walk: walked + 1 }, "", url);
    else if (open && !wasOpen) history.pushState({ detail: 1 }, "", url);
    else if (open) history.replaceState(history.state, "", url);
    else if (back) history.go(-back);
    else if (walked) {
      addEventListener("popstate", () => history.replaceState(null, "", url), { once: true });
      history.go(-walked);
    } else history.replaceState(null, "", url);
  }

  addEventListener("hashchange", () => {
    const address = readAddress(location.hash);
    show(address.task, address.tab || undefined, { fromAddress: true });
  });
  region.addEventListener("click", (e) => {
    const link = e.target instanceof Element && e.target.closest("a.task-link");
    if (!link || e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    show(readAddress(new URL(link.href).hash).task);
  });
  installResize(region);
  holdPlace(region);

  return {
    show(list, at, arrived, unanswered) {
      tasks = list;
      now = at;
      loaded = arrived;
      lost = unanswered;
      draw();
    },
    read(signal) {
      const task = open ? entry() : null;
      if (!task) return Promise.resolve();
      return Promise.all([task === readFor ? null : readTask(task, signal), needsYou.read(task, signal)]);
    },
    open: (id, name) => show(id, name),
    shown: () => open,
    // close closes the detail and says whether one was open.
    close() {
      if (!open) return false;
      show("");
      return true;
    },
  };
}

// installResize puts a handle on the edge between the list and the detail,
// which drags the width of the detail. A double click puts the default back.
function installResize(region) {
  const handle = document.body.appendChild(document.createElement("div"));
  handle.className = "d-resize";
  handle.title = "Drag for the width; double click for the default";
  const apply = (width) => {
    if (width) document.body.style.setProperty("--dw", `${width}px`);
    else document.body.style.removeProperty("--dw");
  };
  apply(memory.width());
  handle.addEventListener("pointerdown", (down) => {
    if (down.button !== 0) return;
    down.preventDefault();
    handle.setPointerCapture(down.pointerId);
    const from = region.getBoundingClientRect().width;
    const left = document.getElementById("main").getBoundingClientRect().left;
    // The sizes that the style sheets give the detail and the list.
    const size = (name) => parseFloat(getComputedStyle(document.body).getPropertyValue(name));
    const [least, forList] = [size("--detail-min"), size("--list-min")];
    let width = 0;
    const move = (e) => {
      width = Math.round(Math.max(least, Math.min(from + down.clientX - e.clientX, innerWidth - left - forList)));
      apply(width);
    };
    const end = () => {
      handle.removeEventListener("pointermove", move);
      document.body.classList.remove("resizing");
      if (width) memory.setWidth(width);
    };
    document.body.classList.add("resizing");
    handle.addEventListener("pointermove", move);
    handle.addEventListener("lostpointercapture", end, { once: true });
  });
  handle.addEventListener("dblclick", () => {
    apply(0);
    memory.setWidth(0);
  });
}
