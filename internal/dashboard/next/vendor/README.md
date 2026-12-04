Copied unchanged from the packages of the npm registry.

| File | Package and version | Path in the package | Licence |
|---|---|---|---|
| `preact.module.js` | [preact](https://www.npmjs.com/package/preact) 10.29.8 | `dist/preact.module.js` | MIT, `PREACT-LICENSE` |
| `hooks.module.js` | [preact](https://www.npmjs.com/package/preact) 10.29.8 | `hooks/dist/hooks.module.js` | MIT, `PREACT-LICENSE` |
| `htm.module.js` | [htm](https://www.npmjs.com/package/htm) 3.1.1 | `dist/htm.module.js` | Apache-2.0, `HTM-LICENSE` |

To check a file: `npm pack preact@10.29.8 htm@3.1.1` in an empty directory, extract, and compare with `cmp`.

## The emoji data

`../emoji.json` is the data of the emoji picker. It is made from the file `en/data.json` of the npm package [emojibase-data](https://www.npmjs.com/package/emojibase-data) 15.3.2 (MIT, `EMOJIBASE-LICENSE`), which takes the names and the keywords from the Unicode CLDR.

The file holds `groups`, the heading of each group by its number, and `emoji`, one `[emoji, name, keywords, group]` for each entry of `en/data.json` that has a group other than 2 (the parts of other emoji), in the order of `order`. `name` is `label`, and `keywords` is `tags` joined with a space.

The headings are written by hand: short forms of the group names in `en/messages.json`, in the same order (`Smileys` for `smileys & emotion`, `People` for `people & body`, then `Animals & nature` to `Flags` with a capital letter). The heading of group 2 (`components`) is empty, because that group is left out.
