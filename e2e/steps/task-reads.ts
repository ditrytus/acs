import { rm } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { Given, Then, When } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { lastReadTrace } from '../support/read-trace.ts';
import { savedState } from './saved-state.ts';

const trace = (world: World, command: string) => lastReadTrace(world.project.commandTraceFile, command);

// The saved state is written again after the notes, so that they are in the
// part of the log that it covers and not in the part that every read parses.
Given('a task {string} in new with three notes', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  for (const text of ['one', 'two', 'three']) await world.project.acsAs('developer', id, 'note', id, text);
  world.remember(title, id);
  await rm(savedState(world));
  await world.project.acs('list');
});


When('the human edits the body of {string}', async ({ world }, title: string) => {
  await world.project.acs('edit', world.tasks.get(title)!, '--body', 'A new body.');
});

When('the developer asks a question on {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'ask', id, 'Which colour?');
});

Then('the history of {string} has the three notes in order', async ({ world }, title: string) => {
  const history = await world.project.summaries(world.tasks.get(title)!);
  const notes = history.flatMap((line) => /\bnoted\b[^:]*: (\w+)$/.exec(line)?.[1] ?? []);
  expect(notes).toEqual(['one', 'two', 'three']);
});

Then('the command parsed only the events of {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  const own = (await world.project.events()).filter((event) => event.subject === id);
  const show = await trace(world, 'show');
  expect(show.decodes).toBe(0);
  expect(show.read).toBe(own.length);
});


Then('the command decoded no whole log', async ({ world }) => {
  expect((await trace(world, 'move')).decodes).toBe(0);
});

Then(/^the (create|edit|ask|answer) decoded no whole log$/, async ({ world }, command: string) => {
  expect((await trace(world, command)).decodes).toBe(0);
});
