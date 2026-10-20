import { Given, When, Then } from '../support/fixtures.ts';

const titles = (text: string): string[] => [...text.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
const chipList = 'the chips? of (?:"[^"]*"(?:, | and )?)+';

Given('a task {string} with the labels {word} and {word}', async ({ world }, title: string, first: string, second: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [first, second] }));
});

Given('a task {string} with the label {word} that finishes after {string}', async ({ world }, title: string, label: string, earlier: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [label], after: [world.tasks.get(earlier)!] }));
});

Given('the dashboard is open in the dependency view', async ({ world }) => {
  await world.grouping.open(await world.dashboardUrl());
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

Then('within two seconds the box titled {string} holds the chips of {string} and {string}', async ({ world }, title: string, a: string, b: string) => {
  await world.grouping.expectBoxHoldsWithin(title, [a, b].map((t) => world.tasks.get(t)!), 2000);
});

Then('the header has no group control', async ({ world }) => {
  await world.grouping.expectNoControl();
});
