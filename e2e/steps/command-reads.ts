import { expect } from '@playwright/test';
import { Then } from '../support/fixtures.ts';
import { lastReadTrace } from '../support/read-trace.ts';

Then('the command read only the events after the saved state', async ({ world }) => {
  const note = await lastReadTrace(world.project.commandTraceFile, 'note');
  expect(note.decodes).toBe(0);
  expect(note.asks).toBe(0);
  expect(note.read).toBeLessThan((await world.project.events()).length - 1);
});

// A development build that is not asked for a saved state reads the whole log,
// writes no file and no trace.
Then('the list is what a full read gives', async ({ world }) => {
  world.project.savedState = false;
  const full = await world.project.acs('list');
  world.project.savedState = true;
  expect(world.noted.get('list')).toBe(full.stdout);
});

Then('the command read the whole log', async ({ world }) => {
  const list = await lastReadTrace(world.project.commandTraceFile, 'list');
  expect(list.decodes).toBeGreaterThan(0);
  expect(list.read).toBeGreaterThanOrEqual((await world.project.events()).length);
});
