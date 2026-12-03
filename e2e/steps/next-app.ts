import { Given, When, Then, developing } from '../support/fixtures.ts';

Given('a task {string} in development with an open question', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, 'Which port?');
});

Given('a browser with no badge', async ({ world }) => {
  await world.next.removeBadgeCalls();
});

When('the human hides the status {word} in the filters', async ({ world }, status: string) => {
  await world.next.untick('status', status);
  await world.next.expectShownCount(0);
});

Then("the page sets the app's badge to {int}", async ({ world }, count: number) => {
  await world.next.expectBadge(count);
});

Then("the page clears the app's badge", async ({ world }) => {
  await world.next.expectBadgeCleared();
});

Then("the app's badge is still {int}", async ({ world }, count: number) => {
  await world.next.expectBadgeStill(count);
});

Then('the title of the page starts with {string}', async ({ world }, start: string) => {
  await world.next.expectTitleStart(start);
});

Then('the page has had no error', async ({ world }) => {
  world.next.expectNoError();
});

Then("the page's manifest has a name, a start address, a window of its own and icons", async ({ world }) => {
  await world.next.expectInstallable();
});
