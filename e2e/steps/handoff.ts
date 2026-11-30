import { expect } from '@playwright/test';
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// A ForcedSpawn is an acs spawn --force-new that a step started and that has
// not finished yet.
interface ForcedSpawn {
  done: Promise<string>;
  finished: boolean;
  tabsBefore: number;
}

const forced = new WeakMap<World, ForcedSpawn>();

async function keys(world: World): Promise<string[][]> {
  return (await world.project.cmuxCalls()).filter(([command]) => command === 'send-key');
}

async function sends(world: World): Promise<string[][]> {
  return (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
}

async function waitFor(check: () => Promise<boolean>, what: string, tries = 100): Promise<void> {
  for (let i = 0; i < tries; i++) {
    if (await check()) return;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  throw new Error(`timed out waiting for ${what}`);
}

When('the human runs acs spawn on it with --force-new and --handoff-timeout {word}', async ({ world }, timeout: string) => {
  const tabsBefore = await world.project.tabsOpened();
  const run: ForcedSpawn = { finished: false, tabsBefore, done: Promise.resolve('') };
  run.done = world.project
    .acs('spawn', world.current, '--force-new', '--handoff-timeout', timeout)
    .then(({ stdout, stderr }) => stdout + stderr)
    .finally(() => (run.finished = true));
  run.done.catch(() => {});
  forced.set(world, run);
});

When('the human runs acs spawn on it with --force-new', async ({ world }) => {
  const tabsBefore = await world.project.tabsOpened();
  const { stdout, stderr } = await world.project.acs('spawn', world.current, '--force-new');
  world.noted.set('output', stdout + stderr);
  world.noted.set('tabs before', String(tabsBefore));
});

When('the session starts a turn with the request', async ({ world }) => {
  await waitFor(async () => (await sends(world)).length > 0, 'the request');
  await world.project.recordTurnStart('developer', world.current, (await sends(world))[0].at(-1)!);
});

When('no turn starts in that session', async ({ world }) => {
  await waitFor(async () => (await sends(world)).length > 0, 'the request');
});

When('a session.waiting of that session is logged after the request', async ({ world }) => {
  await waitFor(async () => (await sends(world)).length > 0, 'the request');
  await world.project.recordTurnStart('developer', world.current, (await sends(world))[0].at(-1)!);
  await world.project.recordWaiting('developer', world.current);
  await forced.get(world)!.done;
});

When('a handoff: note and then a session.stopped of that session are logged', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'note', world.current, 'handoff: tried X, next Y');
  await world.project.recordTurnStop('developer', world.current);
});

Then("the fake cmux received one send to that session's tab that names {string} and the task", async ({ world }, text: string) => {
  await waitFor(async () => (await sends(world)).length > 0, 'the request');
  const all = await sends(world);
  expect(all).toHaveLength(1);
  expect(all[0].at(-1)).toContain(text);
  expect(all[0].at(-1)).toContain(world.current);
});

Then("the fake cmux received one send to that session's tab that tells it to start from acs show of the task", async ({ world }) => {
  await waitFor(async () => (await sends(world)).length > 0, 'the request');
  const all = await sends(world);
  expect(all).toHaveLength(1);
  expect(all[0].at(-1)).toContain(`Start from \`acs show ${world.current}\`: take the status from its status line, not from your memory.`);
});

Then('the replacement does not start before a session.stopped of that session is logged', async ({ world }) => {
  await new Promise((resolve) => setTimeout(resolve, 600));
  const run = forced.get(world)!;
  expect(run.finished).toBe(false);
  expect(await world.project.tabsOpened()).toBe(run.tabsBefore);
});

async function firstMessages(world: World): Promise<string> {
  const dir = join(world.project.dir, 'prompts');
  const files = (await readdir(dir)).filter((f) => f.endsWith('.sh'));
  return (await Promise.all(files.map((f) => readFile(join(dir, f), 'utf8')))).join('\n');
}

Then("the replacement starts, and its first message names the note's sequence", async ({ world }) => {
  await forced.get(world)!.done;
  expect(await firstMessages(world)).toMatch(/handoff note, sequence \d+/);
});

Then('the replacement starts after the timeout, and its first message says that no handoff note came', async ({ world }) => {
  await forced.get(world)!.done;
  expect(await firstMessages(world)).toContain('No handoff note came within 1s');
});

Then('the replacement starts', async ({ world }) => {
  await forced.get(world)!.done;
  expect(await world.project.tabsOpened()).toBeGreaterThan(forced.get(world)!.tabsBefore);
});

Then('the fake cmux received no send, and the replacement starts at once', async ({ world }) => {
  expect(await sends(world)).toHaveLength(0);
  expect(await world.project.tabsOpened()).toBeGreaterThan(Number(world.noted.get('tabs before')));
});

Then('the fake cmux received a send-key enter twice on that tab', async ({ world }) => {
  await waitFor(async () => (await keys(world)).length >= 2, 'the nudge', 300);
  const all = await keys(world);
  expect(all).toHaveLength(2);
  const tab = (await sends(world))[0];
  for (const call of all) {
    expect(call.at(-1)).toBe('enter');
    expect(call[call.indexOf('--surface') + 1]).toBe(tab[tab.indexOf('--surface') + 1]);
  }
});

Then('the replacement starts well within the timeout, and its first message says that the session did not take the request', async ({ world }) => {
  const started = Date.now();
  await forced.get(world)!.done;
  expect(Date.now() - started).toBeLessThan(60_000);
  expect(await firstMessages(world)).toContain('did not take the handoff request');
});
