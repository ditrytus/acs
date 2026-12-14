import { existsSync } from 'node:fs';
import { appendFile, chmod, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { gitIn, gitText as git, gitWithInput } from '../support/clone.ts';
import { outcomeOf, projectName, type CliOutcome } from '../support/project.ts';
import { checkOutcome } from './check.ts';
import { appendEvents, created } from './log.ts';
import { savedState } from './saved-state.ts';

const ref = `refs/acs/boards/${projectName}`;

// A held checkpoint is the outcome of a command that a scenario started and has not awaited.
const held = new WeakMap<World, { outcome: Promise<CliOutcome>; returned: boolean }>();

async function remoteRef(world: World): Promise<string> {
  return git(world.noted.get('remote')!, 'rev-parse', '-q', '--verify', ref).catch(() => '');
}

async function localRef(world: World): Promise<string> {
  return git(world.project.dir, 'rev-parse', ref);
}

// pushed waits until the remote holds the local checkpoint.
async function pushed(world: World): Promise<void> {
  const want = await localRef(world);
  for (let i = 0; i < 200 && (await remoteRef(world)) !== want; i++) await sleep(100);
  expect(await remoteRef(world)).toBe(want);
}

// makeRemote makes the project root a git repository whose remote origin is a
// bare repository with a pre-receive hook.
async function makeRemote(world: World, hook: string): Promise<void> {
  const root = await mkdtemp(join(tmpdir(), 'acs-e2e-remote-'));
  const remote = join(root, 'remote.git');
  await mkdir(remote);
  await git(remote, 'init', '-q', '--bare');
  await writeFile(join(remote, 'hooks', 'pre-receive'), `#!/bin/sh\n${hook}\n`);
  await chmod(join(remote, 'hooks', 'pre-receive'), 0o755);
  const dir = world.project.dir;
  await git(dir, 'init', '-q');
  // The acs process commits in this repository with the identity of its configuration.
  await git(dir, 'config', 'user.name', 'acs e2e');
  await git(dir, 'config', 'user.email', 'acs@e2e');
  await git(dir, 'remote', 'add', 'origin', remote);
  world.noted.set('remote', remote);
}

Given('a board whose remote answers a push slowly', async ({ world }) => {
  const gate = join(await mkdtemp(join(tmpdir(), 'acs-e2e-gate-')), 'release');
  await makeRemote(world, `n=0\nwhile [ ! -e '${gate}' ] && [ $n -lt 250 ]; do sleep 0.1; n=$((n+1)); done`);
  world.noted.set('gate', gate);
});

Given('a board whose remote refuses a push', async ({ world }) => {
  await makeRemote(world, 'echo refused >&2\nexit 1');
});

Given('a board whose remote has the last checkpoint', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  world.remember('First', await world.project.createTask('First'));
  await pushed(world);
});

Given('a board whose remote has an older checkpoint than the project', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  world.remember('First', await world.project.createTask('First'));
  await pushed(world);
  const older = await localRef(world);
  await world.project.createTask('Second');
  await pushed(world);
  await git(world.noted.get('remote')!, 'update-ref', ref, older);
});

When('the human edits the title of {string}', async ({ world }, title: string) => {
  const started = Date.now();
  await world.project.acs('edit', world.tasks.get(title)!, '--title', `${title} edited`);
  world.noted.set('elapsed', String(Date.now() - started));
});

When('the human edits the title of {string} twice', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acs('edit', id, '--title', `${title} once`);
  await world.project.acs('edit', id, '--title', `${title} twice`);
});

When('the push of that checkpoint has ended', async ({ world }) => {
  for (let i = 0; i < 200; i++) {
    const outcome = await world.project.acsOutcome('check');
    if (!(outcome.stdout + outcome.stderr).includes('is still running')) return;
    await sleep(100);
  }
  throw new Error('the push did not end');
});

When('the human starts acs checkpoint', async ({ world }) => {
  const entry = { outcome: outcomeOf(world.project.acs('checkpoint')), returned: false };
  void entry.outcome.then(() => (entry.returned = true));
  held.set(world, entry);
});

When('the remote answers', async ({ world }) => {
  await writeFile(world.noted.get('gate')!, '');
});

Then('it has not returned', async ({ world }) => {
  await sleep(1500);
  expect(held.get(world)!.returned).toBe(false);
});

Then('the command returns before the push ends', async ({ world }) => {
  expect(Number(world.noted.get('elapsed'))).toBeLessThan(10_000);
  expect(await remoteRef(world)).not.toBe(await localRef(world));
});

Then('the remote has the checkpoint of that edit after the push ends', async ({ world }) => {
  await writeFile(world.noted.get('gate')!, '');
  await pushed(world);
});

Then('the output says that the last push of a checkpoint failed', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.stdout + outcome.stderr).toContain('the last push of a checkpoint failed');
});

Then('the output says that the remote is behind and names the command that pushes', async ({ world }) => {
  const outcome = checkOutcome(world);
  const text = outcome.stdout + outcome.stderr;
  expect(text).toContain('the remote is behind');
  expect(text).toContain('acs checkpoint');
});

Then('the command ended after the push and says that the ref is pushed', async ({ world }) => {
  const outcome = await held.get(world)!.outcome;
  expect(outcome.code).toBe(0);
  expect(outcome.stdout).toContain('pushed to origin');
});

Then('the remote has the last checkpoint', async ({ world }) => {
  expect(await remoteRef(world)).toBe(await localRef(world));
});

const checkpointOutcomes = new WeakMap<World, CliOutcome>();

const logPath = (world: World) => join(world.project.dir, 'BOARD.log');
const linesOf = async (world: World) => (await readFile(logPath(world), 'utf8')).split('\n').length - 1;

// checkpoint makes a local checkpoint and notes how many lines of the log the
// checkpoint before it held.
async function checkpoint(world: World): Promise<CliOutcome> {
  const outcome = await outcomeOf(world.project.acs('checkpoint', '--push=false'));
  checkpointOutcomes.set(world, outcome);
  if (outcome.code === 0) {
    world.noted.set('lines before', world.noted.get('lines held') ?? '0');
    world.noted.set('lines held', String(await linesOf(world)));
  }
  return outcome;
}

// boardWithCheckpoint makes a checkpoint of a board. With lines, it pads the
// log to that many lines first.
async function boardWithCheckpoint(world: World, lines = 0): Promise<void> {
  const id = await world.project.createTask('First');
  world.remember('First', id);
  await world.project.initRepository();
  await world.project.appendConfig('checkpoint: off\n');
  if (lines > 0) await padLog(world, lines);
  const outcome = await checkpoint(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  world.noted.set('ref', (await gitIn(world.project.dir, 'rev-parse', ref)).trim());
}

Given('a board with a checkpoint', async ({ world }) => {
  await boardWithCheckpoint(world);
});

// earlierCheckpoint replaces the checkpoint of the board by the form that an
// earlier version made: the whole log as one blob named BOARD.log, in a commit
// that names no version.
async function earlierCheckpoint(world: World): Promise<void> {
  const dir = world.project.dir;
  const blob = (await gitIn(dir, 'hash-object', '-w', logPath(world))).trim();
  const tree = await gitWithInput(dir, `100644 blob ${blob}\tBOARD.log\n`, 'mktree');
  const earlier = (await gitIn(dir, 'commit-tree', tree, '-m', 'checkpoint: 1 events')).trim();
  await gitIn(dir, 'update-ref', ref, earlier);
  world.noted.set('ref', earlier);
}

Given('a board whose last checkpoint an earlier version of acs made', async ({ world }) => {
  await boardWithCheckpoint(world);
  await earlierCheckpoint(world);
});

Given('a board whose last checkpoint an earlier version of acs made, on its remote', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  await world.project.appendConfig('checkpoint: off\n');
  world.remember('First', await world.project.createTask('First'));
  await earlierCheckpoint(world);
  await gitIn(world.project.dir, 'push', '--quiet', 'origin', ref);
});

// padLog appends events to the log, as an earlier version of acs wrote them,
// until the log has lines lines.
async function padLog(world: World, lines: number): Promise<void> {
  const have = (await readFile(logPath(world), 'utf8')).trimEnd().split('\n').length;
  const events = [];
  for (let n = have + 1; n <= lines; n++) events.push(created(`E-${n}`, `task ${n}`));
  await appendEvents(world, events);
}

Given('a board with more than 4,096 events and a checkpoint', async ({ world }) => {
  await boardWithCheckpoint(world, 4200);
});

Given('a board with more than 4,096 events and a checkpoint on its remote', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  await world.project.appendConfig('checkpoint: off\n');
  world.remember('First', await world.project.createTask('First'));
  await padLog(world, 4200);
  const outcome = await world.project.acsOutcome('checkpoint');
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(await remoteRef(world)).toBe(await localRef(world));
});

When('the log of the board is lost', async ({ world }) => {
  world.noted.set('log', await readFile(logPath(world), 'utf8'));
  await rm(logPath(world));
  await rm(savedState(world), { force: true });
});

When('the human restores the board', async ({ world }) => {
  const outcome = await world.project.acsOutcome('restore');
  expect(outcome.code, outcome.stderr).toBe(0);
});

Then('the log is byte for byte what it was', async ({ world }) => {
  expect(await readFile(logPath(world), 'utf8')).toBe(world.noted.get('log'));
});

Given('a line of the log that the checkpoint holds is edited by hand', async ({ world }) => {
  const text = await readFile(logPath(world), 'utf8');
  expect(text).toContain('First');
  await writeFile(logPath(world), text.replace('First', 'Forst'));
});

When('the human makes a checkpoint', async ({ world }) => {
  await checkpoint(world);
});

Then('it refuses and says that the log does not continue the last checkpoint', async ({ world }) => {
  const outcome = checkpointOutcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('does not continue the last checkpoint');
});

Then('the checkpoint of the board is the one from before', async ({ world }) => {
  expect((await gitIn(world.project.dir, 'rev-parse', ref)).trim()).toBe(world.noted.get('ref'));
});

Then('the checkpoint holds the whole log', async ({ world }) => {
  const outcome = checkpointOutcomes.get(world)!;
  expect(outcome.code, outcome.stderr).toBe(0);
  expect((await partsOf(world, ref)).join('')).toBe(await readFile(logPath(world), 'utf8'));
});

Then('the checkpoint holds the whole log as parts', async ({ world }) => {
  const outcome = checkpointOutcomes.get(world)!;
  expect(outcome.code, outcome.stderr).toBe(0);
  const names = await treeOf(world, ref);
  expect(names.map(([, name]) => name)).not.toContain('BOARD.log');
  expect((await partsOf(world, ref)).join('')).toBe(await readFile(logPath(world), 'utf8'));
});

Then('its parent is the earlier checkpoint', async ({ world }) => {
  expect((await gitIn(world.project.dir, 'rev-parse', `${ref}^`)).trim()).toBe(world.noted.get('ref'));
});

Then('the checkpoint wrote one new part', async ({ world }) => {
  const before = new Set((await treeOf(world, `${ref}^`)).map(([id]) => id));
  const added = (await treeOf(world, ref)).filter(([id]) => !before.has(id));
  expect(added.length).toBe(1);
  expect((await treeOf(world, ref)).length).toBeGreaterThan(1);
});

// treeOf lists the object id and the name of each entry in the tree of a commit.
async function treeOf(world: World, commit: string): Promise<[string, string][]> {
  const out = await gitIn(world.project.dir, 'ls-tree', '--full-tree', commit);
  return out
    .trim()
    .split('\n')
    .map((line) => {
      const [header, name] = line.split('\t');
      return [header.split(' ')[2], name];
    });
}

// partsOf returns the content of each part in the tree of a commit.
async function partsOf(world: World, commit: string): Promise<string[]> {
  const parts: string[] = [];
  for (const [, name] of await treeOf(world, commit)) parts.push(await gitIn(world.project.dir, 'show', `${commit}:${name}`));
  return parts;
}

async function lastValidated(world: World): Promise<number> {
  const lines = (await readFile(world.project.checkpointValidatedFile, 'utf8')).trim().split('\n');
  return Number(lines[lines.length - 1]);
}

Then('it validated only the lines after the last checkpoint', async ({ world }) => {
  expect(await lastValidated(world)).toBe((await linesOf(world)) - Number(world.noted.get('lines before')));
});

Then('it validated the whole log', async ({ world }) => {
  expect(await lastValidated(world)).toBe(await linesOf(world));
});

// noteAfterCheckpoint appends an event that the last checkpoint lacks.
async function noteAfterCheckpoint(world: World): Promise<void> {
  await world.project.acs('note', world.tasks.get('First')!, 'after the checkpoint');
}

Given('a board that is not marked as a fixture, with a checkpoint', async ({ world }) => {
  await boardWithCheckpoint(world);
  await noteAfterCheckpoint(world);
  await world.project.unmarkFixture();
});

Given('a board that is not marked as a fixture, with a checkpoint that its remote lacks', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  await world.project.appendConfig('checkpoint: off\n');
  world.remember('First', await world.project.createTask('First'));
  await world.project.acs('checkpoint');
  world.noted.set('remote ref', await remoteRef(world));
  await noteAfterCheckpoint(world);
  await world.project.acs('checkpoint', '--push=false');
  await rm(join(world.project.dir, 'BOARD.push'), { force: true });
  await world.project.unmarkFixture();
});

Given('a board that is not marked as a fixture, whose log is lost and whose remote has a checkpoint', async ({ world }) => {
  await makeRemote(world, 'exit 0');
  await world.project.appendConfig('checkpoint: off\n');
  world.remember('First', await world.project.createTask('First'));
  await world.project.acs('checkpoint');
  await rm(logPath(world));
  await rm(savedState(world), { force: true });
  await world.project.unmarkFixture();
});

Given('a board that is not marked as a fixture, with a partial last line in its log', async ({ world }) => {
  world.remember('First', await world.project.createTask('First'));
  await appendFile(logPath(world), '{"seq":');
  world.noted.set('log', await readFile(logPath(world), 'utf8'));
  await world.project.unmarkFixture();
});

When('a development build is asked for a checkpoint of it', async ({ world }) => {
  checkpointOutcomes.set(world, await world.project.acsOutcome('checkpoint', '--push=false'));
});

When('a development build that may write to a live board is asked for a checkpoint of it', async ({ world }) => {
  checkpointOutcomes.set(world, await outcomeOf(world.project.acsWithEnv({ ACS_ALLOW_LIVE_BOARD: '1' }, 'checkpoint', '--push=false')));
});

When('a development build is asked to push the checkpoint of it', async ({ world }) => {
  checkpointOutcomes.set(world, await world.project.acsOutcome('checkpoint', '--push-only'));
});

When('a development build is asked to restore it', async ({ world }) => {
  checkpointOutcomes.set(world, await world.project.acsOutcome('restore'));
});

When('a development build is asked to repair it', async ({ world }) => {
  checkpointOutcomes.set(world, await world.project.acsOutcome('repair'));
});

Then('it refuses and says that a development build does not write to a board that is not a fixture', async ({ world }) => {
  const outcome = checkpointOutcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('a development build refuses to write to a board that is not a fixture');
});

Then('the remote of the board is as it was', async ({ world }) => {
  expect(await remoteRef(world)).toBe(world.noted.get('remote ref'));
});

Then('the board records no push', async ({ world }) => {
  expect(existsSync(join(world.project.dir, 'BOARD.push'))).toBe(false);
});

Then('the log of the board is still lost', async ({ world }) => {
  expect(existsSync(logPath(world))).toBe(false);
});

Then('the log keeps its partial line', async ({ world }) => {
  expect(await readFile(logPath(world), 'utf8')).toBe(world.noted.get('log'));
});
