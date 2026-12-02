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

interface RunningWait {
  outcome: Promise<CliOutcome>;
  ended: boolean;
}

const waits = new WeakMap<World, RunningWait>();

Given('the coordinator waits with a settle time', async ({ world }) => {
  const after = String(await world.project.lastSequence());
  const outcome = outcomeOf(world.project.startAs('coordinator', '', 'wait', '--after', after, '--settle', settle, '--timeout', '60s'));
  const wait: RunningWait = { outcome, ended: false };
  void outcome.then(() => (wait.ended = true));
  waits.set(world, wait);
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

Given('a session that waits on the board', async ({ world }) => {
  const after = String(await world.project.lastSequence());
  const outcome = outcomeOf(world.project.startAs('coordinator', '', 'wait', '--after', after, '--settle', '0', '--timeout', '60s'));
  const wait: RunningWait = { outcome, ended: false };
  void outcome.then(() => (wait.ended = true));
  waits.set(world, wait);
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

Then('the wait wakes on the next event that concerns its session', async ({ world }) => {
  const { stdout } = await waits.get(world)!.outcome;
  expect(stdout).toContain(`created **${world.current}**`);
});
