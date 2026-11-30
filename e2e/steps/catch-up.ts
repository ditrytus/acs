import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';

const waited = 'milliseconds waited for the board';

When('five notes are written to one task in the same second', async ({ world }) => {
  const id = await world.project.createTask('Burst');
  await world.dashboard.waitForBoard();
  const time = new Date().toISOString();
  await world.dashboard.countTasksReadsOf(async () => {
    for (let i = 1; i <= 5; i++) await world.project.acsAt(time, 'note', id, `burst note ${i}`);
  }, 'burst note 5');
});

Then('the page has asked for the list of tasks at most twice since the first note', async ({ world }) => {
  expect(world.dashboard.tasksReads).toBeLessThanOrEqual(2);
});

Given('no event was written since the page opened', async ({ world }) => {
  expect(await world.project.lastSequence()).toBe(world.dashboard.openedAt);
});

When('the dashboard has caught up with the board', async ({ world }) => {
  const start = Date.now();
  await world.dashboard.waitForBoard();
  world.noted.set(waited, String(Date.now() - start));
});

Then('the step ends at once', async ({ world }) => {
  expect(Number(world.noted.get(waited))).toBeLessThan(1000);
});

// One read with no retry: the wait before the step has to have done its work.
Then('the page has drawn the last event of the board', async ({ world }) => {
  expect(await world.dashboard.drawnSequence()).toBeGreaterThanOrEqual(await world.project.lastSequence());
});

Given('the dashboard runs with its periodic look switched off', async ({ world }) => {
  world.project.periodicLookOff = true;
});

Given('the dashboard runs with its periodic look switched off, and is open', async ({ world }) => {
  world.project.periodicLookOff = true;
  await world.dashboard.open(await world.dashboardUrl());
});

// The step does not open the page again, so that the frame of the server and
// not a new load brings the line.
Then("the developer's session line names the tool {string}", async ({ world }, tool: string) => {
  await world.dashboard.expectChipInTool(world.current, tool);
});
