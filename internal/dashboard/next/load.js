// createLoader returns the page's one read of the tasks. A load that a newer
// load overtook draws nothing. mark gets the last event of the drawn answer,
// when the answer names it (the X-Acs-Sequence header).
export function createLoader({ fetch, draw, mark }) {
  let latest = 0;
  return async function load() {
    const mine = ++latest;
    const res = await fetch("/api/tasks");
    if (!res.ok) throw new Error(`/api/tasks: ${res.status}`);
    const tasks = await res.json();
    if (mine !== latest) return;
    draw(tasks);
    const sequence = res.headers.get("X-Acs-Sequence");
    if (sequence !== null) mark(sequence);
  };
}
