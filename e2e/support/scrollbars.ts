// scrollbarWidth is the room, in pixels, that each scrollbar of a page of the
// suite takes, the same on every machine.
export const scrollbarWidth = 15;

// classicScrollbars runs in the page, before its own scripts. It adds the style
// as a constructed sheet, which leaves the document as the dashboard made it.
export function classicScrollbars(width: number): void {
  const sheet = new CSSStyleSheet();
  sheet.replaceSync(`::-webkit-scrollbar { width: ${width}px; height: ${width}px }`);
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet];
}
