import { chmod, mkdir, mkdtemp, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { gitText as git } from '../support/clone.ts';
import { outcomeOf, projectName, type CliOutcome } from '../support/project.ts';
import { checkOutcome } from './check.ts';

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
