import { expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { backgroundCommand, developerInTurn } from './turns.ts';

// The settle time leaves a loaded machine several seconds to write the
// hand-over after the pause below.
const settle = '15s';

// A wait reads the log every 2 seconds, so after this pause a wait that runs
// has read the stop.
const longerThanOneRead = 3000;
// The settle time of a scenario is 15 seconds; this pause is longer, so the
// window that the settle time opened has ended after it.
const longerThanSettle = 20000;

// A wait that the unblock woke at once ends within a few seconds of it. A wait
// that holds its own window ends 15 seconds or more after it.
const atLeastAfterUnblock = 10000;

interface RunningWait {
  outcome: Promise<CliOutcome>;
  ended: boolean;
  endedAt?: number;
}

const waits = new WeakMap<World, RunningWait>();

const traces = new WeakMap<World, string>();

async function startCoordinatorWait(world: World, settleTime: string): Promise<void> {
  const after = String(await world.project.lastSequence());
  const trace = join(world.project.dir, 'wait-trace');
  traces.set(world, trace);
  const outcome = outcomeOf(world.project.startAsWithEnv({ ACS_FIXTURE_WAIT_TRACE: trace },
    'coordinator', '', 'wait', '--after', after, '--settle', settleTime, '--timeout', '60s'));
  const wait: RunningWait = { outcome, ended: false };
  void outcome.then(() => {
    wait.ended = true;
    wait.endedAt = Date.now();
  });
  waits.set(world, wait);
}

Given('the coordinator waits with a settle time', async ({ world }) => {
  await startCoordinatorWait(world, settle);
});

When('the developer session stops its turn', async ({ world }) => {
  await world.project.recordTurnStop('developer', world.current);
});

When('the developer hands {string} over inside the settle time', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await new Promise((resolve) => setTimeout(resolve, longerThanOneRead));
  expect(waits.get(world)!.ended, 'the wait ended on the stop alone').toBe(false);
  await world.project.acsAs('developer', id, 'move', id, 'review');
});

Then('the wait ends once', async ({ world }) => {
  const { code, stdout } = await waits.get(world)!.outcome;
  expect(code).toBe(0);
  expect(stdout.match(/^next: /gm)).toHaveLength(1);
});

Then('it prints the stop and the move together', async ({ world }) => {
  const { stdout } = await waits.get(world)!.outcome;
  expect(stdout).toContain(`developer finished a turn on **${world.current}**`);
  expect(stdout).toContain(`developer moved **${world.current}** in-development → review`);
});

Given('the coordinator waits on the board', async ({ world }) => {
  await startCoordinatorWait(world, '0');
  await new Promise((resolve) => setTimeout(resolve, longerThanOneRead));
});

When('a workflow is added to the profile', async ({ world }) => {
  await world.project.addWorkflow('extra', 'extra');
});

When('a task is created in that workflow', async ({ world }) => {
  world.remember('Extra', await world.project.createTask('Extra', { type: 'extra' }));
});

Then('the wait does not end with an error', async ({ world }) => {
  const { code, stderr } = await waits.get(world)!.outcome;
  expect(code, stderr).toBe(0);
});

Then('the wait reports the new task', async ({ world }) => {
  const { stdout } = await waits.get(world)!.outcome;
  expect(stdout).toContain(`created **${world.current}**`);
});

When('the coordinator blocks {string} after the wait has read the stop', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await new Promise((resolve) => setTimeout(resolve, longerThanOneRead));
  await world.project.acsAs('coordinator', id, 'move', id, 'blocked');
});

When('the settle time ends', async () => {
  await new Promise((resolve) => setTimeout(resolve, longerThanSettle));
});

Then('the wait has not ended', async ({ world }) => {
  expect(waits.get(world)!.ended, 'the wait ended').toBe(false);
});

const unblockedAt = new WeakMap<World, number>();

When('the human unblocks {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acs('move', id, 'in-development');
  unblockedAt.set(world, Date.now());
});

Then('the wait ends on the unblock, after its own settle time', async ({ world }) => {
  const wait = waits.get(world)!;
  const { code, stdout } = await wait.outcome;
  expect(code).toBe(0);
  expect(stdout).toContain(`human moved **${world.current}** blocked → in-development`);
  expect(wait.endedAt! - unblockedAt.get(world)!).toBeGreaterThanOrEqual(atLeastAfterUnblock);
});

// endedLongAgo makes a task in development whose developer ended its turn 30
// minutes ago, with background as the background work that the harness lists.
async function endedLongAgo(world: World, title: string, background: object[]): Promise<void> {
  const at = new Date(Date.now() - 30 * 60_000).toISOString();
  await developerInTurn(world, title, at);
  const input = { background_tasks: background, session_crons: [] };
  await world.project.recordTurnStop('developer', world.tasks.get(title)!, input, { ACS_FIXTURE_NOW: at });
}

Given('a task {string} whose developer ended its turn long ago with a background command running', async ({ world }, title: string) => {
  await endedLongAgo(world, title, [backgroundCommand]);
});

Given('a task {string} whose developer ended its turn long ago with nothing running', async ({ world }, title: string) => {
  await endedLongAgo(world, title, []);
});

const staleReports = new WeakMap<World, string>();

When('the coordinator reads the stale report', async ({ world }) => {
  const { stdout } = await world.project.acsAs('coordinator', '', 'list', '--stale');
  staleReports.set(world, stdout);
});

const silentLine = (world: World, title: string) => new RegExp(`^stale: ${world.tasks.get(title)} .*silent`, 'm');

Then('{string} is not silent, and the report says that a background command runs', async ({ world }, title: string) => {
  const report = staleReports.get(world)!;
  expect(report).not.toMatch(silentLine(world, title));
  expect(report).toMatch(new RegExp(`^background: ${world.tasks.get(title)} .*, a background command runs \\("${backgroundCommand.command}"\\)$`, 'm'));
});

Then('{string} is silent', async ({ world }, title: string) => {
  expect(staleReports.get(world)!).toMatch(silentLine(world, title));
});

// turns returns, for each turn that the wait finished, the number of whole
// reads of the log that its process had made by then.
async function turns(world: World): Promise<number[]> {
  const trace = await readFile(traces.get(world)!, 'utf8').catch(() => '');
  return trace.split('\n').filter(Boolean).map(Number);
}

async function untilTurns(world: World, count: number): Promise<number[]> {
  await expect.poll(async () => (await turns(world)).length, { timeout: 40000 }).toBeGreaterThanOrEqual(count);
  return turns(world);
}

Given('a board with a long log', async ({ world }) => {
  world.current = await world.project.createTask('Long');
  await world.project.acs('move', world.current, 'new');
  await world.project.acs('move', world.current, 'in-development');
  await world.project.lengthenLog(world.current, 2000);
});

Given('the coordinator waits', async ({ world }) => {
  await startCoordinatorWait(world, '0');
  await untilTurns(world, 1);
});

Given('the coordinator waits through three quiet turns', async ({ world }) => {
  await startCoordinatorWait(world, '0');
  await untilTurns(world, 4);
});

When('no event is written for three turns of the wait', async ({ world }) => {
  await untilTurns(world, 4);
});

Then('the wait read no event of the log again in those turns', async ({ world }) => {
  const [first, ...later] = (await turns(world)).slice(0, 4);
  expect(later).toEqual([first, first, first]);
});

When('a developer writes a note', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'note', world.current, 'after the quiet turns');
});

Then('the wait ends and prints the note', async ({ world }) => {
  const { code, stdout, stderr } = await waits.get(world)!.outcome;
  expect(code, stderr).toBe(0);
  expect(stdout).toContain('after the quiet turns');
});

const readsBeforeReplace = new WeakMap<World, number>();

// The coordinator's own events wake no wait of the coordinator, so the wait
// goes on after them.
When('the log file is replaced by one with more events', async ({ world }) => {
  readsBeforeReplace.set(world, (await untilTurns(world, 2)).at(-1)!);
  await world.project.replaceLogWithLonger('coordinator', 'create', '--title', 'In the replaced log', '--type', 'feature');
});

Then('the wait reads the log whole once and goes on', async ({ world }) => {
  const seen = (await turns(world)).length;
  const after = await untilTurns(world, seen + 3);
  expect(after.at(-1)! - readsBeforeReplace.get(world)!).toBe(1);
  expect(waits.get(world)!.ended, 'the wait ended').toBe(false);
});

Then('the wait ends and gives the differing saved state as its reason', async ({ world }) => {
  const { code, stdout, stderr } = await waits.get(world)!.outcome;
  expect(code, stderr).toBe(0);
  expect(stdout).toContain('found that the saved state differs from the log');
  expect(stdout).toContain(world.tasks.get('First')!);
});
