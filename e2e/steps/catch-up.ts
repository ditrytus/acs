import { expect } from '@playwright/test';
import { Given, When, Then, BeforeStep } from '../support/fixtures.ts';

const waited = 'milliseconds waited for the board';

// A step of the human acts on what the page shows, so it waits until the
// page has what the CLI steps before it wrote. Other steps wait on their own:
// a "within two seconds" assertion has to keep its own clock.
BeforeStep(async ({ world, $step }) => {
  if ($step.title.startsWith('the human ')) await world.dashboard.waitForBoard();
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
