// A cell of a row flashes once when its content changes.

// The actions of a row are not its content.
const SKIPPED = "actions";

// flashChanges marks with data-flash each cell under list that changes, until
// its flash is over. A row that is added flashes nothing, and so does an age
// that only the clock writes.
export function flashChanges(list) {
  // A flash is cancelled when the screen stops showing its cell.
  const over = (event) => {
    if (event.animationName === "flash") event.target.closest("[data-flash]")?.removeAttribute("data-flash");
  };
  list.addEventListener("animationend", over);
  list.addEventListener("animationcancel", over);
  new MutationObserver((records) => {
    for (const { target } of records) {
      // A text node that was removed has no parent.
      const element = target instanceof Element ? target : target.parentElement;
      const cell = !element?.closest(".age") && element?.closest("[data-cell]");
      if (cell && cell.dataset.cell !== SKIPPED) flash(cell);
    }
  }).observe(list, { subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ["class", "title"] });
}

function flash(cell) {
  const chips = cell.matches(".chips");
  // Chips that are all gone have nothing to flash.
  if (chips && !cell.firstElementChild) {
    cell.removeAttribute("data-flash");
    return;
  }
  // A cell that the screen does not show would flash when it shows again. The
  // chips cell has no size of its own: its parent tells if it shows.
  if (!(chips ? cell.parentElement : cell).checkVisibility()) return;
  // A cell that still flashes starts again.
  for (const animation of cell.getAnimations({ subtree: true })) {
    if (animation.animationName === "flash") animation.currentTime = 0;
  }
  cell.setAttribute("data-flash", "");
}
