import { h, render } from "preact";
import htm from "htm";
import { createLoader } from "./load.js";

const html = htm.bind(h);

function TaskList({ tasks }) {
  return html`<ul>
    ${tasks.map((t) => html`<li key=${t.id} data-task=${t.id}><span class="task-id">${t.id}</span> <span class="task-title">${t.title}</span></li>`)}
  </ul>`;
}

const live = document.getElementById("live-status");
const list = document.getElementById("list");

const load = createLoader({
  fetch,
  draw: (tasks) => render(html`<${TaskList} tasks=${tasks} />`, list),
  mark: (sequence) => (live.dataset.sequence = sequence),
});

function reload() {
  load().catch((err) => console.error("acs dashboard: could not load the tasks", err));
}

function setLiveState(state) {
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
