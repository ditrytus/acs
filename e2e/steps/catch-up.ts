import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';

const waited = 'milliseconds waited for the board';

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
