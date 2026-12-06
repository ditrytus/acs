// The keyboard focus of the page. An action by keyboard must not leave it on
// the body. When what has it leaves the page, hides or turns off, the focus
// goes to what replaced it, to what opened its box or menu, or to the selected
// row. A control needs no code of its own for this.

// A box or a menu, which gives the focus back to what opened it.
const OVERLAYS = ".act-box, .act-menu, .vmenu, .vedit, .emoji-picker, .roles-list";

const ROW = ".row[data-task]";

// What can have the focus. A row and the list can only get it from here.
const FOCUSABLE = "button, a[href], input, select, textarea, summary, [tabindex]";

// The areas of the list, where no other row takes the place of a lost one.
const LIST_AREAS = "#list, #listbox, #main";

// What marks the current one of a set of controls.
const CURRENT = '[aria-current="true"], [aria-selected="true"]';

// The keys that act, after which a focus on the body goes to the list.
const ACTING = /^(Enter| |Escape|[jk\[1-9])$/;

// Whether the last input was a key. The pointer moves no focus here.
let byKey = false;

// Whether that key was Tab, which can take the focus out of the page.
let byTab = false;

// What has the focus, or had it before it was lost.
let held = null;

const shows = (el) => el.checkVisibility({ visibilityProperty: true });

const usable = (el) => el.isConnected && el.matches(`${FOCUSABLE}, ${ROW}, #list`) && !el.matches(":disabled") && shows(el);

// signature names a control, so that the one drawn in its place is found.
function signature(el) {
  const names = [...el.attributes].filter((a) => a.name.startsWith("data-") || a.name === "role" || a.name === "aria-label").map((a) => `${a.name}=${a.value}`);
  return `${el.tagName} ${names.length ? names.sort().join(" ") : el.textContent.trim()}`;
}

// record returns what the page needs to find a successor of el after el is
// gone: its ancestors, its signature and, in a box or a menu, what opened it.
function record(el) {
  const ancestors = [];
  for (let at = el.parentElement; at && at !== document.body; at = at.parentElement) ancestors.push(at);
  const overlay = el.closest(OVERLAYS);
  let opener = null;
  // The focus that moves inside an overlay, or from a menu to the box that it
  // opens, keeps the first opener.
  if (overlay) opener = held?.overlay ? held.opener : held;
  return { el, ancestors, signature: signature(el), overlay, opener };
}

// successor returns what takes the place of the control of rec, or null.
function successor(rec) {
  if (usable(rec.el)) return rec.el;
  for (const node of rec.ancestors) {
    if (!node.isConnected) continue;
    if (node.matches(ROW)) return usable(node) ? node : null;
    if (node.matches(LIST_AREAS)) return null;
    const inside = [...node.querySelectorAll(FOCUSABLE)].filter(usable);
    const found = inside.find((el) => signature(el) === rec.signature) ?? inside.find((el) => el.matches(CURRENT)) ?? inside[0];
    if (found) return found;
  }
  return null;
}

// home returns the selected row, or what stands for it when it does not show.
function home() {
  const places = [`${ROW}[data-selected]`, '[data-region="detail"] [role="tab"][aria-selected="true"]', "#list", "#lefttog"];
  return places.map((place) => document.querySelector(place)).find((el) => el && shows(el));
}

// land gives el the focus. A row and the list have a tabindex only while they
// have the focus, so that the pointer and Tab do not find them.
function land(el) {
  if (!el) return;
  if (!el.matches(FOCUSABLE)) {
    el.tabIndex = -1;
    const left = () =>
      setTimeout(() => {
        // A window that loses the focus leaves it on its element.
        if (document.activeElement === el) return;
        el.removeAttribute("tabindex");
        el.removeEventListener("focusout", left);
      });
    el.addEventListener("focusout", left);
  }
  el.focus();
}

// leaveFocus takes the focus from el, a control that gives the keys back to the
// list. After a key, the focus goes to the selected row or to the list.
export function leaveFocus(el) {
  el.blur();
  if (byKey) land(home());
}

// restore brings back a focus that a change of the page took.
function restore() {
  const at = document.activeElement;
  if (!byKey || !held || (at && at !== document.body && usable(at))) return;
  if (byTab && usable(held.el)) return;
  const closed = held.overlay && !(held.overlay.isConnected && shows(held.overlay));
  const from = closed ? held.opener : held;
  land((from && successor(from)) || home());
}

// settle follows a key: a focus on the body goes to the selected row or the
// list, and the focus of a row goes with the selection.
function settle(event) {
  if (!ACTING.test(event.key)) return;
  const at = document.activeElement;
  if (!at || at === document.body) land(home());
  else if (at.matches(ROW) && !at.hasAttribute("data-selected")) land(home());
}

// installFocus starts to keep the focus. It must be called before the page
// installs its own key handlers.
export function installFocus() {
  window.addEventListener(
    "keydown",
    (event) => {
      byKey = true;
      byTab = event.key === "Tab";
    },
    true,
  );
  window.addEventListener(
    "pointerdown",
    () => {
      byKey = false;
      held = null;
    },
    true,
  );
  document.addEventListener("focusin", (event) => {
    held = record(event.target);
  });
  document.addEventListener("keyup", settle);
  new MutationObserver(restore).observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: ["class", "disabled", "hidden"],
  });
}
