// What the detail keeps in the address and in the browser, and the facts that it
// lists. Nothing here touches the page.

import { byNumber } from "./groups.js";
import { createStore } from "./store.js";

const KEY = "acs.next.detail";

// readAddress returns the task that the fragment of the address names, and its
// tab. With no task, both are "".
export function readAddress(hash) {
  const query = new URLSearchParams(hash.replace(/^#/, ""));
  const task = query.get("task") || "";
  return { task, tab: (task && query.get("tab")) || "" };
}

// writeAddress returns the fragment that names task and its tab.
export const writeAddress = ({ task, tab }) => (task ? `#${new URLSearchParams({ task, tab })}` : "");

// stepsOf returns how many history entries a close of the detail steps back
// from an entry with state. back counts the entries back to one with no detail.
// walk counts the entries back to the detail that the address opened. When both
// are 0, the close changes the current entry.
export const stepsOf = (state) => ({ back: Number(state?.detail) || 0, walk: Number(state?.walk) || 0 });

// mapOf returns the neighbours of task among tasks: waitsFor, the tasks of its
// blocked_by in that order, and waiting, the tasks that have it in theirs, by
// number. Each item has task, and `more`, which is the number of the
// neighbours of that task on the same side.
export function mapOf(task, tasks) {
  const byID = new Map(tasks.map((t) => [t.id, t]));
  const blockers = (t) => [...new Set(t.blocked_by)].filter((id) => id !== t.id && byID.has(id)).map((id) => byID.get(id));
  const waiters = (t) => tasks.filter((other) => other.id !== t.id && other.blocked_by?.includes(t.id));
  return {
    waitsFor: blockers(task).map((t) => ({ task: t, more: blockers(t).length })),
    waiting: waiters(task)
      .sort(byNumber)
      .map((t) => ({ task: t, more: waiters(t).length })),
  };
}

// createMemory keeps in storage, by the rules of [createStore], the width that
// the human chose for the detail, the tasks whose text for agents the human
// opened, and whether the History tab shows all events.
export function createMemory(storage) {
  const store = createStore(storage, KEY);
  const write = (changes) => store.write({ ...store.read(), ...changes });
  const opened = () => {
    const { agents } = store.read();
    return Array.isArray(agents) ? agents : [];
  };
  return {
    // width returns the chosen width in pixels, or 0 for the default.
    width: () => Number(store.read().width) || 0,
    setWidth: (width) => write({ width }),
    allEvents: () => Boolean(store.read().allEvents),
    setAllEvents: (allEvents) => write({ allEvents }),
    agentsOpen: (task) => opened().includes(task),
    setAgentsOpen: (task, open) => {
      const others = opened().filter((id) => id !== task);
      write({ agents: open ? [...others, task] : others });
    },
  };
}

// factsOf returns the facts of task, an item of the answer of `GET /api/tasks`,
// in the order of the detail. A fact has a key, a name, and either a value or the ids of tasks. A
// label can have the name of a fact, so its key says that it is a label.
export function factsOf(task) {
  const fact = (name, value, key = name) => ({ key, name, value });
  const ids = (name, ...lists) => ({ key: name, name, tasks: [...new Set(lists.flatMap((list) => list || []))] });
  return [
    fact("type", task.type),
    fact("workflow", task.workflow),
    fact("priority", task.priority),
    ...Object.entries(task.labels || {})
      .filter(([name]) => name !== "emoji")
      .map(([name, value]) => fact(name, value, `label:${name}`)),
    fact("branch", task.branch),
    ids("waits for", task.blocked_by, task.waits_for),
    ids("finishes after", task.after),
    ids("waited for by", task.blocks, task.awaited_by),
  ].filter((f) => (f.tasks ? f.tasks.length : f.value != null && f.value !== ""));
}

// The events that the History tab shows only on request.
const NOISE = /^(session|check|action)\./;

// historyOf returns the events of history newest first. history is the field
// of that name in the answer of `GET /api/tasks/{id}`, which is oldest first.
// Without all it leaves out the events of sessions, checks and actions.
export const historyOf = (history, all) => (history || []).filter((e) => all || !NOISE.test(e.type)).reverse();

// reading returns what a tab says about the read of the open task: that it
// failed, or that the answer is not there yet. With an answer and no failure it
// returns "".
export function reading(full, failed) {
  if (failed) return "The page could not read the task. It tries again.";
  return full ? "" : "Reading the task…";
}
