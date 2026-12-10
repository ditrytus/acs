import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { lastReadTrace } from '../support/read-trace.ts';

Given('the log is changed inside the part that the saved state covers', async ({ world }) => {
  await world.project.changeEveryLogLine();
});

When('the session starts a turn', async ({ world }) => {
  world.noted.set('events before the hook', String((await world.project.events()).length));
  await world.project.recordTurnStart('developer', world.current, 'go');
});

Then('the history of {string} says that a turn started', async ({ world }, title: string) => {
  const history = (await world.project.summaries(world.tasks.get(title)!)).join('\n');
  expect(history).toContain(`developer started a turn on **${world.tasks.get(title)}**: go`);
});

Then('the hook read only the events after the saved state', async ({ world }) => {
  const hook = await lastReadTrace(world.project.hookTraceFile);
  expect(hook.decodes).toBe(0);
  expect(hook.read).toBeLessThan(Number(world.noted.get('events before the hook')));
  expect(hook.asks).toBe(0);
});

Then('the hook read the whole log', async ({ world }) => {
  const hook = await lastReadTrace(world.project.hookTraceFile);
  expect(hook.decodes).toBeGreaterThan(0);
  expect(hook.read).toBeGreaterThanOrEqual(Number(world.noted.get('events before the hook')));
});
