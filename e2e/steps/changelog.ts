import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { entriesWithoutAdopt } from '../support/changelog.ts';
import { repoRoot } from '../support/paths.ts';

const changelogs = new WeakMap<World, string>();
const findings = new WeakMap<World, string[]>();

Given('the changelog of this repository', async ({ world }) => {
  changelogs.set(world, await readFile(join(repoRoot, 'docs', 'CHANGELOG.md'), 'utf8'));
});

Given('a changelog with an entry {string} that has no Adopt line', async ({ world }, heading: string) => {
  // The neighbours carry the line, so only the named entry can be reported.
  changelogs.set(world, [
    '# Changelog',
    '## T-0: the entry before', 'Adopt: nothing.',
    `## ${heading}`, 'Added: a change. The words Adopt: in the middle of a line do not count.',
    '## T-2: the entry after', 'Adopt: nothing.',
  ].join('\n\n'));
});

When('the changelog check reads it', async ({ world }) => {
  findings.set(world, entriesWithoutAdopt(changelogs.get(world)!));
});

Then('every entry has a line that says what a project adopts', async ({ world }) => {
  expect(entriesWithoutAdopt(changelogs.get(world)!), 'entries of docs/CHANGELOG.md with no "Adopt:" line').toEqual([]);
});

Then('the check fails and names {string}', async ({ world }, heading: string) => {
  expect(findings.get(world)).toEqual([`## ${heading}`]);
});
