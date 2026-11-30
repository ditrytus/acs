// The Task tab of the detail: the sessions, the text for the human, the text
// for agents and the facts of the task.

import { h } from "preact";
import htm from "htm";
import { focusWindow, windows } from "./actions.js";
import { Mark, signOf } from "./marks.js";
import { sessionLine } from "./row.js";

const html = htm.bind(h);

function Session({ task, session, now }) {
  const line = sessionLine(session, now);
  const window = windows(task).includes(session);
  return html`<div class="srow" data-session=${line.agent}>
    <${Mark} kind=${line.kind} />
    <span class="sk-${line.kind}">${line.agent}</span>
    <span class="sline">${signOf(line)}</span>
    ${window
      ? html`<button type="button" class="nav go" data-window=${line.agent} onClick=${() => focusWindow(task, session)}>⧉ window</button>`
      : html`<span class="go quiet">no window</span>`}
  </div>`;
}

const taskIds = (ids) =>
  ids.map((id) => html`<a key=${id} class="task-link" href=${`#task=${encodeURIComponent(id)}`}>${id}</a>`);

function Facts({ task }) {
  const waitsFor = [...new Set([...(task.blocked_by || []), ...(task.waits_for || [])])];
  const facts = [
    ["type", task.type],
    ["workflow", task.workflow],
    ["priority", task.priority],
    ...Object.entries(task.labels || {}).filter(([name]) => name !== "emoji"),
    ["branch", task.branch],
    ["waits for", waitsFor.length ? taskIds(waitsFor) : null],
    ["finishes after", task.after?.length ? taskIds(task.after) : null],
    ["waited for by", task.blocks?.length || task.awaited_by?.length ? taskIds([...new Set([...(task.blocks || []), ...(task.awaited_by || [])])]) : null],
  ].filter(([, value]) => value != null && value !== "");
  return html`<dl class="facts">
    ${facts.map(([name, value]) => [html`<dt key=${`t:${name}`}>${name}</dt>`, html`<dd key=${`d:${name}`}>${value}</dd>`])}
  </dl>`;
}

// The server renders the Markdown of a body, so its HTML goes in as it is.
const Markdown = ({ name, html: __html }) => html`<div class="md ${name}" dangerouslySetInnerHTML=${{ __html }} />`;

// TaskTab shows task, the entry of the list, and full, the answer of the read
// of that one task, which is null until it arrives.
function TaskTab({ task, full, now, memory }) {
  const sessions = task.sessions || [];
  return html`<div>
    <h3>Sessions</h3>
    ${sessions.map((s, i) => html`<${Session} key=${`${s.agent}:${s.started || i}`} task=${task} session=${s} now=${now} />`)}
    ${sessions.length ? null : html`<div class="quiet">No session on this task.</div>`}
    ${full ? null : html`<div class="quiet">Reading the task…</div>`}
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

// taskTab is the entry of the tab bar for this tab.
export const taskTab = { name: "task", label: "Task", View: TaskTab };
