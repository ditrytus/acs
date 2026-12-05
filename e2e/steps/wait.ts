import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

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

async function startCoordinatorWait(world: World, settleTime: string): Promise<void> {
  const after = String(await world.project.lastSequence());
  const outcome = outcomeOf(world.project.startAs('coordinator', '', 'wait', '--after', after, '--settle', settleTime, '--timeout', '60s'));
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
  const time = new Date(Date.now() - 30 * 60_000).toISOString();
  const clock = { ACS_FIXTURE_NOW: time };
  const { stdout } = await world.project.acsAt(time, 'create', '--title', title, '--type', 'feature');
  const id = stdout.split(/\s+/)[0];
  world.remember(title, id);
  await world.project.acsAt(time, 'move', id, 'new');
  await world.project.acsAt(time, 'move', id, 'in-development');
  await world.project.recordSessionStart('developer', id, world.project.runProcess(), clock);
  await world.project.recordTurnStart('developer', id, 'go', clock, 'first-turn');
  await world.project.recordTurnStop('developer', id, { background_tasks: background, session_crons: [] }, clock);
}

Given('a task {string} whose developer ended its turn long ago with a background command running', async ({ world }, title: string) => {
  await endedLongAgo(world, title, [{ id: 'c1', type: 'shell', status: 'running', description: 'check', command: 'make check' }]);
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
  expect(report).toMatch(new RegExp(`^background: ${world.tasks.get(title)} .*, a background command runs \\("make check"\\)$`, 'm'));
});

Then('{string} is silent', async ({ world }, title: string) => {
  expect(staleReports.get(world)!).toMatch(silentLine(world, title));
});
