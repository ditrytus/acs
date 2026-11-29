import { Given, When, Then } from '../support/fixtures.ts';

When('the human opens the new dashboard', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
});

Given('the new dashboard is open', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.noteRows();
});

When('the server starts to list the tasks newest first', async ({ world }) => {
  await world.next.serveNewestFirst();
});

When('the human renames {string} to {string}', async ({ world }, title: string, renamed: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acs('edit', id, '--title', renamed);
  world.remember(renamed, id);
});

Then('the list shows {string} and {string} with their ids', async ({ world }, first: string, second: string) => {
  for (const title of [first, second]) await world.next.expectRow(world.tasks.get(title)!, title);
});

Then('the list shows {string}', async ({ world }, title: string) => {
  await world.next.expectRow(world.tasks.get(title)!, title);
});

Then('the rows that were there are the same elements as before', async ({ world }) => {
  await world.next.expectSameRows();
});

Then('nothing was redrawn outside the row of {string}', async ({ world }, title: string) => {
  await world.next.expectRedrawnOnly(world.tasks.get(title)!);
});
