import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, developing, statusOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// idsIn returns the tasks of the scenario that are in status, and all those
// that are not.
async function idsIn(world: World, status: string): Promise<{ inside: string[]; outside: string[] }> {
  const inside: string[] = [];
  const outside: string[] = [];
  for (const id of new Set(world.tasks.values())) {
    ((await world.project.show(id)).status === status ? inside : outside).push(id);
  }
  expect(inside.length).toBeGreaterThan(0);
  return { inside, outside };
}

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
  const { inside, outside } = await idsIn(world, 'in-development');
  await world.next.expectShownOnly(outside, inside);
});

Then('the list shows every row in development', async ({ world }) => {
  const { inside, outside } = await idsIn(world, 'in-development');
  await world.next.expectShownOnly([...inside, ...outside], []);
});

Then('the header for development still shows its count', async ({ world }) => {
  const { inside } = await idsIn(world, 'in-development');
  await world.next.expectGroupCount('in-development', inside.length);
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

Given('eight tasks in draft and a new dashboard with a low window, grouped by status', async ({ world }) => {
  for (let n = 1; n <= 8; n++) await createTaskIn(world, `Task ${n}`, 'draft');
  await world.next.lowerWindow();
  await openGrouped(world);
});

When('the human walks to the last row and back up to the second', async ({ world }) => {
  for (let n = 1; n <= 8; n++) await world.next.press('j');
  for (let n = 1; n <= 6; n++) await world.next.press('k');
  await world.next.expectSelected(world.tasks.get('Task 2')!);
});

When('the human presses the key {string}', async ({ world }, key: string) => {
  await world.next.press(key);
});

Then('the selected row is below the header for {word}', async ({ world }, status: string) => {
  await world.next.expectSelectedBelowHeader(status);
});

Then('the detail of {string} is open', async ({ world }, title: string) => {
  await world.nextDetail.expectTask(world.tasks.get(title)!);
});

Given('a task {string} in development with an open assumption, and a task {string} in development', async ({ world }, asked: string, quiet: string) => {
  const id = await developing(world, asked);
  await world.project.acsAs('developer', id, 'assume', id, 'Port 80.');
  await createTaskIn(world, quiet, 'in-development');
});

Given('the new dashboard is open, grouped by status, with a selected row', async ({ world }) => {
  await createGrouped(world);
  await openGrouped(world);
  await world.next.press('j');
  await world.next.expectSelected(world.tasks.get('One')!);
});

When('the human opens {string} and leaves it without a choice', async ({ world }, control: 'Group by' | 'Order by') => {
  await world.next.leaveWithoutChoice(control);
});

When('the human folds every group', async ({ world }) => {
  for (const status of ['in-development', 'review']) {
    await world.next.pressGroupHeader(status);
    await world.next.expectGroupFolded(status);
  }
});

Then('the header for {word} says {string}', async ({ world }, word: string, text: string) => {
  await world.next.expectGroupNeeds(statusOf(word), text);
});

Then('the header for {word} says nothing about needs', async ({ world }, word: string) => {
  await world.next.expectGroupNeeds(statusOf(word), null);
});

Then('{string} does not have the focus', async ({ world }, control: 'Group by' | 'Order by') => {
  await world.next.expectNoFocus(control);
});

Then('the same row is still selected', async ({ world }) => {
  await world.next.expectSelected(world.tasks.get('One')!);
});

Then('the header for {word} is one line high', async ({ world }, word: string) => {
  await world.next.expectGroupOneLine(statusOf(word));
});

Given('a task {string} of the workflow delivery and a task {string} of the workflow operations', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new', { type: 'feature' });
  await createTaskIn(world, second, 'new', { type: 'ops' });
});

Given('a task {string} in development, a bug {string} in development and a task {string} in review', async ({ world }, plain: string, bug: string, reviewed: string) => {
  await createTaskIn(world, plain, 'in-development');
  await createTaskIn(world, bug, 'in-development', { type: 'bug' });
  await createTaskIn(world, reviewed, 'review');
});

Given('a task {string} in new and a task {string} in draft that waits for {string}', async ({ world }, blocker: string, waiting: string, named: string) => {
  expect(named).toBe(blocker);
  await createTaskIn(world, blocker, 'new', { priority: 5 });
  await createTaskIn(world, waiting, 'draft', { priority: 1, blockedBy: [world.tasks.get(blocker)!] });
});

Then('the list has no header', async ({ world }) => {
  await world.next.expectNoGroupHeader(null);
});

Then('the list has no header for {word}', async ({ world }, word: string) => {
  await world.next.expectNoGroupHeader(statusOf(word));
});

Then('{string} offers {string}', async ({ world }, control: 'Group by' | 'Order by', choices: string) => {
  await world.next.expectChoices(control, choices.split(', '));
});
