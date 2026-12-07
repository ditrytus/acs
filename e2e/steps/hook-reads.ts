import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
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
  const lines = (await readFile(join(world.project.dir, 'hook-trace'), 'utf8')).trim().split('\n');
  const [read, decodes, asks] = ['read', 'decodes', 'asks'].map((key) => Number(lines.at(-1)!.match(new RegExp(`${key}=(\\d+)`))![1]));
  return { read, decodes, asks };
}

async function eventsInLog(world: World): Promise<number> {
  return (await readFile(world.project.logPath, 'utf8')).trim().split('\n').length;
}

// Each line of the log gets another ID, so that the last line that the saved
// state covers is no longer the line that it covers, and the log stays valid.
Given('the log is changed inside the part that the saved state covers', async ({ world }) => {
  const lines = (await readFile(world.project.logPath, 'utf8')).trim().split('\n');
  const changed = lines.map((line) => line.replace(/"id":"([0-9a-f])/, (_, c: string) => `"id":"${c === '0' ? '1' : '0'}`));
  await writeFile(world.project.logPath, `${changed.join('\n')}\n`);
});

When('the session starts a turn', async ({ world }) => {
  world.noted.set('events before the hook', String(await eventsInLog(world)));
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
