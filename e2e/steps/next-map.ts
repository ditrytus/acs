import { expect } from '@playwright/test';
import { Given, When, Then, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// createChain makes a task for each title, each waiting for the one before it.
async function createChain(world: World, titles: string[]): Promise<void> {
  let before: string | undefined;
  for (const title of titles) {
    before = await world.project.createTask(title, before ? { blockedBy: [before] } : {});
    world.remember(title, before);
  }
}

Given(
  'a task {string}, a task {string} that waits for {string} and a task {string} that waits for {string}',
  async ({ world }, base: string, middle: string, blocker: string, top: string, other: string) => {
    expect([blocker, other]).toEqual([base, middle]);
    await createChain(world, [base, middle, top]);
  },
);

Given('a chain of the tasks {string}, {string}, {string} and {string}, each waiting for the one before', async ({ world }, first: string, second: string, third: string, fourth: string) => {
  await createChain(world, [first, second, third, fourth]);
});

When('the human presses the card of {string}', async ({ world }, title: string) => {
  await world.nextMap.pressCard(idOf(world, title));
});

When('the human goes back', async ({ world }) => {
  await world.nextDetail.goBack();
});

When('the human closes the detail with Escape', async ({ world }) => {
  await world.next.press('Escape');
});

When('the human presses the chip {string} on the row of {string}', async ({ world }, chip: string, title: string) => {
  await world.nextMap.pressChip(idOf(world, title), chip);
});

When('the human creates a task {string} that waits for {string}', async ({ world }, title: string, blocker: string) => {
  world.remember(title, await world.project.createTask(title, { blockedBy: [idOf(world, blocker)] }));
});

Then('the column {string} has a card of {string}', async ({ world }, column: string, title: string) => {
  await world.nextMap.expectCard(column, idOf(world, title), title);
});

Then('the column {string} says that the task waits for nothing', async ({ world }, column: string) => {
  await world.nextMap.expectEmpty(column, 'waits for nothing');
});

Then('the column {string} says that nothing waits for the task', async ({ world }, column: string) => {
  await world.nextMap.expectEmpty(column, 'nothing waits for it');
});

Then('the card of {string} says that it waits for {int} more', async ({ world }, title: string, count: number) => {
  await world.nextMap.expectMore(idOf(world, title), `waits for ${count} more`);
});

Then('the card of {string} says that {int} more waits for it', async ({ world }, title: string, count: number) => {
  await world.nextMap.expectMore(idOf(world, title), `${count} more waits for it`);
});

Then('the detail of {string} is open on the tab {string}', async ({ world }, title: string, tab: string) => {
  await world.nextDetail.expectTask(idOf(world, title));
  await world.notesHistory.expectTabOpen(tab);
});

Then('the card of {string} is dimmed and says that it is {word}', async ({ world }, title: string, status: string) => {
  await world.nextMap.expectDimmed(idOf(world, title), status);
});

Then('the address names no task', async ({ world }) => {
  await world.nextMap.expectNoTaskInAddress();
});

Given('a task {string} that waits for a task {string}', async ({ world }, waiting: string, blocker: string) => {
  await createChain(world, [blocker, waiting]);
});

Given('the detail of {string} is open on its Map tab', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
  await world.notesHistory.openTab('Map');
});

When('the human presses Enter on the card of {string}', async ({ world }, title: string) => {
  await world.nextMap.enterCard(idOf(world, title));
});

Then('the detail shows {string} on its Map tab', async ({ world }, title: string) => {
  await world.nextDetail.expectTask(idOf(world, title));
  await world.notesHistory.expectTabOpen('Map');
});

Then('the keyboard focus is on the card of {string}', async ({ world }, title: string) => {
  await world.nextMap.expectFocusedCard(idOf(world, title));
});
