import { h, render } from "preact";
import htm from "htm";
import { installActions, RowActions } from "./actions.js";
import { createColumn } from "./column.js";
import { createLoader } from "./load.js";
import { needsOf } from "./needs.js";
import { MARKS, rowView } from "./row.js";

const html = htm.bind(h);

// How often the page draws the ages again, in milliseconds.
const TICK = 1000;

function Mark({ kind }) {
  return html`<span class="mk ${kind}" title=${MARKS[kind].title}>${kind === "working" ? [html`<i />`, html`<i />`, html`<i />`] : null}</span>`;
}

// A value that can be empty is drawn as null: Preact writes an empty text node
// again on every draw.
function Row({ task, now, hidden }) {
  const { note, owner, pill, session } = rowView(task, now);
  const needs = needsOf(task, now);
  return html`<li class=${`row${needs.length ? " needs" : ""}${task.category === "done" ? " isdone" : ""}`} data-task=${task.id} hidden=${hidden}>
    <div key="id" class="s-id">
      <div class="l1"><span key="emoji" class="emo" data-cell="emoji">${task.emoji}</span><span key="id" class="task-id" data-cell="id">${task.id}</span></div>
    </div>
    <div key="main" class="s-main">
      <div class="l1"><span key="title" class="ttl task-title" data-cell="title" title=${task.title}>${task.title}</span></div>
      <div class="l2">
        <span key="mark" class="ns" data-cell="mark">${session && html`<${Mark} kind=${session.kind} />`}</span>
        <span key="needs" class="chips" data-cell="needs">
          ${needs.length ? needs.map((n) => html`<span key=${n.kind} class="chip need" title=${n.title || null}>${n.label}</span>`) : null}
        </span>
        <span key="note" class="txt note" data-cell="note">${note || null}</span>
      </div>
    </div>
    <div key="status" class="s-status">
      <div class="l1"><span key="status" class="pill ${pill}" data-cell="status">${task.status}</span></div>
      <div class="l2"><span key="owner" class="owner" data-cell="owner">${owner || null}</span></div>
    </div>
    <div key="session" class="s-sess">
      <div key="agent" class="l1" data-cell="session">
        ${session && html`<${Mark} kind=${session.kind} /><span class="sk-${session.kind}">${session.agent}</span>`}
      </div>
      <div key="sign" class="l2 sessline" data-cell="sign">
        ${session && [
          session.tool ? html`<span class="tool" title=${session.tool}>${session.tool}</span>` : null,
          session.tool ? " · " : session.before || null,
          html`<span class="age">${session.age}</span>`,
          session.after || null,
        ]}
      </div>
    </div>
    <${RowActions} task=${task} />
  </li>`;
}

function TaskList({ tasks, now, visible }) {
  return html`<ul>
    ${tasks.map((t) => html`<${Row} key=${t.id} task=${t} now=${now} hidden=${!visible.has(t.id)} />`)}
  </ul>`;
}

const live = document.getElementById("live-status");
const list = document.getElementById("list");

let shown = [];
installActions(list, () => shown);

const column = createColumn({
  column: document.getElementById("left"),
  button: document.getElementById("lefttog"),
  count: document.getElementById("count"),
  onChange: () => draw(),
});

function draw(tasks = shown) {
  shown = tasks;
  const now = Date.now();
  const visible = column.show(tasks, now);
  render(html`<${TaskList} tasks=${tasks} now=${now} visible=${visible} />`, list);
}

const load = createLoader({
  fetch,
  draw,
  // A write of the same value is a change of the page too.
  mark: (sequence) => {
    if (live.dataset.sequence !== sequence) live.dataset.sequence = sequence;
  },
});

setInterval(() => draw(), TICK);

function reload() {
  load().catch((err) => console.error("acs dashboard: could not load the tasks", err));
}

function setLiveState(state) {
  if (live.dataset.state === state) return;
  live.dataset.state = state;
  live.textContent = state;
}

const stream = new EventSource("/api/stream");
stream.onopen = () => {
  setLiveState("live");
  reload();
};
stream.onerror = () => setLiveState("lost");
stream.onmessage = reload;
stream.addEventListener("project", reload);
stream.addEventListener("refresh", reload);
reload();
