import { readFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// A development build on a fixture project appends one line to the trace at
// the end of each command: the events that it read, the whole reads that it
// made and the asks that it made for the raw events of a state. The trace of
// the command in a step is not the trace of the `acs show` of an earlier
// step, so a step keeps the trace of the command that it is about.
async function traceOf(world: World, command: string): Promise<{ read: number; decodes: number; asks: number }> {
  const lines = (await readFile(world.project.commandTraceFile, 'utf8')).trim().split('\n');
  const line = lines.findLast((l) => l.startsWith(`${command} `))!;
  const [read, decodes, asks] = ['read', 'decodes', 'asks'].map((key) => Number(line.match(new RegExp(`${key}=(\\d+)`))![1]));
  return { read, decodes, asks };
}

Then('the command read only the events after the saved state', async ({ world }) => {
  const note = await traceOf(world, 'note');
  expect(note.decodes).toBe(0);
  expect(note.asks).toBe(0);
  expect(note.read).toBeLessThan((await world.project.events()).length - 1);
});

Then('the list is what a full read gives', async ({ world }) => {
  const withState = world.noted.get('list')!;
  world.noted.set('list trace', JSON.stringify(await traceOf(world, 'list')));
  await rm(join(world.project.dir, 'BOARD.state'), { force: true });
  expect(withState).toBe((await world.project.acs('list')).stdout);
});

Then('the command read the whole log', async ({ world }) => {
  const list = JSON.parse(world.noted.get('list trace')!);
  expect(list.decodes).toBeGreaterThan(0);
  expect(list.read).toBeGreaterThanOrEqual((await world.project.events()).length);
});
