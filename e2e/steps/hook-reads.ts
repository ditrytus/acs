import { readFile } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// A hook of a development build on a fixture project appends one line to the
// trace: the events that it read, the whole reads that it made and the asks
// that it made for the raw events of a state.
interface HookRead {
  read: number;
  decodes: number;
  asks: number;
}

async function lastHook(world: World): Promise<HookRead> {
  const lines = (await readFile(world.project.hookTraceFile, 'utf8')).trim().split('\n');
  const [read, decodes, asks] = ['read', 'decodes', 'asks'].map((key) => Number(lines.at(-1)!.match(new RegExp(`${key}=(\\d+)`))![1]));
  return { read, decodes, asks };
}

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
  const hook = await lastHook(world);
  expect(hook.decodes).toBe(0);
  expect(hook.read).toBeLessThan(Number(world.noted.get('events before the hook')));
  expect(hook.asks).toBe(0);
});

Then('the hook read the whole log', async ({ world }) => {
  const hook = await lastHook(world);
  expect(hook.decodes).toBeGreaterThan(0);
  expect(hook.read).toBeGreaterThanOrEqual(Number(world.noted.get('events before the hook')));
});
