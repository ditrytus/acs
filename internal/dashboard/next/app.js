import { h, render, Component } from "preact";
import htm from "htm";
import { createLoader } from "./load.js";

const html = htm.bind(h);

// Row renders again only when its own id or title changes.
class Row extends Component {
  shouldComponentUpdate(next) {
    return next.id !== this.props.id || next.title !== this.props.title;
  }

  render({ id, title }) {
    return html`<li data-task=${id}><span class="task-id">${id}</span> <span class="task-title">${title}</span></li>`;
  }
}

function TaskList({ tasks }) {
  return html`<ul>${tasks.map((t) => html`<${Row} key=${t.id} id=${t.id} title=${t.title} />`)}</ul>`;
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
