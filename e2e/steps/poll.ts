import { existsSync } from 'node:fs';
import { readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { confirmingPointers } from './pointers.ts';

// The least interval that acs wait --poll accepts.
const interval = 30_000;

interface Poll {
  outcome: Promise<CliOutcome>;
  kill: () => void;
  tookMs?: number;
}

const polls = new WeakMap<World, Poll>();
const lastPasses = new WeakMap<World, string>();
// The tasks whose probes are still running when "the board is polled" ends.
const slowProbes = new WeakMap<World, string>();
// When the trigger of a task started to fire during a wait.
const fired = new WeakMap<World, number>();

const id = (world: World, title: string) => world.tasks.get(title)!;

export const file = (world: World, name: string) => join(world.project.dir, name);

export async function probeRuns(world: World, task: string): Promise<number> {
  const path = file(world, `probed-${task}`);
  return existsSync(path) ? (await readFile(path, 'utf8')).split('\n').length - 1 : 0;
}

export function pollOutcome(world: World): Promise<CliOutcome> {
  return polls.get(world)!.outcome;
}

export const lastPass = async (world: World) => (await world.project.acsOutcome('poll', '--last')).stdout;

// A poll of a task with a slow probe stays open, so that a later step can act
// while the probe runs.
When('the board is polled', async ({ world }) => {
  const started = Date.now();
  const { running, kill } = world.project.start(['poll']);
  const poll: Poll = { outcome: outcomeOf(running), kill };
  polls.set(world, poll);
  const slow = slowProbes.get(world);
  if (slow) {
    await expect.poll(() => probeRuns(world, slow)).toBe(1);
    return;
  }
  await (world.project.usesFakeCmux() ? confirmingPointers(world, () => poll.outcome) : poll.outcome);
  poll.tookMs = Date.now() - started;
});

Given(/^(\d+) tasks in human-review whose probes each take (\d+) seconds and do not fire$/, async ({ world }, count: string, seconds: string) => {
  for (let i = 1; i <= Number(count); i++) {
    await createTaskIn(world, `Task ${i}`, 'human-review');
    await writeFile(file(world, `delay-${world.current}`), String(seconds));
  }
});

Given(/^a task "([^"]*)" in human-review whose trigger (?:for a conflict )?does not fire(?: yet)?$/, async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
});

Given('a task {string} in human-review whose probe takes {int} seconds and fires', async ({ world }, title: string, seconds: number) => {
  await createTaskIn(world, title, 'human-review');
  await writeFile(file(world, `conflict-${world.current}`), '');
  await writeFile(file(world, `delay-${world.current}`), String(seconds));
  await writeFile(file(world, `hold-${world.current}`), '');
  slowProbes.set(world, world.current);
});

Given('a task {string} in human-review whose probe takes {int} seconds', async ({ world }, title: string, seconds: number) => {
  await createTaskIn(world, title, 'human-review');
  await writeFile(file(world, `delay-${world.current}`), String(seconds));
  slowProbes.set(world, world.current);
});

Given('the coordinator waits and polls', async ({ world }) => {
  // A second task, for a different actor to write on.
  await createTaskIn(world, 'Other', 'human-review');
  const after = String(await world.project.lastSequence());
  // The probe of a task whose trigger fires is held, so that the first pass
  // stays open until a later step.
  const firing = [...world.tasks.values()].filter((task) => existsSync(file(world, `conflict-${task}`)));
  for (const task of firing) await writeFile(file(world, `hold-${task}`), '');
  void outcomeOf(world.project.startAsWithEnv({ ACS_FIXTURE_WAIT_TRACE: file(world, trace) },
    'coordinator', '', 'wait', '--after', after, '--poll', `${interval / 1000}s`, '--timeout', '2m'));
  for (const task of firing) await expect.poll(() => probeRuns(world, task), { timeout: 20_000 }).toBe(1);
  if (firing.length === 0) await expect.poll(() => lastPass(world), { timeout: 20_000 }).toMatch(/, ended /);
});

// The file to which a wait adds, in each turn, the number of whole reads of
// the log that its process has made.
const trace = 'wait-trace';

async function turns(world: World): Promise<number[]> {
  const lines = await readFile(file(world, trace), 'utf8').catch(() => '');
  return lines.split('\n').filter(Boolean).map(Number);
}

Given('a board with a long log and a task {string} in human-review whose trigger does not fire', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await world.project.lengthenLog(world.current, 2000);
});

When('a pass runs', async ({ world }) => {
  await expect.poll(() => probeRuns(world, id(world, 'First')), { timeout: interval + 15_000 }).toBe(2);
  await expect.poll(() => lastPass(world)).toMatch(/, ended /);
  const seen = (await turns(world)).length;
  await expect.poll(async () => (await turns(world)).length, { timeout: 15_000 }).toBeGreaterThan(seen);
});

Then('the pass read no event of the log again', async ({ world }) => {
  // The one read is the first read of the wait.
  expect([...new Set(await turns(world))]).toEqual([1]);
});

When('the human moves {string} just before the pass makes its move', async ({ world }, title: string) => {
  await world.project.acs('move', id(world, title), 'done');
  await rm(file(world, `hold-${id(world, title)}`));
});

When('the trigger of {string} starts to fire', async ({ world }, title: string) => {
  // The probe is held, so that its pass stays open until a later step.
  await writeFile(file(world, `hold-${id(world, title)}`), '');
  await writeFile(file(world, `conflict-${id(world, title)}`), '');
  fired.set(world, Date.now());
});

When('a developer writes a note on another task during the next pass', async ({ world }) => {
  const first = id(world, 'First');
  const other = id(world, 'Other');
  await expect.poll(() => probeRuns(world, first), { timeout: interval + 15_000, intervals: [100] }).toBe(2);
  await world.project.acsAs('developer', other, 'note', other, 'a note during a pass');
  expect((await world.project.show(first)).status).toBe('human-review');
  await rm(file(world, `hold-${first}`));
});

Then('{string} is in in-development within the interval and one pass', async ({ world }, title: string) => {
  await expect.poll(async () => (await world.project.show(id(world, title))).status, { timeout: 20_000 }).toBe('in-development');
  const movedAfter = Date.now() - fired.get(world)!;
  await expect.poll(() => lastPass(world)).toMatch(/^poll: .* 1 move, /m);
  const pass = Number(/^poll: .* in ([0-9.]+)s, /m.exec(await lastPass(world))![1]) * 1000;
  // The margin is for a loaded machine.
  expect(movedAfter).toBeLessThan(interval + pass + 15_000);
});

When('the human asks for the last pass', async ({ world }) => {
  const { code, stdout, stderr } = await world.project.acsOutcome('poll', '--last');
  expect(code, stderr).toBe(0);
  lastPasses.set(world, stdout);
});

When('the human moves {string} while the probe runs', async ({ world }, title: string) => {
  await world.project.acs('move', id(world, title), 'done');
  await rm(file(world, `hold-${id(world, title)}`));
});

When('the poll is ended after {int} second(s)', async ({ world }, seconds: number) => {
  await sleep(seconds * 1000);
  polls.get(world)!.kill();
  await pollOutcome(world);
});

Then('the pass ends in less than {int} seconds', async ({ world }, seconds: number) => {
  expect((await pollOutcome(world)).code).toBe(0);
  expect(polls.get(world)!.tookMs).toBeLessThan(seconds * 1000);
});

Then('the poll says that it ran {int} probes and moved nothing', async ({ world }, probes: number) => {
  expect((await pollOutcome(world)).stdout).toMatch(new RegExp(`^poll: ${probes} probes in [0-9.]+s, 0 moves, `, 'm'));
});

const time = String.raw`\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ`;

Then('the answer says when the pass started and ended, and that it ran {int} probe', async ({ world }, probes: number) => {
  const answer = lastPasses.get(world)!;
  expect(answer).toMatch(new RegExp(`started ${time}, ended ${time} \\(\\w+ ago\\)`));
  expect(answer).toMatch(new RegExp(`^poll: ${probes} probe in `, 'm'));
});

Then('the answer names a pass that the wait ran', async ({ world }) => {
  expect(lastPasses.get(world)).toMatch(/^last pass: acs wait --poll, started /m);
});

Then('the poll says that {int} move waits for room, and names {string} and the limit in-flight', async ({ world }, count: number, title: string) => {
  const { stdout } = await pollOutcome(world);
  expect(stdout).toContain(`${count} move waits for room`);
  expect(stdout).toMatch(new RegExp(`^${id(world, title)}: waits for room: .*limit in-flight is full`, 'm'));
});

Then('the poll reports no error', async ({ world }) => {
  const outcome = await pollOutcome(world);
  expect(outcome.code).toBe(0);
  expect(outcome.stderr).toBe('');
});

Then('the pass makes no move for {string}', async ({ world }, title: string) => {
  if (polls.has(world)) {
    const outcome = await pollOutcome(world);
    expect(outcome.code, outcome.stderr).toBe(0);
    expect(outcome.stderr).toBe('');
    expect(outcome.stdout).toMatch(/^poll: 1 probe in [0-9.]+s, 0 moves, 0 errors, /m);
  } else {
    // The pass of a wait, which also probes the second task of the wait.
    await expect.poll(() => lastPass(world), { timeout: 20_000 }).toMatch(/^poll: 2 probes in [0-9.]+s, 0 moves, 0 errors, /m);
  }
  expect((await world.project.show(id(world, title))).status).toBe('done');
  expect(await lastPass(world)).toMatch(new RegExp(`^${id(world, title)}: not moved: .*the task changed status after the pass read it$`, 'm'));
});

Then('the answer says that the pass did not end', async ({ world }) => {
  expect(lastPasses.get(world)).toContain('did not end');
});
