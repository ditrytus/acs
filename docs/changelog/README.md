# Changelog entries

Each change writes its entry as a file of its own in this folder. As a
result, two open pull requests do not edit the same line.

The name of the file is `YYYY-MM-DD-TASK.md`, with the date on which you write it.
The file has this format:

```markdown
# TASK: title

Changed: what is different now.

Adopt: what a project must change to continue to work with this version.
```

Write only one heading with this format and only one line that starts with
`Adopt:`. Write `Adopt: nothing.` when a project has nothing to change. A
unit test refuses a file that does not obey this rule.

## What is new since a version

A version is a commit. This command lists the entry files that were added
since the version that your project adopted:

```sh
git diff --name-only --diff-filter=A VERSION HEAD -- docs/changelog/ ':!docs/changelog/README.md'
```

If `VERSION` ends with `-dirty`, remove that suffix.

[`../CHANGELOG.md`](../CHANGELOG.md) holds the entries from the time before
this folder. If your version is from that time, also read the entries that
were added to that file:

```sh
git diff VERSION HEAD -- docs/CHANGELOG.md
```
