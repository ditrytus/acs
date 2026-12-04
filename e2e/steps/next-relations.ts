import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// createWaiting makes the blocker and the tasks that wait for it. The blocker
// has the lower place by priority, so that only the relation puts it first.
async function createWaiting(world: World, blocker: string, ...waiting: string[]): Promise<void> {
  const id = await world.project.createTask(blocker, { priority: 5 });
  world.remember(blocker, id);
  for (const title of waiting) world.remember(title, await world.project.createTask(title, { priority: 1, blockedBy: [id] }));
}

async function openOrdered(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.orderBy('dependencies');
}

Given('a task {string} and a task {string} that waits for {string}', async ({ world }, blocker: string, waiting: string, named: string) => {
  expect(named).toBe(blocker);
  await createWaiting(world, blocker, waiting);
});

Given('a task {string}, and the tasks {string} and {string} that wait for {string}', async ({ world }, blocker: string, first: string, second: string, named: string) => {
  expect(named).toBe(blocker);
  await createWaiting(world, blocker, first, second);
});

Given('a done task {string} and a task {string} that waits for {string}', async ({ world }, blocker: string, waiting: string, named: string) => {
  expect(named).toBe(blocker);
  await createWaiting(world, blocker, waiting);
  await world.project.moveToStatus(world.tasks.get(blocker)!, 'done');
});

Given('a task {string} in new and a task {string} that waits for {string}', async ({ world }, blocker: string, waiting: string, named: string) => {
  expect(named).toBe(blocker);
  await createWaiting(world, blocker, waiting);
  await world.project.moveToStatus(world.tasks.get(blocker)!, 'new');
});

Given('the new dashboard is open, ordered by dependencies', async ({ world }) => {
  await openOrdered(world);
});

Given('the new dashboard is open, ordered by dependencies, with the marks', async ({ world }) => {
  await openOrdered(world);
  await world.next.showRelationsAs('marks');
});

When('the human chooses the {word}', async ({ world }, way: string) => {
  await world.next.showRelationsAs(way);
});

When('the human puts the pointer on the row of {string}', async ({ world }, title: string) => {
  await world.next.pointAt(world.tasks.get(title)!);
});

When('the human takes the pointer off the list', async ({ world }) => {
  await world.next.pointOffTheList();
});

Then('the row of {string} is indented under the row of {string}', async ({ world }, lower: string, upper: string) => {
  await world.next.expectIndentedUnder(world.tasks.get(lower)!, world.tasks.get(upper)!);
});

Then('the row of {string} has a chip that says it waits for {string}', async ({ world }, title: string, blocker: string) => {
  const number = world.tasks.get(blocker)!.replace(/^.*-/, '');
  await world.next.expectRelationChip(world.tasks.get(title)!, `waits for ${number}`);
});

Then('the row of {string} has no chip that says it waits', async ({ world }, title: string) => {
  await world.next.expectNoWaitChip(world.tasks.get(title)!);
});

// "highlighted" with no more words is the mark of a row that is needed.
Then('the row of {string} is highlighted', async ({ world }, title: string) => {
  await world.next.expectHighlighted(world.tasks.get(title)!, 'needed');
});

Then('the row of {string} is highlighted as waiting', async ({ world }, title: string) => {
  await world.next.expectHighlighted(world.tasks.get(title)!, 'waiting');
});

Then('the row of {string} is not faint', async ({ world }, title: string) => {
  await world.next.expectNotFaint(world.tasks.get(title)!);
});

Then('no row is highlighted', async ({ world }) => {
  await world.next.expectNoHighlight();
});

Then('the list shows the relations as {word}', async ({ world }, way: string) => {
  await world.next.expectRelationsAs(way);
});
