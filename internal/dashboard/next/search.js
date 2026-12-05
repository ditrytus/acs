// The search of the header: which tasks a phrase or a number finds. Nothing
// here touches the page.
import { numberOf } from "./groups.js";

// matches tells whether each of words is in the id, the title or a value of a
// label of task.
function matches(task, words) {
  const fields = [task.id, task.title, ...Object.values(task.labels || {})].map((field) => String(field).toLowerCase());
  return words.every((word) => fields.some((field) => field.includes(word)));
}

// search returns what query finds in tasks. shown holds the IDs of the tasks
// that the filters keep. The result has three parts:
//
//   - shown: the IDs of the matches that the filters keep.
//   - outside: the count of the matches that the filters leave out.
//   - first: the ID of the task that query names by its number or its whole ID,
//     when the filters keep it.
//
// A query with no word is no search, and gives null.
export function search(tasks, shown, query) {
  const phrase = query.trim().toLowerCase();
  if (!phrase) return null;
  const words = phrase.split(/\s+/);
  const number = /^\d+$/.test(phrase) ? Number(phrase) : null;
  const named = tasks.find((t) => t.id.toLowerCase() === phrase || numberOf(t) === number);
  const found = tasks.filter((t) => t === named || matches(t, words));
  const kept = found.filter((t) => shown.has(t.id));
  return {
    shown: new Set(kept.map((t) => t.id)),
    outside: found.length - kept.length,
    first: kept.includes(named) ? named.id : undefined,
  };
}
