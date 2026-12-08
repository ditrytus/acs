import { createHash } from 'node:crypto';
import { readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { exists } from '../support/paths.ts';
import { outcomeOf } from '../support/project.ts';
import { checkOutcome } from './check.ts';

export const savedState = (world: World) => join(world.project.dir, 'BOARD.state');

Given('a board with a saved state', async ({ world }) => {
  world.project.savedState = true;
  const id = await world.project.createTask('First');
  world.remember('First', id);
  await world.project.acsAs('developer', id, 'note', id, 'First is written down');
  expect(await exists(savedState(world))).toBe(true);
  world.noted.set('list with', (await world.project.acs('list')).stdout);
  world.noted.set('show with', (await world.project.acs('show', id)).stdout);
});

// The last 32 bytes of a saved state are the SHA-256 of the bytes before them.
// A gob string is its length and its bytes. A title of the same length
// changes one field and keeps the file valid, when the checksum is made again.
Given('one field of the task {string} is changed in the saved state', async ({ world }, title: string) => {
  await changeField(world, title);
});

async function changeField(world: World, title: string): Promise<void> {
  const data = await readFile(savedState(world));
  const needle = Buffer.concat([Buffer.from([title.length]), Buffer.from(title)]);
  const at = data.indexOf(needle);
  expect(at, `the saved state holds the title ${title}`).toBeGreaterThan(0);
  const body = Buffer.from(data.subarray(0, data.length - 32));
  body[at + 2] = 'o'.charCodeAt(0);
  await writeFile(savedState(world), Buffer.concat([body, createHash('sha256').update(body).digest()]));
}

Then('the output names {string} and the field', async ({ world }, title: string) => {
  const outcome = checkOutcome(world);
  const out = outcome.stdout + outcome.stderr;
  expect(out).toContain(world.tasks.get(title)!);
  expect(out).toContain('Title');
});

Then('the saved state is put aside as switched off', async ({ world }) => {
  expect(await exists(join(world.project.dir, 'BOARD.state.bad'))).toBe(true);
  expect(await exists(savedState(world))).toBe(false);
});

Then('the history of the project says that the saved state differed', async ({ world }) => {
  expect(await world.project.boardLog()).toContain('"type":"io.github.ditrytus.acs.project.state-differed"');
});

When('the saved state is removed', async ({ world }) => {
  await rm(savedState(world));
});

Then('the list and the task are what they were with the saved state', async ({ world }) => {
  expect(world.noted.get('list')).toBe(world.noted.get('list with'));
  expect(world.noted.get('show')).toBe(world.noted.get('show with'));
});

When('the human lists the tasks and shows the task {string}', async ({ world }, title: string) => {
  world.noted.set('list', (await world.project.acs('list')).stdout);
  world.noted.set('show', (await world.project.acs('show', world.tasks.get(title)!)).stdout);
});

Given('a board whose saved state is switched off', async ({ world }) => {
  world.project.savedState = true;
  const id = await world.project.createTask('First');
  world.remember('First', id);
  await world.project.acsAs('developer', id, 'note', id, 'First is written down');
  await changeField(world, 'First');
  await outcomeOf(world.project.acs('check'));
  expect(await exists(join(world.project.dir, 'BOARD.state.bad'))).toBe(true);
});

Then('{string} has a line that says the saved state is switched off', async ({ world }, block: string) => {
  expect(block).toBe('Needs you');
  await world.next.expectNeedsLine('The saved state is switched off');
});

Then('{string} has no line about the saved state', async ({ world }, block: string) => {
  expect(block).toBe('Needs you');
  await world.next.expectNoNeedsLine();
});
