// The search field of the header: its text, whether it searches every task with
// the filters aside, and its keys. The page does not keep the text or this
// choice after a reload.
import { isPageKey } from "./filters.js";

// createSearch makes field the search field of the page. onChange asks for a
// new drawing of the page, which reads query and everywhere. openFirst, which
// Enter in field calls, opens the detail of the first row.
export function createSearch({ field, onChange, openFirst }) {
  let query = "";
  let everywhere = false;

  function type(text) {
    query = text;
    if (!query.trim()) everywhere = false;
    onChange();
  }
  // A browser can put the text of a field back after a reload.
  field.value = "";
  field.addEventListener("input", () => type(field.value));
  field.addEventListener("keydown", (event) => {
    if (event.isComposing) return;
    if (event.key === "Escape") {
      event.preventDefault();
      field.value = "";
      field.blur();
      type("");
    } else if (event.key === "Enter" && !event.repeat) {
      event.preventDefault();
      field.blur();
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
