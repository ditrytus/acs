// A cell of a row flashes once when its content changes.

// The actions of a row are not its content.
const SKIPPED = "actions";

// flashChanges marks with data-flash each cell under list that changes, until
// its flash is over. A row that is added flashes nothing, and so does an age
// that only the clock writes.
export function flashChanges(list) {
  list.addEventListener("animationend", (event) => {
    if (event.animationName === "flash") event.target.closest("[data-flash]")?.removeAttribute("data-flash");
  });
  new MutationObserver((records) => {
    for (const { target } of records) {
      const element = target instanceof Element ? target : target.parentElement;
      const cell = !element.closest(".age") && element.closest("[data-cell]");
      if (!cell || cell.dataset.cell === SKIPPED) continue;
      // A cell that the screen does not show would flash when it shows again.
      // The chips have no box of their own.
      if ((cell.matches(".chips") ? cell.parentElement : cell).checkVisibility()) cell.setAttribute("data-flash", "");
    }
  }).observe(list, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ["class", "title"] });
}
