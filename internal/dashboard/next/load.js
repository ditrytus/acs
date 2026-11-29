// createLoader returns a function that reads the tasks and draws them. The
// answer to an older read never replaces the drawing of a newer one. After each
// drawing, mark gets the sequence number of the last event that the answer
// includes (the X-Acs-Sequence header).
export function createLoader({ fetch, draw, mark }) {
  let started = 0;
  let applied = 0;
  return async function load() {
    const mine = ++started;
    const res = await fetch("/api/tasks");
    if (!res.ok) throw new Error(`/api/tasks: ${res.status}`);
    const tasks = await res.json();
    if (mine < applied) return;
    applied = mine;
    draw(tasks);
    mark(res.headers.get("X-Acs-Sequence"));
  };
}
