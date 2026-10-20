import { When, Then } from '../support/fixtures.ts';

When('the human opens the dashboard', async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
});

Then('the dashboard shows {string} in {word}', async ({ world }, title: string, status: string) => {
  await world.dashboard.expectTaskInStatus(world.tasks.get(title)!, status);
});

When('the human moves {string} to {word} on the dashboard', async ({ world }, title: string, status: string) => {
  const id = world.tasks.get(title)!;
  await world.dashboard.select(id);
  await world.dashboard.pressMoveTo(status);
});
