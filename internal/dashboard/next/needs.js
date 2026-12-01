// What a task needs from the human. Nothing here touches the page.

// The kinds of needs, in the order of the chips of a row.
export const NEED_KINDS = ["question", "assumption", "proposal", "review", "blocked", "permission"];

// The kinds of the statuses of the human that are not a review.
const OF_STATUS = { proposed: "proposal", blocked: "blocked" };

const need = (kind, label = kind, title = "") => ({ kind, label, title });

// needsOf returns what task needs from the human, at most one need of each
// kind, in the order of [NEED_KINDS]. A need has its kind, the label of its
// chip and the chip's tooltip, which can be "".
export function needsOf(task) {
  const needs = [];
  if (task.open_question) needs.push(need("question", "question", task.open_question));
  const open = task.open_assumptions;
  if (open) needs.push(need("assumption", `${open} ${open === 1 ? "assumption" : "assumptions"}`));
  if (task.owner === "human" && task.category !== "done") needs.push(need(OF_STATUS[task.status] || "review"));
  const waiting = (task.sessions || []).filter((s) => s.state === "waiting" && !s.process_gone);
  if (waiting.length) {
    const said = waiting.find((s) => s.waits) || waiting[0];
    needs.push(need("permission", said.waits || "permission", `${said.agent} waits in its window`));
  }
  return needs;
}
