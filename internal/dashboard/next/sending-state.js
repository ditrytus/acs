// The words about a request that has no answer yet. Nothing here touches the
// page.

// The word on the button of each action while its request runs.
export const WORDS = {
  move: "Moving…",
  note: "Adding…",
  answer: "Answering…",
  ack: "Acknowledging…",
  object: "Rejecting…",
  close: "Closing…",
  open: "Opening…",
};

// How long a request runs before the page says its time, in milliseconds.
export const SAY_AFTER = 2000;

// How much of the command of a check the page shows.
const NAME_MAX = 60;

function took(ms) {
  const s = Math.floor(ms / 1000);
  return s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${s % 60}s`;
}

function cut(name) {
  const [first, ...rest] = name.trim().split("\n");
  return first.length > NAME_MAX || rest.length ? `${first.slice(0, NAME_MAX)}…` : first;
}

// elapsedLine returns what the line under a text field says at the time now
// about request: its action, the time since it was sent, and running, the check
// or the script that the server runs for it, when the server says one. A young
// request has no line, and the result is then "".
export function elapsedLine({ action, since, running }, now) {
  const ms = now - since;
  if (ms < SAY_AFTER) return "";
  if (running?.name) return `a ${running.kind} runs (${cut(running.name)}), ${took(ms)}`;
  return `${WORDS[action].slice(0, -1)} for ${took(ms)}`;
}
