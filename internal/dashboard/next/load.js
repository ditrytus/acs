// createLoader returns a function that reads the tasks and draws them. The
// first read takes the whole list; each later one asks for the changes since the
// last answer that it applied, which the server may answer with the whole list.
// The answer to an older read never replaces the drawing of a newer one. After
// each drawing, mark gets the sequence number of the last event that the answer
// includes (the X-Acs-Sequence header).
export function createLoader({ fetch, draw, mark }) {
  const tasks = new Map();
  let since;
  let started = 0;
  let applied = 0;
  return async function load() {
    const mine = ++started;
    const res = await fetch(since ? `/api/tasks?${since}` : "/api/tasks");
    if (!res.ok) throw new Error(`/api/tasks: ${res.status}`);
    const answer = await res.json();
    if (mine < applied) return;
    applied = mine;
    apply(tasks, answer);
    const sequence = res.headers.get("X-Acs-Sequence");
    const query = new URLSearchParams({ since: sequence });
    const epoch = res.headers.get("X-Acs-Epoch");
    if (epoch) query.set("epoch", epoch);
    since = query.toString();
    draw([...tasks.values()]);
    mark(sequence);
  };
}

// createProjectName reads the name of the project and gives it to take. refresh
// reads the name, unless a read that started after the last call of changed has
// already given it. Thus a failed read is tried again. The answer to an older
// read never replaces that of a newer one.
export function createProjectName({ fetch, take }) {
  let started = 0;
  let applied = 0;
  let wanted = 1;
  async function read() {
    const mine = ++started;
    const res = await fetch("/api/project");
    if (!res.ok) throw new Error(`/api/project: ${res.status}`);
    const { name } = await res.json();
    if (mine < applied) return;
    applied = mine;
    take(name);
  }
  return {
    // changed says that the server can now have a different name.
    changed() {
      wanted = started + 1;
    },
    refresh: () => (applied < wanted ? read() : Promise.resolve()),
  };
}

// apply brings tasks, by ID in the order of the list, up to an answer: the
// whole list, or the changed and the gone tasks.
function apply(tasks, answer) {
  const whole = Array.isArray(answer) || answer.full;
  if (whole) tasks.clear();
  for (const task of Array.isArray(answer) ? answer : answer.tasks) tasks.set(task.id, task);
  for (const id of (!whole && answer.gone) || []) tasks.delete(id);
}
