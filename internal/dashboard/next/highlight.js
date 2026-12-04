// The highlight of the relations of the row under the pointer. A row of the
// marks names in data-waits the tasks that it waits for.

const idsOf = (row) => row.dataset.waits?.split(" ") ?? [];

// createHighlight marks, in list, the rows that the row under the pointer waits
// for with data-rel="needed", those that wait for it with data-rel="waiting",
// and itself with data-rel="self". The function that it returns marks them
// again, after a drawing of the list. A row that is not shown takes no part.
export function createHighlight(list) {
  let over = null;
  function show() {
    const id = over?.dataset.task;
    const needed = new Set(over ? idsOf(over) : []);
    const rows = [...list.querySelectorAll("[data-task]")];
    const kinds = rows.map((row) => {
      if (row.hidden) return null;
      if (needed.has(row.dataset.task)) return "needed";
      return id && idsOf(row).includes(id) ? "waiting" : null;
    });
    const related = kinds.some(Boolean);
    list.classList.toggle("rel-on", related);
    rows.forEach((row, at) => {
      const kind = related ? (row === over ? "self" : kinds[at]) : null;
      if (row.getAttribute("data-rel") === kind) return;
      if (kind) row.setAttribute("data-rel", kind);
      else row.removeAttribute("data-rel");
    });
  }
  function point(row) {
    if (row === over) return;
    over = row;
    show();
  }
  list.addEventListener("pointerover", (event) => point(event.target.closest("[data-task]")));
  list.addEventListener("pointerleave", () => point(null));
  return () => {
    // A drawing can move another row under a pointer that does not move.
    if (over) over = list.querySelector("[data-task]:hover");
    show();
  };
}
