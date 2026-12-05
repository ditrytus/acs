// The search boxes of the filter column: which blocks and options a text keeps.
// Nothing here touches the page, and nothing here changes the filters.

// A block has a box when it lists more options than this.
export const BOX_ABOVE = 8;

// needleOf returns the part of the typed text that a search looks for: "" for
// none. narrow and parts take it.
export const needleOf = (text) => text.trim();

export const hasBox = (block, folded) => block.listed && !folded && block.values.length > BOX_ABOVE;

// keptTexts returns the texts, a Map by facet, of the blocks that have a box,
// so that no box comes back with an old text.
export const keptTexts = (texts, blocks, folded) =>
  new Map(blocks.filter((b) => texts.has(b.facet) && hasBox(b, folded.includes(b.facet))).map((b) => [b.facet, texts.get(b.facet)]));

const matches = (label, needle) => label.toLowerCase().includes(needle.toLowerCase());

// parts cuts label at the first place that holds needle, in any case: before,
// the match, and after. With no match the label is all before.
export function parts(label, needle) {
  const at = needle ? label.toLowerCase().indexOf(needle.toLowerCase()) : -1;
  if (at < 0) return [label, "", ""];
  return [label.slice(0, at), label.slice(at, at + needle.length), label.slice(at + needle.length)];
}

// blockFinds tells how needle, from the box over the blocks, finds a block:
// "name" when the name of the block holds it, "options" when only options do,
// else null.
export function blockFinds({ name, values }, needle) {
  if (matches(name, needle)) return "name";
  return values.some((v) => matches(v.label, needle)) ? "options" : null;
}

// narrow returns the options of a block that needle keeps, and those that stay
// although it hides them: the ticked ones of a block whose filter is a list of
// values to keep, as after "only". In a block with no such filter most options
// are ticked, and they hide like the others.
export function narrow(options, needle, afterOnly) {
  return {
    found: options.filter((o) => matches(o.label, needle)),
    alsoTicked: afterOnly ? options.filter((o) => o.on && !matches(o.label, needle)) : [],
  };
}
