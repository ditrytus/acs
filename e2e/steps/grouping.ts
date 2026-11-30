import { Given, When, Then } from '../support/fixtures.ts';

const titles = (text: string): string[] => [...text.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
const chipList = 'the chips? of (?:"[^"]*"(?:, | and )?)+';

Given('a task {string} with the labels {word} and {word}', async ({ world }, title: string, first: string, second: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [first, second] }));
});

Given('a task {string} with the label {word} that finishes after {string}', async ({ world }, title: string, label: string, earlier: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [label], after: [world.tasks.get(earlier)!] }));
});

Given('a task {string} in {word} with the label {word}', async ({ world }, title: string, status: string, label: string) => {
  const id = await world.project.createTask(title, { labels: [label] });
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
  await world.dependencyView.expectShown(id, 10000);
});

Given('a task {string} in {word} with priority {int}', async ({ world }, title: string, status: string, priority: number) => {
  const id = await world.project.createTask(title, { priority });
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
  await world.dependencyView.expectShown(id, 10000);
});

Given('the dashboard is open in the dependency view', async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
  await world.grouping.expectShown();
});

When('the human groups by {word}', async ({ world }, name: string) => {
  await world.grouping.group(name);
});

When(/^the human groups by (\w+), then (\w+)$/, async ({ world }, first: string, second: string) => {
  await world.grouping.group(first, second);
});

When('the human clicks {word} on the group control', async ({ world }, name: string) => {
  await world.grouping.clickControl(name);
});

When('the human opens the dashboard with group set to {word}', async ({ world }, names: string) => {
  await world.dashboard.open(await world.dashboardUrl(), { group: names });
});

When('the human creates a task {string} with the label {word} with the CLI', async ({ world }, title: string, label: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [label] }));
});

Then(/^the group control offers ([\w-]+(?:, [\w-]+)*)$/, async ({ world }, names: string) => {
  await world.grouping.expectControlOffers(names.split(', '));
});

Then('the group control does not offer {word}', async ({ world }, name: string) => {
  await world.grouping.expectControlDoesNotOffer(name);
});

Then(new RegExp(`^the box titled "([^"]*)" does not hold (${chipList})$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectBoxDoesNotHold(title, titles(list).map((t) => world.tasks.get(t)!));
});

Then(new RegExp(`^within two seconds (?:a|the) box titled "([^"]*)" holds (${chipList})$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectBoxHoldsWithin(title, titles(list).map((t) => world.tasks.get(t)!), 2000);
});

Then('no box is drawn', async ({ world }) => {
  await world.grouping.expectNoBox();
});

Then('no box is inside another', async ({ world }) => {
  await world.grouping.expectNoBoxInsideAnother();
});

Then('no box titled {string} is drawn', async ({ world }, title: string) => {
  await world.grouping.expectNoBoxTitled(title);
});

Then(new RegExp(`^the chips of ((?:"[^"]*"(?:, | and )?)+) are shown$`), async ({ world }, list: string) => {
  for (const title of titles(list)) await world.dependencyView.expectShown(world.tasks.get(title)!);
});

Then(new RegExp(`^a box titled "([^"]*)" holds (${chipList})$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectTopBoxHolds(title, titles(list).map((t) => world.tasks.get(t)!), false);
});

Then(new RegExp(`^a box titled "([^"]*)" (?:at the top level )?holds (${chipList}) directly$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectTopBoxHolds(title, titles(list).map((t) => world.tasks.get(t)!), true);
});

Then(new RegExp(`^a box titled "([^"]*)" holds (${chipList}) and no other box$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectTopBoxHasNoBox(title, titles(list).map((t) => world.tasks.get(t)!));
});

Then(new RegExp(`^a box titled "([^"]*)" holds (${chipList}) and no other$`), async ({ world }, title: string, list: string) => {
  await world.grouping.expectTopBoxHasChipsOnly(title, titles(list).map((t) => world.tasks.get(t)!));
});

Then(/^a box titled "([^"]*)" holds a box titled "([^"]*)" with (.+)$/, async ({ world }, outer: string, inner: string, list: string) => {
  const outerId = await world.grouping.expectTopBoxHolds(outer, [], false);
  world.noted.set('box', outerId);
  await world.grouping.expectInnerBoxHolds(outerId, inner, titles(list).map((t) => world.tasks.get(t)!));
});

Then(/^that box also holds a box titled "([^"]*)" with (.+)$/, async ({ world }, inner: string, list: string) => {
  await world.grouping.expectInnerBoxHolds(world.noted.get('box')!, inner, titles(list).map((t) => world.tasks.get(t)!));
});

Then('the chip of {string} is outside every box', async ({ world }, title: string) => {
  await world.grouping.expectOutsideEveryBox(world.tasks.get(title)!);
});

Then(/^the group control shows (\w+) as (\d+)(?: and (\w+) as (\d+))?$/, async ({ world }, first: string, n: string, second?: string, m?: string) => {
  await world.grouping.expectControlOrder(first, Number(n));
  if (second) await world.grouping.expectControlOrder(second, Number(m));
});

Then('the address carries group set to {word}', async ({ world }, names: string) => {
  world.grouping.expectAddressGroup(names);
});

Then('the header has no group control', async ({ world }) => {
  await world.grouping.expectNoControl();
});

Then(
  'the box titled {string} has the same gap, within one pixel, between its left edge and its leftmost chip, its right edge and its rightmost chip, and its bottom edge and its lowest chip',
  async ({ world }, title: string) => {
    world.noted.set('box', await world.grouping.expectEqualPadding(title, false));
  },
);

Then("the box's title sits above its chips, aligned with their left edge", async ({ world }) => {
  await world.grouping.expectTitleAboveContent(world.noted.get('box')!);
});

Then('the gap between the title and the first chip is no larger than the side gaps', async ({ world }) => {
  await world.grouping.expectTitleGapNoLargerThanSides(world.noted.get('box')!);
});

Then('the inner box titled {string} has the same gap, within one pixel, on its left, its right and its bottom', async ({ world }, title: string) => {
  await world.grouping.expectEqualPadding(title, true);
});

Then(
  'the outer box titled {string} has the same gap, within one pixel, on its left, its right and its bottom around its inner boxes',
  async ({ world }, title: string) => {
    await world.grouping.expectEqualPadding(title, false);
  },
);

Then('the box titled {string} is at least as wide as its title', async ({ world }, title: string) => {
  world.noted.set('box', await world.grouping.expectWiderThanTitle(title));
});

Then('its left gap equals its right gap within one pixel', async ({ world }) => {
  await world.grouping.expectEqualSideGaps(world.noted.get('box')!);
});

When('the graph moves down without a pause', async ({ world }) => {
  await world.grouping.moveGraphWithoutPause();
});

Given('the dashboard redraws without a pause', async ({ world }) => {
  await world.dependencyView.redrawWithoutPause();
});
