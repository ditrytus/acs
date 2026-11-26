import { expect } from '@playwright/test';
import { Given, When, Then, BeforeStep } from '../support/fixtures.ts';

const waited = 'milliseconds waited for the board';

// Every step waits until the page has what the CLI steps before it wrote, so
// that no step acts on the page, or looks at it, while it is behind the board.
// A scenario with no page open has nothing to wait for.
BeforeStep(async ({ world }) => {
  await world.dashboard.waitForBoard();
});

When('the human creates a task {string} in {word}', async ({ world }, title: string, status: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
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
