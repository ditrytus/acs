import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// A scenario says "development" for the status in-development.
const statusOf = (word: string): string => (word === 'development' ? 'in-development' : word);

async function createGrouped(world: World): Promise<void> {
  for (const title of ['One', 'Two']) await createTaskIn(world, title, 'in-development');
  await createTaskIn(world, 'Three', 'review');
}

async function openGrouped(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.groupBy('status');
  await world.next.noteRows();
}

Given(
  'a task {string} in development, a task {string} in development and a task {string} in review',
  async ({ world }, first: string, second: string, third: string) => {
    for (const title of [first, second]) await createTaskIn(world, title, 'in-development');
    await createTaskIn(world, third, 'review');
  },
);

Given('a task {string} with an initiative and a task {string} with none', async ({ world }, labelled: string, plain: string) => {
  // The task with none comes first, so that only the group puts it last.
  world.remember(plain, await world.project.createTask(plain));
  world.remember(labelled, await world.project.createTask(labelled, { labels: ['initiative=redesign'] }));
});

Given('a task {string} with priority {int} and a task {string} with priority {int}', async ({ world }, first: string, firstPriority: number, second: string, secondPriority: number) => {
  world.remember(first, await world.project.createTask(first, { priority: firstPriority }));
  world.remember(second, await world.project.createTask(second, { priority: secondPriority }));
});

Given('the new dashboard is open and the list is grouped by status', async ({ world }) => {
  await createGrouped(world);
  await openGrouped(world);
});

Given(
  'the new dashboard is open, grouped by status, ordered by number, with the group for development folded',
  async ({ world }) => {
    await createGrouped(world);
    await openGrouped(world);
    await world.next.orderBy('number');
    await world.next.pressGroupHeader('in-development');
    await world.next.expectGroupFolded('in-development');
  },
);

When('the human groups the list by {word}', async ({ world }, property: string) => {
  await world.next.groupBy(property);
});

When('the human orders the list by {word}', async ({ world }, order: string) => {
  await world.next.orderBy(order);
});

When('the human presses the header for {word}', async ({ world }, word: string) => {
  await world.next.pressGroupHeader(statusOf(word));
});

When('the human moves {string} to development', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'in-development');
});

When('the human walks down the rows twice', async ({ world }) => {
  await world.next.press('j');
  await world.next.press('j');
});

Then('the list has a header for {word} with the count {int}', async ({ world }, word: string, count: number) => {
  await world.next.expectGroupCount(statusOf(word), count);
});

Then('the header for {word} has the count {int}', async ({ world }, word: string, count: number) => {
  await world.next.expectGroupCount(statusOf(word), count);
});

Then('the row of {string} is under the header for {word}', async ({ world }, title: string, word: string) => {
  await world.next.expectUnderGroup(world.tasks.get(title)!, statusOf(word));
});

Then('the row of {string} is under the last header', async ({ world }, title: string) => {
  await world.next.expectUnderLastGroup(world.tasks.get(title)!);
});

Then('the list shows no row in development', async ({ world }) => {
  for (const title of ['One', 'Two']) await world.next.expectRowHidden(world.tasks.get(title)!);
});

Then('the list shows every row in development', async ({ world }) => {
  for (const title of ['One', 'Two']) await world.next.expectRowVisible(world.tasks.get(title)!);
});

Then('the header for development still shows its count', async ({ world }) => {
  await world.next.expectGroupCount('in-development', 2);
});

Then('the row of {string} is above the row of {string}', async ({ world }, upper: string, lower: string) => {
  await world.next.expectAbove(world.tasks.get(upper)!, world.tasks.get(lower)!);
});

Then('the list is grouped by {word} and ordered by {word}', async ({ world }, property: string, order: string) => {
  await world.next.expectArrangement(property, order);
});

Then('the group for {word} is folded', async ({ world }, word: string) => {
  await world.next.expectGroupFolded(statusOf(word));
});

Then('the row of {string} is selected', async ({ world }, title: string) => {
  await world.next.expectSelected(world.tasks.get(title)!);
});
