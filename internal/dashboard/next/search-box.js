// The search field of the header: its text, whether it searches every task with
// the filters aside, and its keys. The page does not keep the text or this
// choice after a reload.
import { isPageKey } from "./filters.js";
import { leaveFocus } from "./focus.js";

// A box narrower than this, in pixels, cannot show a phrase.
const ROOM = 160;

// createSearch makes field the search field of the page. onChange asks for a
// new drawing of the page, which reads query and everywhere. openFirst, which
// Enter in field calls, opens the detail of the first row. The box of field has
// the class "compact" while it is too narrow for a phrase.
export function createSearch({ field, onChange, openFirst }) {
  let query = "";
  let everywhere = false;

  function type(text) {
    query = text;
    if (!query.trim()) everywhere = false;
    onChange();
  }
  const box = field.parentElement;
  new ResizeObserver(([entry]) => {
    // The open field has the room of other items, which says nothing about the
    // room that they leave.
    const open = box.classList.contains("compact") && (document.activeElement === field || field.value);
    if (!open) box.classList.toggle("compact", entry.borderBoxSize[0].inlineSize < ROOM);
  }).observe(box);
  // A browser can put the text of a field back after a reload.
  field.value = "";
  field.addEventListener("input", () => type(field.value));
  field.addEventListener("keydown", (event) => {
    if (event.isComposing) return;
    if (event.key === "Escape") {
      event.preventDefault();
      field.value = "";
      leaveFocus(field);
      type("");
    } else if (event.key === "Enter" && !event.repeat) {
      event.preventDefault();
      leaveFocus(field);
      openFirst();
    }
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "/" || !isPageKey(event)) return;
    event.preventDefault();
    field.focus();
    field.select();
  });

  return {
    get query() {
      return query;
    },
    get everywhere() {
      return everywhere;
    },
    // searchEverywhere puts the filters aside, or takes them back.
    searchEverywhere(on) {
      if (everywhere === on) return;
      everywhere = on;
      onChange();
    },
  };
}
