import { Given, When, Then } from '../support/fixtures.ts';

Given('tasks {string} to {string} with the labels {word} to {word}', async ({ world }, first: string, last: string, from: string, to: string) => {
  const name = from.split('=')[0];
  const firstValue = from.split('=')[1].charCodeAt(0);
  const lastValue = to.split('=')[1].charCodeAt(0);
  for (let c = firstValue; c <= lastValue; c++) {
    const value = String.fromCharCode(c);
    const title = value.toUpperCase();
    if (title < first || title > last) continue;
    const id = await world.project.createTask(title, { labels: [`${name}=${value}`] });
    world.remember(title, id);
    await world.dependencyView.expectShown(id, 10000);
  }
});

When('the human adds {word} to the filter', async ({ world }, name: string) => {
  await world.filter.add(name);
});

When('the human opens the dropdown of {word}', async ({ world }, name: string) => {
  await world.filter.openDropdown(name);
});

When('the human hovers the row {word}', async ({ world }, value: string) => {
  await world.filter.hover(value);
});

When('the human clicks only-this on the row {word}', async ({ world }, value: string) => {
  await world.filter.clickOnlyThis(value);
});

When('the human searches the dropdown for {string}', async ({ world }, text: string) => {
  await world.filter.search(text);
});

When("the human clears the dropdown's search", async ({ world }) => {
  await world.filter.clearSearch();
});

When('the human tabs to the checkbox of the row {word}', async ({ world }, value: string) => {
  await world.filter.focusCheckbox(value);
});

When('the human presses Tab, then Enter', async ({ world }) => {
  await world.filter.pressTab();
  await world.filter.pressEnter();
});

Then('no row shows an only-this button', async ({ world }) => {
  await world.filter.expectNoOnlyThisShown();
});

Then('the row {word} shows an only-this button', async ({ world }, value: string) => {
  await world.filter.expectOnlyThisShown(value, true);
});

Then('the rows {word} and {word} show none', async ({ world }, a: string, b: string) => {
  await world.filter.expectOnlyThisShown(a, false);
  await world.filter.expectOnlyThisShown(b, false);
});

Then('the row {word} is checked and the rows {word} and {word} are not', async ({ world }, checked: string, a: string, b: string) => {
  await world.filter.expectChecked([checked], true);
  await world.filter.expectChecked([a, b], false);
});

Then('the row {word} is checked and every other row is not', async ({ world }, value: string) => {
  await world.filter.expectOnlyChecked(value);
});

Then('the dropdown of {word} is still open', async ({ world }, _name: string) => {
  await world.filter.expectDropdownOpen();
});

Then("the dropdown's search is empty", async ({ world }) => {
  await world.filter.expectSearchEmpty();
});

const titlesOf = (text: string): string[] => [...text.matchAll(/"([^"]*)"/g)].map((m) => m[1]);
const fixedProperties = 'category|status|type|workflow|needs-you|priority';

Given('a task {string} of (the )type {word}', async ({ world }, title: string, type: string) => {
  await world.project.ensureTaskType(type, 'delivery');
  world.remember(title, await world.project.createTask(title, { type }));
});

Given('a task {string} of type {word} in {word}', async ({ world }, title: string, type: string, status: string) => {
  const id = await world.project.createTask(title, { type });
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
});

Given(/^tasks ("[^"]*"(?:, "[^"]*")+ and "[^"]*")$/, async ({ world }, list: string) => {
  for (const title of titlesOf(list)) {
    const id = await world.project.createTask(title);
    world.remember(title, id);
    await world.dependencyView.expectShown(id, 10000);
  }
});

When("the human opens the filter's add menu", async ({ world }) => {
  await world.filter.openAddMenu();
});

When(/^the human filters (\S+) to the id of "([^"]*)"$/, async ({ world }, name: string, title: string) => {
  await world.filter.filterTo(name, [world.tasks.get(title)!]);
});

When(/^the human filters (\S+) to ([^"]+)$/, async ({ world }, name: string, values: string) => {
  await world.filter.filterTo(name, values.split(', '));
});

When('the human clears the filter', async ({ world }) => {
  await world.filter.clear();
});

When('the human clicks deselect all', async ({ world }) => {
  await world.filter.clickDeselectAll();
});

When(
  /^the human pastes the ids of ("[^"]*"(?: and "[^"]*")+), separated by a comma, into the dropdown's search$/,
  async ({ world }, list: string) => {
    await world.filter.paste(titlesOf(list).map((title) => world.tasks.get(title)!).join(','));
  },
);

When(
  /^the human types the ids of ("[^"]*" and "[^"]*") separated by a comma into the dropdown's search$/,
  async ({ world }, list: string) => {
    await world.filter.type(titlesOf(list).map((title) => world.tasks.get(title)!).join(','));
  },
);

When("the human presses Enter in the dropdown's search", async ({ world }) => {
  await world.filter.pressEnterInSearch();
});

Then("the dropdown's search is not empty", async ({ world }) => {
  await world.filter.expectSearchNotEmpty();
});

When('the human opens the event panel', async ({ world }) => {
  await world.filter.openEventPanel();
});

Then(/^it lists (.+), then (\w+)$/, async ({ world }, fixed: string, label: string) => {
  await world.filter.expectMenuLists([...fixed.split(', '), label]);
});

Then(/^it lists ([\w-]+(?:, [\w-]+)*)$/, async ({ world }, values: string) => {
  await world.filter.expectRows(values.split(', '));
});

Then('the hidden count says {int} hidden', async ({ world }, count: number) => {
  await world.filter.expectHiddenCount(`${count} hidden`);
});

Then('the chip of {string} is shown and no chip is shown for {string}', async ({ world }, shown: string, hidden: string) => {
  await world.dependencyView.expectShown(world.tasks.get(shown)!);
  await world.dependencyView.expectNotShown(world.tasks.get(hidden)!);
});

Then('within two seconds no chip is shown for {string}', async ({ world }, title: string) => {
  await world.dependencyView.expectNotShown(world.tasks.get(title)!, 2000);
});

Then('no chip is shown at all', async ({ world }) => {
  await world.dependencyView.expectNoChips();
});

Then(new RegExp(`^the address carries (${fixedProperties}) set to (\\S+)$`), async ({ world }, param: string, value: string) => {
  world.filter.expectAddress(param, [value]);
});

Then(/^the address carries id set to the ids of ("[^"]*" and "[^"]*")$/, async ({ world }, list: string) => {
  world.filter.expectAddress('id', titlesOf(list).map((title) => world.tasks.get(title)!));
});

Then(
  /^the address carries status set to (\S+) and label set to (\S+)$/,
  async ({ world }, status: string, label: string) => {
    world.filter.expectAddress('status', [status]);
    world.filter.expectAddressLabel(label);
  },
);

Then('the filter shows the chips {word} and {word} in that order', async ({ world }, first: string, second: string) => {
  await world.filter.expectChipOrder([first, second]);
});

Then("the {word} chip's summary reads {string}", async ({ world }, name: string, summary: string) => {
  await world.filter.expectChipSummary(name, summary);
});

Then('the Needs you tab lists {string} and not {string}', async ({ world }, listed: string, unlisted: string) => {
  await world.filter.expectNeedsYouLists(world.tasks.get(listed)!, true);
  await world.filter.expectNeedsYouLists(world.tasks.get(unlisted)!, false);
});

Then('the panel says {int} hidden by the filter', async ({ world }, count: number) => {
  await world.filter.expectNeedsYouHidden(count);
});

Then('it lists the creation of {string} and not of {string}', async ({ world }, listed: string, unlisted: string) => {
  await world.filter.expectCreationListed(world.tasks.get(listed)!, true);
  await world.filter.expectCreationListed(world.tasks.get(unlisted)!, false);
});
