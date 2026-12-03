// The Notes tab of the detail: the notes, questions, answers and assumptions
// of the task, newest first.

import { h } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import htm from "htm";
import { reading } from "./detail-state.js";
import { formatAge } from "./row.js";

const html = htm.bind(h);

// The words of an assumption's state before the note of the one who closed it.
const CLOSED = { rejected: "Rejected", withdrawn: "Withdrawn" };

// Note is one item. The server renders the Markdown of its texts, so their
// HTML goes in as it is. opened holds the items that the human opened.
function Note({ note, now, opened }) {
  const text = useRef(null);
  const [long, setLong] = useState(false);
  const [, setDrawn] = useState(0);
  const open = opened.has(note.sequence);
  useLayoutEffect(() => {
    // An open item is not clipped, so it keeps its button.
    const measure = () => {
      if (!opened.has(note.sequence)) setLong(text.current.scrollHeight > text.current.clientHeight);
    };
    measure();
    const size = new ResizeObserver(measure);
    size.observe(text.current);
    return () => size.disconnect();
  }, [note.html, open]);
  const toggle = () => {
    if (!opened.delete(note.sequence)) opened.add(note.sequence);
    setDrawn((n) => n + 1);
  };
  return html`<div class="note" data-seq=${note.sequence} data-kind=${note.kind}>
    <div class="nh">
      <span class="chip">${note.kind}</span>
      <b>${note.actor}</b>
      ${note.state ? html`<span class="chip n-state ${note.state === "open" ? "need" : ""}">${note.state}</span>` : null}
      <span class="n-when" title=${new Date(note.time).toLocaleString()}><span class="age">${formatAge(now - Date.parse(note.time))}</span> ago · #${note.sequence}</span>
    </div>
    ${note.question
      ? html`<div class="n-asks">answers #${note.question.sequence}: <span dangerouslySetInnerHTML=${{ __html: note.question.line_html }} /></div>`
      : null}
    <div ref=${text} class=${`md n-text${open ? "" : " clip"}`} dangerouslySetInnerHTML=${{ __html: note.html }} />
    ${long || open ? html`<button type="button" class="n-more" aria-expanded=${String(open)} onClick=${toggle}>${open ? "Show less" : "Show all"}</button>` : null}
    ${CLOSED[note.state]
      ? html`<div class="n-why">
          <b>${CLOSED[note.state]}${note.closed_by ? ` by ${note.closed_by}` : ""}</b>
          <div class="md" dangerouslySetInnerHTML=${{ __html: note.reason_html }} />
        </div>`
      : null}
  </div>`;
}

function NotesTab({ full, failed, now, opened }) {
  const waits = reading(full, failed);
  if (waits) return html`<div class="quiet d-empty">${waits}</div>`;
  const notes = [...(full.notes || [])].reverse();
  return html`<div>
    ${notes.map((note) => html`<${Note} key=${note.sequence} note=${note} now=${now} opened=${opened} />`)}
    ${notes.length ? null : html`<div class="quiet d-empty">No note yet.</div>`}
  </div>`;
}

// notesTab is the object of this tab for the tab bar.
export const notesTab = { name: "notes", label: "Notes", View: NotesTab };
