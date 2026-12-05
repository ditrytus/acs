import { expect } from '@playwright/test';
import { Given, When, Then, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import type { Icon } from '../support/next-page.ts';
import { projectName } from '../support/project.ts';
import { declareNineRoles } from './next-roles.ts';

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
  await world.next.expectTitle(`(1) ${projectName} dashboard`);
});

Then('the page has had no error', async ({ world }) => {
  await world.next.expectNoError();
});

Then("the page's manifest has a name, a start address, a window of its own and icons", async ({ world }) => {
  await world.next.expectInstallable();
});

async function expectEmojiPicture(world: World, icon: Icon, emoji: string): Promise<void> {
  expect(icon.type).toBe('image/svg+xml');
  expect(icon.body.toString('utf8')).toContain(emoji);
  await world.next.expectDrawable(icon);
}

Given('a project {string} with the emoji {string}', async ({ world }, name: string, emoji: string) => {
  await world.project.describe(name, emoji);
});

Given('a project {string} with no emoji', async ({ world }, name: string) => {
  await world.project.describe(name);
});

When('the browser reads the manifest of the new dashboard', async ({ world }) => {
  const url = await world.dashboardUrl();
  await world.next.open(url);
  world.manifestIcons = await world.next.manifestIcons(url);
});

Then('the icon of the page is a picture that holds {string}', async ({ world }, emoji: string) => {
  await expectEmojiPicture(world, await world.next.pageIcon(), emoji);
});

Then('every icon of the manifest is the picture that holds {string}', async ({ world }, emoji: string) => {
  expect(world.manifestIcons!.length).toBeGreaterThan(0);
  for (const icon of world.manifestIcons!) await expectEmojiPicture(world, icon, emoji);
});

Then('the icon of the page and of the manifest is the plain icon', async ({ world }) => {
  const url = await world.dashboardUrl();
  const plain = (size: number) => world.next.icon(new URL(`/next/icon-${size}.png`, url));
  expect(await world.next.pageIcon()).toEqual(await plain(192));
  expect(await world.next.manifestIcons(url)).toEqual([await plain(192), await plain(512)]);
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

const longName = 'orchard'.padEnd(60, 'x');

Given('a project {string} with the emoji {string}', async ({ world }, name: string, emoji: string) => {
  await world.project.setIdentity(name, emoji);
});

Given('a project {string} with no emoji', async ({ world }, name: string) => {
  await world.project.setIdentity(name);
});

Given('a project with a name of 60 letters and nine roles', async ({ world }) => {
  await world.project.setIdentity(longName, '🍎');
  await declareNineRoles(world);
});

When("the project's configuration changes to {string} with the emoji {string}", async ({ world }, name: string, emoji: string) => {
  await world.project.setIdentity(name, emoji);
});

Then('the top bar shows {string} and {string} before the roles', async ({ world }, emoji: string, name: string) => {
  await world.next.expectProjectBeforeRoles(emoji, name);
});

Then('the top bar shows {string} and no emoji', async ({ world }, name: string) => {
  await world.next.expectProjectNameAlone(name);
});

Then('the title of the window holds {string}', async ({ world }, name: string) => {
  await world.next.expectTitleNames(name);
});

When('the window of the dashboard is {int} pixels wide', async ({ world }, width: number) => {
  await world.next.resizeTo(width);
});

Given('a project {string} with the emoji {string} and nine roles', async ({ world }, name: string, emoji: string) => {
  await world.project.setIdentity(name, emoji);
  await declareNineRoles(world);
});

Then('the top bar shows the name {string} whole', async ({ world }, name: string) => {
  await world.next.expectProjectNameWhole(name);
});

Then('the top bar has one line, and the name is cut', async ({ world }) => {
  await world.next.expectLongNameCut(longName);
});

Then('the emoji of the project shows whole or not at all', async ({ world }) => {
  await world.next.expectProjectEmojiWholeOrAbsent();
});

Then('the name of the project shows with a whole ellipsis, whole, or not at all', async ({ world }) => {
  await world.next.expectProjectNameWholeOrAbsent();
});
