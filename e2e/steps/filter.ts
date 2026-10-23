import { Given, When, Then } from '../support/fixtures.ts';

Given('tasks {string} to {string} with the labels {word} to {word}', async ({ world }, first: string, last: string, from: string, to: string) => {
  const name = from.split('=')[0];
  const first_value = from.split('=')[1].charCodeAt(0);
  const last_value = to.split('=')[1].charCodeAt(0);
  for (let c = first_value; c <= last_value; c++) {
    const value = String.fromCharCode(c);
    const title = value.toUpperCase();
    if (title < first || title > last) continue;
    world.remember(title, await world.project.createTask(title, { labels: [`${name}=${value}`] }));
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

Then('the chip of {string} is shown', async ({ world }, title: string) => {
  await world.dependencyView.expectShown(world.tasks.get(title)!);
});

Then('the dropdown of {word} is still open', async ({ world }) => {
  await world.filter.expectDropdownOpen();
});

Then("the dropdown's search is empty", async ({ world }) => {
  await world.filter.expectSearchEmpty();
});
