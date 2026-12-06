import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';

Given('the new dashboard is open in a window {int} pixels wide with the detail of {string} open', async ({ world }, width: number, title: string) => {
  await createTaskIn(world, title, 'new');
  await world.next.resizeTo(width);
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.nextDetail.open(idOf(world, title));
});

Then('the detail is as wide as the window', async ({ world }) => {
  await world.nextDetail.expectWholeWidth();
});

Then('the detail is as wide as the window and still shows {string}', async ({ world }, title: string) => {
  await world.nextDetail.expectWholeWidth();
  await world.nextDetail.expectTitle(title);
});

Then('the list is not shown', async ({ world }) => {
  await world.next.expectListHidden();
});

Then("the handle of the detail's width is not shown", async ({ world }) => {
  await world.nextDetail.expectHandleHidden();
});

Then('the list is shown and the row of {string} is selected', async ({ world }, title: string) => {
  await world.nextDetail.expectNoDetail();
  await world.next.expectListShown();
  await world.next.expectSelected(idOf(world, title));
});

Then('the list and the detail are side by side', async ({ world }) => {
  await world.nextDetail.expectBesideList();
});

Then('every tab of the detail is whole inside the window', async ({ world }) => {
  await world.nextDetail.expectTabsWhole();
});

Then('the tabs of the detail are on more than one line', async ({ world }) => {
  await world.nextDetail.expectTabsOnMoreLines();
});

Then('the detail shows the map of {string}', async ({ world }, title: string) => {
  await world.nextMap.expectSelfCard(title);
});

Then('the list shows the row of {string}', async ({ world }, title: string) => {
  await world.next.expectRow(idOf(world, title), title);
});

Then('the banner is in sight above the detail', async ({ world }) => {
  await world.nextDetail.expectBannerAbove();
});

Given('the human presses the note button of the detail', async ({ world }) => {
  await world.nextDetail.pressNote();
});

Then('the box of a note is open', async ({ world }) => {
  await world.next.expectNoteBoxOpen();
});

Given('the human opens the address of the detail of {string}', async ({ world }, title: string) => {
  await world.nextDetail.visitTask(idOf(world, title));
  await world.nextDetail.expectTask(idOf(world, title));
});

Then('the emoji picker is not shown', async ({ world }) => {
  await world.next.expectNoPicker();
});
