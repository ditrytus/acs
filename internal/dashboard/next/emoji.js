// The picker of the emoji of a view: every emoji in headed groups, with a field
// that narrows them. It is a popover, so the browser closes it on Escape and on
// a click outside it. It has its own render root, so the redraw of the page each
// second does not touch it.
import { h, render } from "preact";
import { useMemo, useState } from "preact/hooks";
import htm from "htm";
import { indexOf, search } from "./emoji-state.js";

const html = htm.bind(h);

let data;

// load reads the data of the picker once, when a picker first asks for it. A
// read that fails is tried again for the next picker.
function load() {
  data ||= fetch("/next/emoji.json")
    .then((res) => {
      if (!res.ok) throw new Error(`/next/emoji.json: ${res.status}`);
      return res.json();
    })
    .then(indexOf)
    .catch((err) => {
      data = null;
      throw err;
    });
  return data;
}

function Picker({ index, failed, choose }) {
  const [query, setQuery] = useState("");
  const [named, setNamed] = useState("");
  const found = useMemo(() => (index ? search(index, query) : []), [index, query]);
  // The same elements for the same result, so that a change of the name under
  // the list draws none of them again.
  const groups = useMemo(
    () =>
      found.map(
        (group) => html`<section key=${group.name}>
          <h3>${group.name}</h3>
          <div class="emoji-grid">
            ${group.emoji.map((e) => html`<button key=${e.char} type="button" data-emoji=${e.char} aria-label=${e.name}>${e.char}</button>`)}
          </div>
        </section>`,
      ),
    [found],
  );
  const under = (event) => event.target.closest("[data-emoji]");
  const clicked = (event) => {
    const button = under(event);
    if (button) choose(button.dataset.emoji);
  };
  const pointed = (event) => {
    const button = under(event);
    setNamed(button ? `${button.dataset.emoji}  ${button.getAttribute("aria-label")}` : "");
  };
  const keyed = (event) => {
    if (event.key !== "Enter" || event.isComposing) return;
    event.preventDefault();
    const first = query.trim() && found[0]?.emoji[0];
    if (first) choose(first.char);
  };
  const state = failed ? "The emoji could not be read." : !index ? "Reading the emoji…" : found.length ? null : "No emoji matches.";
  return html`<input aria-label="Search emoji" placeholder="Search: rocket, bug, done, clock…" autocomplete="off" spellcheck=${false}
 onInput=${(event) => setQuery(event.target.value)} onKeyDown=${keyed} />
    <div class="emoji-list" onClick=${clicked} onMouseOver=${pointed} onFocusIn=${pointed}>
      ${state ? html`<p>${state}</p>` : groups}
    </div>
    <div class="emoji-name">${named}</div>`;
}

// createEmojiPicker returns the one picker of the page. open shows it for view
// under the rectangle of the element that opened it; chosen gets the emoji that
// the human picks.
export function createEmojiPicker() {
  const box = document.body.appendChild(document.createElement("div"));
  box.className = "emoji-picker";
  box.popover = "auto";
  box.setAttribute("role", "dialog");
  // A click on a part of the picker that takes no focus leaves the focus in it.
  box.tabIndex = -1;
  // While the picker is open, no key of the page acts. A key typed in the picker
  // ends at the picker, and a key typed elsewhere ends before it reaches the
  // page. What the browser does for a key, such as Escape or Tab, stays.
  box.addEventListener("keydown", (event) => event.stopPropagation());
  window.addEventListener(
    "keydown",
    (event) => {
      if (box.matches(":popover-open") && !box.contains(event.target)) event.stopPropagation();
    },
    true,
  );
  // Each opening has a number, so that a late read draws into no later picker.
  let opening = 0;

  // A picker that closed leaves nothing, so the next one starts with an empty
  // field.
  box.addEventListener("toggle", () => {
    if (!box.matches(":popover-open")) render(null, box);
  });

  function open(view, rect, chosen) {
    const mine = ++opening;
    const choose = (emoji) => {
      box.hidePopover();
      chosen(emoji);
    };
    const draw = (props) => {
      if (mine === opening) render(html`<${Picker} key=${mine} ...${props} choose=${choose} />`, box);
    };
    box.setAttribute("aria-label", `Emoji for ${view.name}`);
    draw({});
    box.showPopover();
    box.style.left = `${Math.max(8, Math.min(rect.left, window.innerWidth - box.offsetWidth - 8))}px`;
    box.style.top = `${Math.max(8, Math.min(rect.bottom + 4, window.innerHeight - box.offsetHeight - 8))}px`;
    box.querySelector("input").focus();
    load().then(
      (index) => draw({ index }),
      (err) => {
        console.error("acs dashboard: could not load the emoji", err);
        draw({ failed: true });
      },
    );
  }

  return { open, close: () => box.hidePopover() };
}
