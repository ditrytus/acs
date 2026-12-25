// The roles of the project in the header, from GET /api/project.

import { h, render } from "preact";
import htm from "htm";
import { post, say } from "./actions.js";
import { Mark } from "./marks.js";
import { foldRoles, rolesOf } from "./roles-state.js";
import { Spin, during, sendingOf } from "./sending.js";

const html = htm.bind(h);

const LIST = "roles-more";

const keyOf = (role) => `role:${role.agent}`;

function press(role) {
  document.getElementById(LIST)?.hidePopover();
  if (!role.canFocus || sendingOf(keyOf(role))) return;
  during(keyOf(role), { action: "open" }, () => post("/api/sessions/focus", { agent: role.agent })).catch((err) => say(err.message));
}

// A role keeps its name while its request runs, so that the header does not
// move: the mark of the request takes the place of that of the role.
function Role({ role }) {
  const busy = Boolean(sendingOf(keyOf(role)));
  return html`<button type="button" class=${`role${role.canFocus ? " can" : ""}`} data-role=${role.agent} aria-busy=${busy ? "true" : null} title=${busy ? "Opening…" : role.title} onClick=${() => press(role)}>
    ${busy ? html`<${Spin} />` : html`<${Mark} kind=${role.kind} label=${role.label} />`}<span class=${`nm sk-${role.kind}`}>${role.agent}</span>
  </button>`;
}

// The list opens under the item that opens it.
function place(event) {
  if (event.newState !== "open") return;
  const { right, bottom } = document.querySelector(`[popovertarget="${LIST}"]`).getBoundingClientRect();
  event.target.style.top = `${bottom + 4}px`;
  event.target.style.right = `${window.innerWidth - right}px`;
}

function Roles({ roles }) {
  const { shown, hidden, urgent } = foldRoles(roles);
  return html`
    <div key="shown" class="roles-shown">
      ${shown.map((role) => html`<${Role} key=${role.agent} role=${role} />`)}
    </div>
    ${hidden.length ? html`<button key="more" type="button" class="role more can" popovertarget=${LIST}><${Mark} kind=${urgent} label=${hidden.find((r) => r.kind === urgent)?.label} />+${hidden.length} roles</button>` : null}
    ${hidden.length ? html`<div key="list" id=${LIST} class="roles-list" popover="auto" onBeforeToggle=${place}>
      ${hidden.map((role) => html`<${Role} key=${role.agent} role=${role} />`)}
    </div>` : null}
  `;
}

// createRoles draws the roles in element. load reads the project, with the
// signal that can stop the request; the answer to an older read never replaces
// that of a newer one. savedStateOff returns the line for "Needs you" about
// the saved state. restartWaits returns what a restart on a new version
// waits for, empty while none waits. name returns the name of the project, emoji
// its emoji and taskTypes its task types, each empty until a read gives it. show
// draws the roles at the time now; lost says that the board does not answer.
export function createRoles({ element, fetch }) {
  let project = null;
  let started = 0;
  let applied = 0;
  return {
    async load(signal) {
      const mine = ++started;
      const res = await fetch("/api/project", { signal });
      if (!res.ok) throw new Error(`/api/project: ${res.status}`);
      const answer = await res.json();
      if (mine < applied) return;
      applied = mine;
      project = answer;
    },
    name: () => project?.name || "",
    restartWaits: () => project?.restart_waits || [],
    // relay says whether the relay runs and when the last pass was, null until
    // a read gives it.
    relay: () => project?.relay || null,
    // savedStateOff returns the line that says that the saved state is switched
    // off, "" while it is not.
    savedStateOff: () => project?.saved_state_off || "",
    emoji: () => project?.emoji || "",
    taskTypes: () => (project?.task_types || []).map((t) => t.type),
    cardTypes: () => project?.card_types || [],
    show(now, lost) {
      render(html`<${Roles} roles=${rolesOf(project, now, lost)} />`, element);
    },
  };
}
