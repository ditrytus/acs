// done_list.js: the collapsed list under a done status (ACS-156), kept apart
// from app.js so it can run, and be tested, without a browser: it takes the
// document to build in as an argument (see ../done_list_test.mjs, run through
// node by TestDoneList in done_list_test.go).

// sortDoneNewestFirst returns tasks ordered by the time each reached its
// current status, latest first, and by id descending for the same time. It
// sorts data the server already states (D23); it does not change tasks.
export function sortDoneNewestFirst(tasks) {
  return [...tasks].sort((a, b) => {
    const ta = Date.parse(a.since) || 0;
    const tb = Date.parse(b.since) || 0;
    if (ta !== tb) return tb - ta;
    return compareIDsDescending(a.id, b.id);
  });
}

// compareIDsDescending orders "PREFIX-N" ids by N, largest first, then by
// the whole string for ids without a number.
function compareIDsDescending(a, b) {
  const na = idNumber(a);
  const nb = idNumber(b);
  if (na !== nb) return nb - na;
  return a < b ? 1 : a > b ? -1 : 0;
}

function idNumber(id) {
  const m = /(\d+)$/.exec(id);
  return m ? Number(m[1]) : -1;
}

// renderDoneList builds the <details> for a done status in doc: the count
// as its summary, and one entry per task, newest first. Each entry is
// "<emoji> <id> — title" with the id a .needs-task-link button carrying
// data-done-id; a click on it calls onClick(id). The <details> is open when
// open is true or it holds selectedId; onToggle(isOpen) runs when its state
// changes.
export function renderDoneList(doc, tasks, { selectedId, open, emojiPrefix, onClick, onToggle }) {
  const details = doc.createElement("details");
  details.className = "collapsed-status";
  const summary = doc.createElement("summary");
  summary.textContent = `${tasks.length}`;
  details.appendChild(summary);
  const list = doc.createElement("ul");
  list.className = "collapsed-list";
  let holdsSelected = false;
  for (const t of sortDoneNewestFirst(tasks)) {
    const li = doc.createElement("li");
    li.className = "done-entry";
    const link = doc.createElement("button");
    link.type = "button";
    link.className = "needs-task-link done-link";
    link.dataset.doneId = t.id;
    link.textContent = t.id;
    link.addEventListener("click", () => onClick(t.id));
    if (t.id === selectedId) {
      holdsSelected = true;
      link.classList.add("selected");
      link.setAttribute("aria-pressed", "true");
    } else {
      link.setAttribute("aria-pressed", "false");
    }
    if (t.emoji) li.appendChild(doc.createTextNode(emojiPrefix(t.emoji)));
    li.appendChild(link);
    li.appendChild(doc.createTextNode(` — ${t.title}`));
    list.appendChild(li);
  }
  details.appendChild(list);
  details.open = Boolean(open) || holdsSelected;
  details.addEventListener("toggle", () => onToggle(details.open));
  return details;
}

// applyDoneSelection marks the done entry of selectedId, and only it, in
// root, and opens the <details> that holds it.
export function applyDoneSelection(root, selectedId) {
  for (const el of root.querySelectorAll(".done-link[data-done-id]")) {
    const on = el.dataset.doneId === selectedId;
    el.classList.toggle("selected", on);
    el.setAttribute("aria-pressed", String(on));
    if (on) {
      const details = el.closest("details");
      if (details) details.open = true;
    }
  }
}
