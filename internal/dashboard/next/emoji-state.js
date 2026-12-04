// The search of the emoji picker: which emoji the words keep, in which headed
// groups and in which order. Nothing here touches the page.

// folded returns text with no case, no accents and one kind of apostrophe, so
// that a human can type what the data holds with the keys that they have.
const folded = (text) => text.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "").replaceAll("’", "'");

// indexOf prepares the data of emoji.json for [search]. In that data, groups is
// the list of the headings, and emoji is a list of [char, name, keywords, group],
// where group is a place in groups.
export function indexOf({ groups, emoji }) {
  const index = groups.map((name) => ({ name, emoji: [] }));
  for (const [char, name, keywords, group] of emoji) {
    index[group].emoji.push({ char, name, named: folded(name), words: folded(`${name} ${keywords}`) });
  }
  return index.filter((group) => group.emoji.length);
}

// search returns the groups of index that have an emoji whose name or keywords
// hold every word of query, each with those emoji. In a group, an emoji whose
// name is the query comes first, then the emoji with every word in their name,
// then the others. The groups are in the order of their first emoji by the same
// rule. A query with no word returns every group and emoji in the order of the
// data.
export function search(index, query) {
  const words = folded(query).split(/\s+/).filter(Boolean);
  if (!words.length) return index;
  const typed = words.join(" ");
  const rank = (e) => (e.named === typed ? 0 : words.every((w) => e.named.includes(w)) ? 1 : 2);
  const found = [];
  for (const { name, emoji } of index) {
    const kept = emoji.filter((e) => words.every((w) => e.words.includes(w))).sort((a, b) => rank(a) - rank(b));
    if (kept.length) found.push({ name, emoji: kept });
  }
  return found.sort((a, b) => rank(a.emoji[0]) - rank(b.emoji[0]));
}
