// What the header says about each role of the project. Nothing here touches the
// page.

import { MARKS, OVER, sessionLine } from "./row.js";

// How many roles the header shows before it folds the rest.
const SHOWN = 4;

// The kinds of a role, the most urgent first.
const URGENCY = ["waiting", "gone", "unknown", "working", "quiet", "spawned", "idle", "none"];

// said returns what hover says about the state of a session, a result of
// sessionLine, and its age.
function said({ kind, tool, more = "", before, after, age }) {
  if (tool) return `${tool}${more} · ${age}`;
  return `${before || `${MARKS[kind].title} · `}${age}${after}`;
}

function roleOf(agent, session, now, lost) {
  const live = session && !OVER.has(session.state) ? session : null;
  const line = live ? sessionLine(live, now, lost) : null;
  const kind = line?.kind || (lost ? "unknown" : "none");
  return {
    agent,
    kind,
    title: [live?.name || agent, line ? said(line) : lost ? MARKS.unknown.title : "no session", line?.title].filter(Boolean).join("\n"),
    label: line?.label,
    canFocus: Boolean(live?.can_focus && live.ref),
  };
}

// rolesOf returns one role for each agent type of project scope in project, the
// answer of GET /api/project, the coordinator first and the others in the order
// of the answer. Each has its agent, the kind of its mark at the time now ("none"
// with no session), the title that hover shows and whether its window can be put
// in front. lost says that the board does not answer.
export function rolesOf(project, now, lost) {
  const names = (project?.agents || []).filter((a) => a.scope === "project").map((a) => a.name);
  names.sort((a, b) => (b === "coordinator") - (a === "coordinator"));
  const sessions = new Map((project?.sessions || []).map((s) => [s.agent, s]));
  return names.map((name) => roleOf(name, sessions.get(name), now, lost));
}

// foldRoles splits roles into those that the header shows and those that it
// hides. urgent is the kind of the most urgent hidden role, null with none.
export function foldRoles(roles) {
  const hidden = roles.slice(SHOWN);
  const urgent = URGENCY.find((kind) => hidden.some((r) => r.kind === kind)) || null;
  return { shown: roles.slice(0, SHOWN), hidden, urgent };
}
