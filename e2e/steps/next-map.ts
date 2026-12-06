import { expect } from '@playwright/test';
import { Given, When, Then, idOf, createTaskIn } from '../support/fixtures.ts';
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

Given(
  'a chain of the tasks {string}, {string} and {string}, each waiting for the one before, the last with the best priority',
  async ({ world }, first: string, second: string, third: string) => {
    let before: string | undefined;
    for (const [at, title] of [first, second, third].entries()) {
      before = await world.project.createTask(title, { priority: 3 - at, ...(before ? { blockedBy: [before] } : {}) });
      world.remember(title, before);
    }
  },
);

Given('a task {string} in development, a task {string} in new, a task {string} in done and a task {string} in draft', async ({ world }, active: string, fresh: string, finished: string, drafted: string) => {
  await createTaskIn(world, active, 'in-development');
  await createTaskIn(world, fresh, 'new');
  await createTaskIn(world, finished, 'done');
  await createTaskIn(world, drafted, 'draft');
});

Given('a task {string} and a task {string} that finishes after {string}', async ({ world }, early: string, later: string, named: string) => {
  expect(named).toBe(early);
  world.remember(early, await world.project.createTask(early));
  world.remember(later, await world.project.createTask(later, { after: [idOf(world, early)] }));
});

Given('twenty tasks in draft and a task {string}, and the new dashboard is open', async ({ world }, picked: string) => {
  for (let n = 1; n <= 20; n++) await world.project.createTask(`Task ${n}`);
  world.remember(picked, await world.project.createTask(picked));
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
});

When('the human selects the row of {string} and scrolls the list down by 120 pixels', async ({ world }, title: string) => {
  await world.next.selectRow(idOf(world, title));
  await world.next.scrollList(120);
  await world.next.expectListScrolledTo(120);
});

When('another task is created', async ({ world }) => {
  world.remember('Fresh', await world.project.createTask('Fresh'));
});

Then('the row of {string} is still selected and the list is still scrolled by 120 pixels', async ({ world }, title: string) => {
  await world.next.expectRow(idOf(world, 'Fresh'), 'Fresh');
  await world.next.expectSelected(idOf(world, title));
  await world.next.expectListScrolledTo(120);
});

Then('the row of {string} is above the rows of {string} and {string}', async ({ world }, first: string, second: string, third: string) => {
  await world.next.expectAbove(idOf(world, first), idOf(world, second));
  await world.next.expectAbove(idOf(world, second), idOf(world, third));
});

Then('the pill of {string} is of the category {word}', async ({ world }, title: string, category: string) => {
  await world.next.expectRowPill(idOf(world, title), category);
});

Then('the detail says that the task finishes after {string}', async ({ world }, title: string) => {
  await world.nextDetail.expectFactTasks('finishes after', idOf(world, title));
});
