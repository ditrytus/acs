import { expect } from '@playwright/test';
import { Given, When, Then, idOf } from '../support/fixtures.ts';

const waited = 'milliseconds waited for the board';

Given('no event was written since the page opened', async ({ world }) => {
  expect(await world.project.lastSequence()).toBe(world.next.openedAt);
});

When('the dashboard has caught up with the board', async ({ world }) => {
  const start = Date.now();
  await world.next.waitForBoard();
  world.noted.set(waited, String(Date.now() - start));
});

Then('the step ends at once', async ({ world }) => {
  expect(Number(world.noted.get(waited))).toBeLessThan(1000);
});

// One read with no retry: the wait before the step has to have done its work.
Then('the page has drawn the last event of the board', async ({ world }) => {
  expect(await world.next.drawnSequence()).toBeGreaterThanOrEqual(await world.project.lastSequence());
});

Then('the new dashboard shows {string}', async ({ world }, title: string) => {
  await world.next.expectRow(idOf(world, title), title);
});

Given('the dashboard runs with its periodic look switched off', async ({ world }) => {
  world.project.periodicLookOff = true;
});

Given('the dashboard runs with its periodic look switched off, and is open', async ({ world }) => {
  world.project.periodicLookOff = true;
  await world.next.open(await world.dashboardUrl());
});
