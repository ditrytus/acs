# Changelog entries

The entries up to 2026-12-01 are in [`../CHANGELOG.md`](../CHANGELOG.md). They go on here, one file for each task.

Each change writes its entry as a file of its own in this folder. As a
result, two open pull requests do not edit the same line.

The name of the file is `YYYY-MM-DD-TASK.md`, with the date on which you
write it. The file has this format:

```markdown
# TASK: title

Changed: what is different now.

Adopt: what a project must change to continue to work with this version.
```

Write only one heading with this format and only one line that starts with
`Adopt: `, with text after it. Write `Adopt: nothing.` when a project has
nothing to change. A unit test refuses a file that does not obey this rule.

## What is new between two versions

A version is a commit of this repository. `ADOPTED` is the version that your
project adopted, and `INSTALLED` is the first line of `acs version`. If a
version ends with `-dirty`, remove that suffix. Run both commands in a clone
that holds the two versions.

This command lists the entry files that were added between the two:

```sh
git diff --name-only --diff-filter=A ADOPTED INSTALLED -- docs/changelog/ ':!docs/changelog/README.md'
```

[`../CHANGELOG.md`](../CHANGELOG.md) holds the entries from the time before
this folder. This command shows the entries that were added to that file
between the two versions:

```sh
git diff ADOPTED INSTALLED -- docs/CHANGELOG.md
```
