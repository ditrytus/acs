// createLoader returns the page's one read of the tasks. An older load never
// replaces what a newer one drew. mark gets the last event of the drawn
// answer (the X-Acs-Sequence header).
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
