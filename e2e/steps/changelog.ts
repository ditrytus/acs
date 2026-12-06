import { execFile } from 'node:child_process';
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { cloneRepository, gitIn } from '../support/clone.ts';
import { repoRoot } from '../support/paths.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const execFileAsync = promisify(execFile);

const repoDocs = join(repoRoot, 'docs');
const outcomes = new WeakMap<World, CliOutcome>();

// check runs the changelog rule of the repository on a docs folder. It prints
// one line for each break of the rule. A file can give two lines.
function check(docs: string): Promise<CliOutcome> {
  return outcomeOf(execFileAsync('go', ['run', './internal/changelog/changelogcheck', docs], { cwd: repoRoot }));
}

// findingsAbout checks the docs folder of this repository and gives the
// findings that start with prefix.
async function findingsAbout(prefix: string): Promise<string[]> {
  const { code, stdout, stderr } = await check(repoDocs);
  const lines = stdout.split('\n').filter(Boolean);
  expect(code === 0 || lines.length > 0, stderr).toBe(true);
  return lines.filter((line) => line.startsWith(prefix));
}

// writeDocs makes a docs folder with the given files.
async function writeDocs(world: World, files: Record<string, string>): Promise<void> {
  const docs = await mkdtemp(join(tmpdir(), 'acs-e2e-docs-'));
  await mkdir(join(docs, 'changelog'));
  for (const [name, text] of Object.entries(files)) await writeFile(join(docs, name), text);
  world.noted.set('docs', docs);
}

Given('the changelog of this repository', async () => {});

Given('a changelog with an entry {string} that has no Adopt line', async ({ world }, heading: string) => {
  // The neighbours carry the line, so only the named entry can be reported.
  await writeDocs(world, {
    'CHANGELOG.md': [
      '# Changelog',
      '## T-0: the entry before', 'Adopt: nothing.',
      `## ${heading}`, 'Added: a change. The words Adopt: in the middle of a line do not count.',
      '## T-2: the entry after', 'Adopt: nothing.',
    ].join('\n\n'),
  });
});

Given('the changelog folder of this repository', async () => {
  const entries = (await readdir(join(repoDocs, 'changelog'))).filter((name) => name !== 'README.md');
  expect(entries, 'entry files in docs/changelog/').not.toEqual([]);
});

Given('a changelog folder with an entry file {string} that has no Adopt line', async ({ world }, name: string) => {
  await writeDocs(world, {
    'CHANGELOG.md': '# Changelog\n',
    'changelog/2026-11-30-T-0.md': '# T-0: the entry before\n\nAdopt: nothing.\n',
    [`changelog/${name}.md`]: '# T-1: a change\n\nAdded: a change.\n',
  });
});

When('the changelog check reads it', async ({ world }) => {
  const docs = world.noted.get('docs')!;
  outcomes.set(world, await check(docs));
  await rm(docs, { recursive: true });
});

Then('every entry has a line that says what a project adopts', async () => {
  expect(await findingsAbout('docs/CHANGELOG.md'), 'entries of docs/CHANGELOG.md that break the rule').toEqual([]);
});

Then('every entry file has a heading that names its task', async () => {
  expect((await findingsAbout('docs/changelog/')).filter((line) => line.includes('heading'))).toEqual([]);
});

Then('every entry file has a line that says what a project adopts', async () => {
  expect((await findingsAbout('docs/changelog/')).filter((line) => line.includes('Adopt:'))).toEqual([]);
});

Then('the check fails and names {string}', async ({ world }, name: string) => {
  const { code, stdout } = outcomes.get(world)!;
  expect(code).not.toBe(0);
  const lines = stdout.split('\n').filter(Boolean);
  expect(lines, stdout).toHaveLength(1);
  expect(lines[0]).toContain(name);
});

const firstEntry = 'docs/changelog/2026-12-01-E-1.md';
const secondEntry = 'docs/changelog/2026-12-01-E-2.md';

Given('a clone of the repository with two branches, each with a new entry file', async ({ world }) => {
  const clone = await cloneRepository();
  world.noted.set('clone', clone);
  const base = (await gitIn(clone, 'rev-parse', 'HEAD')).trim();
  expect(await readdir(join(clone, 'docs', 'changelog'))).toContain('README.md');
  for (const [branch, entry] of [['first', firstEntry], ['second', secondEntry]]) {
    await gitIn(clone, 'switch', '--quiet', '--create', branch, base);
    await writeFile(join(clone, entry), `# ${entry.slice(-6, -3)}: a change\n\nAdopt: nothing.\n`);
    await gitIn(clone, 'add', entry);
    await gitIn(clone, 'commit', '--quiet', '--message', branch);
  }
});

When('the second branch is rebased on the first', async ({ world }) => {
  const clone = world.noted.get('clone')!;
  const rebase = await gitIn(clone, 'rebase', 'first', 'second').then(() => 'done', (error: Error) => error.message);
  world.noted.set('rebase', rebase);
});

Then('the rebase ends with no conflict', async ({ world }) => {
  expect(world.noted.get('rebase')).toBe('done');
});

Then('the changelog folder holds both entry files', async ({ world }) => {
  const clone = world.noted.get('clone')!;
  const held = (await gitIn(clone, 'ls-files', 'docs/changelog')).split('\n');
  expect(held).toEqual(expect.arrayContaining([firstEntry, secondEntry]));
  await rm(clone, { recursive: true });
});

Given('a project that adopted an older version than the binary that runs', async ({ world }) => {
  // The binary that made the project is the one whose version it adopted.
  const { stdout } = await world.project.acs('version');
  world.noted.set('adopted', stdout.split('\n')[0].trim());
});

When('a session of that project runs a command', async ({ world }) => {
  const promptFile = join(world.project.dir, 'developer-prompt.md');
  const { stderr } = await world.project.nextAcsInSession('developer', promptFile, 'list');
  world.noted.set('notice', stderr);
});

Then('the notice names the changelog folder and the adopted version', async ({ world }) => {
  const adopted = world.noted.get('adopted')!;
  expect(world.noted.get('notice')).toContain(`since ${adopted}.`);
  expect(world.noted.get('notice')).toContain('Read the entries added to docs/changelog/');
});

async function adoptAt(world: World, time: string): Promise<void> {
  await world.project.acsAt(time, 'adopt', 'v-before');
  world.noted.set('adopted', 'v-before');
}

Given('a project that adopted a version older than the first file of the changelog folder', async ({ world }) => {
  await adoptAt(world, '2026-11-30T10:00:00Z');
});

Given('a project that adopted a version newer than the first file of the changelog folder', async ({ world }) => {
  await adoptAt(world, '2026-12-05T10:00:00Z');
});

When('a newer binary runs a command on the project', async ({ world }) => {
  const promptFile = join(world.project.dir, 'developer-prompt.md');
  const { stderr } = await world.project.nextAcsInSession('developer', promptFile, 'list');
  world.noted.set('notice', stderr);
});

Then('the notice names the changelog folder and the old changelog file', async ({ world }) => {
  const notice = world.noted.get('notice')!;
  expect(notice).toContain('docs/changelog/');
  expect(notice).toContain('docs/CHANGELOG.md');
});

Then('the notice names the changelog folder and not the old changelog file', async ({ world }) => {
  const notice = world.noted.get('notice')!;
  expect(notice).toContain('docs/changelog/');
  expect(notice).not.toContain('docs/CHANGELOG.md');
});

Given('the manual of the repository', async () => {});

When('its index is read', async ({ world }) => {
  world.noted.set('index', await readFile(join(repoDocs, 'README.md'), 'utf8'));
});

Then('it links the page that says how to list the changes since a version', async ({ world }) => {
  const index = world.noted.get('index')!;
  expect(index).toContain('(changelog/README.md)');
  expect(index).toContain('CHANGELOG.md');
});
