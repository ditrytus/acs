// The Task tab of the detail: the sessions, the text for the human, the text
// for agents and the facts of the task.

import { h } from "preact";
import htm from "htm";
import { focusWindow, windows } from "./actions.js";
import { factsOf, reading } from "./detail-state.js";
import { Mark, signOf } from "./marks.js";
import { sessionLine } from "./row.js";

const html = htm.bind(h);

function Session({ task, session, now, lost }) {
  const line = sessionLine(session, now, lost);
  const window = windows(task).includes(session);
  return html`<div class="srow" data-session=${line.agent}>
    <${Mark} kind=${line.kind} label=${line.label} />
    <span class="sk-${line.kind}">${line.agent}</span>
    <span class="sline" title=${line.title || null}>${signOf(line)}</span>
    ${window
      ? html`<button type="button" class="nav go" data-window=${line.agent} onClick=${() => focusWindow(task, session)}>⧉ window</button>`
      : html`<span class="go quiet">no window</span>`}
  </div>`;
}

const taskIds = (ids) =>
  ids.map((id) => html`<a key=${id} class="task-link" href=${`#task=${encodeURIComponent(id)}`}>${id}</a>`);

function Facts({ task }) {
  return html`<dl class="facts">
    ${factsOf(task).map((f) => [html`<dt key=${`t:${f.key}`}>${f.name}</dt>`, html`<dd key=${`d:${f.key}`}>${f.tasks ? taskIds(f.tasks) : f.value}</dd>`])}
  </dl>`;
}

// The server renders the Markdown of a text, so its HTML goes in as it is. box
// is a ref to the element, for a caller that measures it.
export const Markdown = ({ name = "", html: __html, box }) => html`<div ref=${box} class="md ${name}" dangerouslySetInnerHTML=${{ __html }} />`;

// TaskTab shows a task from two sources: task, its item in the answer of `GET /api/tasks`, and full,
// the answer of `GET /api/tasks/{id}`, which is null until it arrives. failed
// says that the last read of the task did not get an answer.
function TaskTab({ task, full, failed, now, lost, memory }) {
  const sessions = task.sessions || [];
  const waits = reading(full, failed);
  return html`<div>
    <h3>Sessions</h3>
    ${sessions.map((s, i) => html`<${Session} key=${`${s.agent}:${s.started || i}`} task=${task} session=${s} now=${now} lost=${lost} />`)}
    ${sessions.length ? null : html`<div class="quiet">${lost ? "The sessions of this task are not known." : "No session on this task."}</div>`}
    ${waits ? html`<div class="quiet">${waits}</div>` : null}
    ${full?.body_human_html ? html`<${Markdown} name="d-human" html=${full.body_human_html} />` : null}
    ${full?.body_html
      ? html`<details class="d-agents" open=${memory.agentsOpen(task.id)} onToggle=${(e) => memory.setAgentsOpen(task.id, e.currentTarget.open)}>
          <summary>Written for agents</summary>
          <${Markdown} name="d-rest" html=${full.body_html} />
        </details>`
      : null}
    <h3>Facts</h3>
    <${Facts} task=${task} />
  </div>`;
}

// taskTab is the object of this tab for the tab bar: a name, a label and a View.
export const taskTab = { name: "task", label: "Task", View: TaskTab };
