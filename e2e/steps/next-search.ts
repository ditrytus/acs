import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

async function openWithDoneHidden(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.untick('Stage', 'done');
}

const idOf = (world: World, title: string): string => world.tasks.get(title)!;

Given('a task {string} and a task {string}', async ({ world }, first: string, second: string) => {
  for (const title of [first, second]) world.remember(title, await world.project.createTask(title));
});

Given('a task {string} in development and a done task {string}', async ({ world }, built: string, done: string) => {
  await createTaskIn(world, built, 'in-development');
  await createTaskIn(world, done, 'done');
});

Given('the new dashboard is open with the done tasks hidden', async ({ world }) => {
  await openWithDoneHidden(world);
});

Given('the new dashboard is open with the done tasks hidden, and {string} in the search', async ({ world }, text: string) => {
  await openWithDoneHidden(world);
  await world.next.search(text);
});

Given('the new dashboard is open with the done tasks hidden, and every task searched for {string}', async ({ world }, text: string) => {
  await openWithDoneHidden(world);
  await world.next.search(text);
  await world.next.searchEveryTask();
});

Given('the new dashboard is open with the row of {string} selected', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.selectRow(idOf(world, title));
});

When('the human types {string} in the search', async ({ world }, text: string) => {
  await world.next.search(text);
});

When('the human types the number of {string} in the search', async ({ world }, title: string) => {
  await world.next.search(idOf(world, title).split('-').pop()!);
});

When('the human presses {string}', async ({ world }, label: string) => {
  await world.next.pressButton(label);
});

When('the human empties the search', async ({ world }) => {
  await world.next.search('');
});

Then('the list shows the rows of {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.next.expectShownOnly([idOf(world, first), idOf(world, second)], []);
});

Then('the first row of the list is {string}', async ({ world }, title: string) => {
  await world.next.expectFirstRow(idOf(world, title));
});

Then('the page says that {int} more task(s) match(es) outside the view', async ({ world }, count: number) => {
  await world.next.expectOutside(count);
});

Then('the left column shows that the filters are aside', async ({ world }) => {
  await world.next.expectFiltersAside();
});

Then('the left column does not show that the filters are aside', async ({ world }) => {
  await world.next.expectFiltersNotAside();
});

Then('the cursor is in the search', async ({ world }) => {
  await world.next.expectCursorInSearch();
});

Then('the list says that no task matches {string}', async ({ world }, text: string) => {
  await world.next.expectNoMatch(text);
});

Then('the search is empty', async ({ world }) => {
  await world.next.expectSearchText('');
});

Then('the search holds {string}', async ({ world }, text: string) => {
  await world.next.expectSearchText(text);
});

Then('one row of the list is selected', async ({ world }) => {
  await world.next.expectOneSelected();
});

Then('the search has room for a phrase', async ({ world }) => {
  await world.next.expectSearchRoom();
});

Then('the item {string} of the roles shows all its words', async ({ world }, label: string) => {
  await world.next.expectMoreWords(label);
});

Then('nothing in the header covers another item', async ({ world }) => {
  await world.next.expectHeaderItemsApart();
});

Then('the human can reach the search with the pointer', async ({ world }) => {
  await world.next.reachSearch();
});
