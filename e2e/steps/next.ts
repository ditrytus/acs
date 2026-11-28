import { Given, When, Then } from '../support/fixtures.ts';

When('the human opens the new dashboard', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
});

Given('the new dashboard is open', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  for (const [title, id] of world.tasks) await world.next.expectRow(id, title);
  await world.next.noteRows();
});

When('the human creates a task {string} in {word}', async ({ world }, title: string, status: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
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

Then("the task's chip is drawn", async ({ world }) => {
  await world.dashboard.expectChip(world.current);
});
