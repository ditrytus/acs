// A new event goes on top of a tab of the detail. This keeps what the human
// reads where it is.

// holdPlace scrolls region by as much as a change of its content moved the
// first item of the open tab that is in view: an element with data-seq. At the
// top of region nothing is held, so that a new item comes into view.
export function holdPlace(region) {
  let item = null;
  let at = 0;
  // placeOf is where element is in the content of region, at any scroll.
  const placeOf = (element) => element.getBoundingClientRect().top - region.getBoundingClientRect().top + region.scrollTop;
  const choose = () => {
    const under = region.querySelector(".d-tabs")?.getBoundingClientRect().bottom;
    item = [...region.querySelectorAll(".d-body [data-seq]")].find((e) => e.getBoundingClientRect().bottom > under) || null;
    if (item) at = placeOf(item);
  };
  region.addEventListener("scroll", choose, { passive: true });
  new MutationObserver(() => {
    if (item?.isConnected && region.scrollTop > 0) region.scrollTop += placeOf(item) - at;
    choose();
  }).observe(region, { childList: true, subtree: true });
}
