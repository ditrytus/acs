import { Given, Then } from '../support/fixtures.ts';
import { projectName } from '../support/project.ts';

Given('a browser with no badge', async ({ world }) => {
  await world.next.removeBadgeCalls();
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

Then('the title of the page then names the project', async ({ world }) => {
  await world.next.expectTitle(`(1) ${projectName}`);
});

Then('the page has had no error', async ({ world }) => {
  await world.next.expectNoError();
});

Then("the page's manifest has a name, a start address, a window of its own and icons", async ({ world }) => {
  await world.next.expectInstallable();
});
