// assumption_actions.js: the "reject" control of one open assumption. It
// takes the DOM and every effect as parameters, so it runs, and is tested,
// without a browser (see ../assumption_actions_test.mjs, run through node by
// TestAssumptionActions).

// rejectKey is the key of the note box that rejects assumption sequence of
// task taskID: the one key the focus rule and the pending state use for it.
export function rejectKey(taskID, sequence) {
  return `reject:${taskID}:${sequence}`;
}

// appendRejectControl adds a "reject" button to row, and, when o.open is
// true, the note box under it. The note is mandatory: "send" stays disabled
// while o.text is blank. o is {key, open, text, pending, error, focus,
// onToggle, onInput, onSend, onCancel}; focus(textarea, key) is the page's
// own focus keeper.
export function appendRejectControl(doc, row, o) {
  const btn = doc.createElement("button");
  btn.type = "button";
  btn.className = "reject-btn";
  btn.textContent = "reject";
  btn.addEventListener("click", o.onToggle);
  row.appendChild(btn);
  if (!o.open) return;

  const box = doc.createElement("div");
  box.className = "note-box";
  const textarea = doc.createElement("textarea");
  o.focus(textarea, o.key);
  textarea.value = o.text;
  textarea.rows = 2;
  textarea.placeholder = "say why (required)";
  box.appendChild(textarea);

  const actions = doc.createElement("div");
  actions.className = "note-box-actions";
  const sendBtn = doc.createElement("button");
  sendBtn.type = "button";
  sendBtn.textContent = o.pending ? "running…" : "send";
  sendBtn.disabled = o.pending || !o.text.trim();
  sendBtn.addEventListener("click", o.onSend);
  textarea.addEventListener("input", (e) => {
    o.onInput(e.target.value);
    sendBtn.disabled = !e.target.value.trim();
  });
  actions.appendChild(sendBtn);
  const cancelBtn = doc.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.textContent = "cancel";
  cancelBtn.addEventListener("click", o.onCancel);
  actions.appendChild(cancelBtn);
  box.appendChild(actions);
  row.appendChild(box);

  if (o.error) {
    const err = doc.createElement("div");
    err.className = "move-error";
    err.textContent = o.error;
    row.appendChild(err);
  }
}
