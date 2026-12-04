import { expect } from '@playwright/test';
import { Given, When, Then, idOf } from '../support/fixtures.ts';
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

Given('a running dashboard', async ({ world }) => {
  await world.dashboardUrl();
});

When('the human opens the root address of the dashboard', async ({ world }) => {
  await world.next.openAddress(await world.dashboardUrl(), '/');
});

When('the human opens a link to {string} in the form that the old page used', async ({ world }, title: string) => {
  await world.next.openAddress(await world.dashboardUrl(), `/#task=${idOf(world, title)}`);
});

When('the browser asks for a file of the old page', async ({ world }) => {
  const url = new URL('/app.js', await world.dashboardUrl());
  world.noted.set('old file status', String((await world.next.request(url.toString())).status));
});

Then('the browser is on the new page, and the list shows {string}', async ({ world }, title: string) => {
  await world.next.expectAtPage();
  await world.next.expectRow(idOf(world, title), title);
});

Then('the detail of {string} is open on the new page', async ({ world }, title: string) => {
  await world.next.expectAtPage();
  await world.nextDetail.expectTask(idOf(world, title));
});

Then('the answer is not that file', async ({ world }) => {
  expect(world.noted.get('old file status')).toBe('404');
});
