// What a task needs from the human. Nothing here touches the page.
import { MARKS, OVER, sessionKind } from "./row.js";

// The kinds of needs, in the order of the chips of a row.
export const NEED_KINDS = ["question", "assumption", "proposal", "review", "blocked", "permission", "failed move"];

// The statuses of the human with a kind of their own; every other one is a
// review.
const OF_STATUS = { proposed: "proposal", blocked: "blocked" };

const need = (kind, label = kind, title = "") => ({ kind, label, title });

// statusNeed returns the kind of need that the status of task makes, or "" when
// the status makes none.
export const statusNeed = (task) => (task.owner === "human" && task.category !== "done" ? OF_STATUS[task.status] || "review" : "");

// waitingSessions returns the sessions of task that wait in their window at the
// time now. lost says that the board does not answer: no session is then known
// to wait.
export const waitingSessions = (task, now, lost) =>
  lost ? [] : (task.sessions || []).filter((s) => !OVER.has(s.state) && sessionKind(s, now) === "waiting");

// needsOf returns what task needs from the human at the time now, at most one
// need of each kind, in the order of [NEED_KINDS]. A need has its kind, the
// label of its chip and the chip's tooltip, which can be "". lost says that the
// board does not answer.
export function needsOf(task, now, lost) {
  const needs = [];
  if (task.open_question) needs.push(need("question", "question", task.open_question));
  const open = task.open_assumptions;
  if (open) needs.push(need("assumption", `${open} ${open === 1 ? "assumption" : "assumptions"}`));
  const own = statusNeed(task);
  if (own) needs.push(need(own));
  const waiting = waitingSessions(task, now, lost);
  if (waiting.length) {
    const said = waiting.find((s) => s.waits) || waiting[0];
    needs.push(need("permission", said.waits || "permission", `${said.agent} ${MARKS.waiting.title}${said.waits ? `: ${said.waits}` : ""}`));
  }
  const failed = task.failed_move;
  if (failed) needs.push(need("failed move", "failed move", `${task.status} -> ${failed.to} (on ${failed.on}): the action ${failed.action} failed\n${failed.output}`));
  return needs;
}
