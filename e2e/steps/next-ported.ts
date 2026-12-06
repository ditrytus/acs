import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import { developerSession } from './next.ts';

const MANY = 40;

Given('forty tasks in new', async ({ world }) => {
  for (let n = 1; n <= MANY; n++) await createTaskIn(world, `Task ${n}`, 'new');
});

Given('the new dashboard is open with the detail of {string}', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.nextDetail.open(idOf(world, title));
  await world.nextDetail.notePlaces();
});

Then('the list is taller than its region', async ({ world }) => {
  await world.nextDetail.expectListScrolls();
});

Then('the page has no scroll of its own', async ({ world }) => {
  await world.nextDetail.expectPageDoesNotScroll();
});

When('the human scrolls the list down by {int} pixels', async ({ world }, pixels: number) => {
  await world.nextDetail.scrollListBy(pixels);
});

When('the human scrolls the detail down by {int} pixels', async ({ world }, pixels: number) => {
  await world.nextDetail.scrollDetailBy(pixels);
});

Then('the rows moved up', async ({ world }) => {
  await world.nextDetail.expectRowsMoved();
});

Then('the rows did not move', async ({ world }) => {
  await world.nextDetail.expectRowsStill();
});

Then('the text of the detail moved up', async ({ world }) => {
  await world.nextDetail.expectDetailTextMoved();
});

Then('the text of the detail did not move', async ({ world }) => {
  await world.nextDetail.expectDetailTextStill();
});

Then('the top bar did not move', async ({ world }) => {
  await world.nextDetail.expectTopBarStill();
});

Then('the detail and its handle run from the top bar to the bottom of the window', async ({ world }) => {
  await world.nextDetail.expectDetailFillsTheHeight();
});

When(
  'the human drags the handle of the detail {int} pixels to the left, starting near the bottom of the window',
  async ({ world }, pixels: number) => {
    world.noted.set('wider', String(await world.nextDetail.dragWiderNearTheBottom(pixels)));
  },
);

Then('the detail is {int} pixels wider than before', async ({ world }, pixels: number) => {
  expect(Number(world.noted.get('wider'))).toBe(pixels);
});

When('the human opens the new dashboard twice', async ({ world }) => {
  const emojis: string[] = [];
  for (let load = 0; load < 2; load++) {
    await world.next.open(await world.dashboardUrl());
    await world.next.waitForBoard();
    emojis.push(await world.next.emojiOf(world.current));
  }
  world.noted.set('emojis', JSON.stringify(emojis));
});

Then('the row of {string} shows the same emoji both times', async ({ world }, _title: string) => {
  const [first, second] = JSON.parse(world.noted.get('emojis')!);
  expect(first).not.toBe('');
  expect(second).toBe(first);
});

Given("a task {string} whose developer session waits in its window and whose process is gone", async ({ world }, title: string) => {
  const pid = world.project.runProcess();
  await developerSession(world, title, 0, pid);
  await world.project.recordWaiting('developer', world.current);
  await world.project.killProcess(pid);
});

When('the developer session of {string} starts the tool {string}', async ({ world }, title: string, tool: string) => {
  await world.project.recordToolStart('developer', idOf(world, title), tool);
});

When('the tool {string} of the developer session of {string} fails', async ({ world }, tool: string, title: string) => {
  await world.project.recordToolFailure('developer', idOf(world, title), tool);
});

Then('the row of {string} still marks its session as waiting', async ({ world }, title: string) => {
  await world.next.expectMark(idOf(world, title), 'waiting');
});

Given('a task {string} with a developer session that ended and a deployer session that runs', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.recordSessionEnd('developer', world.current, 'other');
  await world.project.recordSessionStart('deployer', world.current, world.project.runProcess());
  await world.project.recordTurnStart('deployer', world.current, 'go');
});

Then('the detail lists a session of {string} that runs and a session of {string} that ended, each on its own line, in the order of the board', async ({ world }, running: string, over: string) => {
  await world.nextDetail.expectSessionRows([`^${over}.*ended`, `^${running}`]);
});

Given('a task {string} with {int} developer sessions that ended and one that runs', async ({ world }, title: string, count: number) => {
  await developerSession(world, title);
  await world.project.recordSessionEnd('developer', world.current, 'other');
  for (let round = 1; round < count; round++) {
    await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
    await world.project.recordSessionEnd('developer', world.current, 'other');
  }
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
  await world.project.recordTurnStart('developer', world.current, 'again');
});

Then('the detail lists {int} sessions, each on its own line', async ({ world }, count: number) => {
  await world.nextDetail.expectSessionRows(Array.from({ length: count }, () => '^developer'));
});

Given('a task {string} of the workflow delivery and a task {string} of the workflow operations', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new', { type: 'feature' });
  await createTaskIn(world, second, 'new', { type: 'ops' });
});
