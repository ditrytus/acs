// What waits for the human on the task of the open detail, from `GET
// /api/needs-you`. Nothing here touches the page.

// How long the page waits before it asks again for what waits, after a read
// that failed, in milliseconds.
const RETRY = 5000;

const NOTHING = { questions: [], assumptions: [] };

// createAsked keeps the answer of `GET /api/needs-you` for the task of the open
// detail. open tells that the detail opens on task, the list's item for it: the
// kept answer stays only when it was read for that same item. read reads the
// answer again when the list gave a new item for a task with a question or an
// assumption, with the signal that can stop the request; its caller never runs
// two reads at once. of returns the answer for task. draw draws the answer, and
// again asks for a later call of read.
export function createAsked({ fetch, draw, again }) {
  let id;
  let readFor;
  let answer = NOTHING;
  let answeredFor;
  let opening = 0;
  return {
    of: (task) => (task.id === id ? answer : NOTHING),
    open(task) {
      // A read of an earlier opening can be older than what the list has now.
      opening++;
      if (!task || task !== answeredFor) {
        answer = NOTHING;
        id = answeredFor = undefined;
      }
      readFor = answeredFor;
    },
    async read(task, signal) {
      if (task === readFor) return;
      readFor = task;
      const mine = opening;
      const open = task.open_question || task.open_assumptions;
      // A later question must not show the text of an earlier one.
      if (!open || task.id !== id) answer = NOTHING;
      id = task.id;
      if (!open) return;
      try {
        const res = await fetch("/api/needs-you", { signal });
        if (!res.ok) throw new Error(`/api/needs-you: ${res.status}`);
        const next = await res.json();
        if (mine !== opening) return;
        answer = next;
        answeredFor = task;
        draw();
      } catch (err) {
        console.error("acs dashboard: could not load what waits", err);
        setTimeout(() => {
          if (readFor !== task) return;
          readFor = null;
          again();
        }, RETRY);
      }
    },
  };
}
