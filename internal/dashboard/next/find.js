// The search box of a block of the filter column: which options a text keeps.
// Nothing here touches the page, and nothing here changes the filters.

// A block has a box when it lists more options than this.
export const BOX_FROM = 8;

const plain = (text) => text.trim().toLowerCase();

const matches = (label, text) => label.toLowerCase().includes(plain(text));

// parts cuts label at the first place that holds text, in any case: before, the
// match, and after. With no match the label is all before.
export function parts(label, text) {
  const needle = plain(text);
  const at = needle ? label.toLowerCase().indexOf(needle) : -1;
  if (at < 0) return [label, "", ""];
  return [label.slice(0, at), label.slice(at, at + needle.length), label.slice(at + needle.length)];
}

// narrow returns the options of a block that text keeps, and those that stay
// although text hides them: the ticked ones of a block whose filter is a list
// of values to keep. In a block with no such filter most options are ticked,
// and they hide like the others.
export function narrow(options, text, keepsList) {
  return {
    found: options.filter((o) => matches(o.label, text)),
    ticked: keepsList ? options.filter((o) => o.on && !matches(o.label, text)) : [],
  };
}
