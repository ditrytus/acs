// What a task needs from the human. Nothing here touches the page.
import { MARKS, OVER, sessionKind } from "./row.js";

// The kinds of needs, in the order of the chips of a row.
export const NEED_KINDS = ["question", "assumption", "proposal", "review", "blocked", "permission"];

// The statuses of the human with a kind of their own; every other one is a
// review.
const OF_STATUS = { proposed: "proposal", blocked: "blocked" };

const need = (kind, label = kind, title = "") => ({ kind, label, title });

// needsOf returns what task needs from the human at the time now, at most one
// need of each kind, in the order of [NEED_KINDS]. A need has its kind, the
// label of its chip and the chip's tooltip, which can be "".
export function needsOf(task, now) {
  const needs = [];
  if (task.open_question) needs.push(need("question", "question", task.open_question));
  const open = task.open_assumptions;
  if (open) needs.push(need("assumption", `${open} ${open === 1 ? "assumption" : "assumptions"}`));
  if (task.owner === "human" && task.category !== "done") needs.push(need(OF_STATUS[task.status] || "review"));
  const waiting = (task.sessions || []).filter((s) => !OVER.has(s.state) && sessionKind(s, now) === "waiting");
  if (waiting.length) {
    const said = waiting.find((s) => s.waits) || waiting[0];
    needs.push(need("permission", said.waits || "permission", `${said.agent} ${MARKS.waiting.title}${said.waits ? `: ${said.waits}` : ""}`));
  }
  return needs;
}
