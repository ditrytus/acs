import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const developmentTasks = ['Assumed', 'Quiet'];

async function ask(world: World, title: string): Promise<void> {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'ask', id, 'Which port?');
}

// openOnView makes two tasks in development, one of them with an assumption,
// which keeps it in development and in "Needs you", and one task in new. It then
// opens the view name.
async function openOnView(world: World, name: string): Promise<void> {
  for (const title of developmentTasks) await createTaskIn(world, title, 'in-development');
  const assumed = world.tasks.get('Assumed')!;
  await world.project.acsAs('developer', assumed, 'assume', assumed, 'The port stays.');
  await createTaskIn(world, 'Fresh', 'new');
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.openView(name);
}

// openWithSavedView opens the page with the view name saved and open. It hides
// the tasks in development.
export async function openWithSavedView(world: World, name: string): Promise<void> {
  await openOnView(world, 'All tasks');
  await world.next.untick('Status', 'in-development');
  await world.next.saveAsNewView(name);
}

// openWithSavedViews saves the view first and then the view second, which also
// groups the list by owner.
export async function openWithSavedViews(world: World, first: string, second: string): Promise<void> {
  await openWithSavedView(world, first);
  // A view is offered as a new one only when the list differs from the open one.
  await world.next.groupBy('owner');
  await world.next.saveAsNewView(second);
}

const idsOf = (world: World, titles: string[]): string[] => titles.map((t) => world.tasks.get(t)!);

Given('the new dashboard is open on the view {string}', async ({ world }, name: string) => {
  await openOnView(world, name);
});

Given(
  'the new dashboard is open on the view {string}, with the status development hidden',
  async ({ world }, name: string) => {
    await openOnView(world, name);
    await world.next.untick('Status', 'in-development');
  },
);

Given('the new dashboard is open on a changed view, with a task {string} in the list', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new');
  await openOnView(world, 'All tasks');
  await world.next.untick('Status', 'in-development');
});

Given('the new dashboard is open with a saved view {string}', async ({ world }, name: string) => {
  await openWithSavedView(world, name);
});

Given('the new dashboard is open with a saved view {string}, which is open', async ({ world }, name: string) => {
  await openWithSavedView(world, name);
  await world.next.expectViewOpen(name);
});

Given('the new dashboard is open with the saved views {string} and {string}', async ({ world }, first: string, second: string) => {
  await openWithSavedViews(world, first, second);
});

When('the human saves the view', async ({ world }) => {
  await world.next.saveView();
});

When('the human opens the menu of the view {string}', async ({ world }, name: string) => {
  await world.next.openViewMenu(name);
});

Then('the box for a name holds {string}', async ({ world }, name: string) => {
  await world.next.expectNameBox(name);
});

Then('no menu of a view is open', async ({ world }) => {
  await world.next.expectNoViewMenu();
});

When('the human opens the view {string}', async ({ world }, name: string) => {
  await world.next.openView(name);
});

When('the human clicks the view {string}', async ({ world }, name: string) => {
  await world.next.openView(name);
});

When('the human hides the status development in the filters', async ({ world }) => {
  await world.next.untick('Status', 'in-development');
});

When('the human saves the state as a new view {string}', async ({ world }, name: string) => {
  await world.next.saveAsNewView(name);
});

When('the human types {string} as a new view and does not press Enter', async ({ world }, name: string) => {
  await world.next.typeNewViewName(name);
});

When('the human shows the status development in the filters', async ({ world }) => {
  await world.next.tick('Status', 'in-development');
});

When('the human clicks the row of {string}', async ({ world }, title: string) => {
  await world.next.selectRow(world.tasks.get(title)!);
});

Then('{string} is selected', async ({ world }, title: string) => {
  await world.next.expectSelected(world.tasks.get(title)!);
});

When('the human presses outside the box and the page does not get the release', async ({ world }) => {
  await world.next.pressAndLoseRelease();
});

When('the human presses outside the box and leaves the window before the release', async ({ world }) => {
  await world.next.pressAndLeaveWindow();
});

When('the human moves the pointer', async ({ world }) => {
  await world.next.movePointer();
});

When('the human resets the view', async ({ world }) => {
  await world.next.resetView();
});

When('the human renames the view {string} to {string}', async ({ world }, name: string, renamed: string) => {
  await world.next.renameView(name, renamed);
});

When('the human types {string} as the name of the view {string} and presses Escape', async ({ world }, typed: string, name: string) => {
  await world.next.dropName(name, typed);
});

When('the human double clicks the count of the view {string}', async ({ world }, name: string) => {
  await world.next.doubleClickViewCount(name);
});

When('the human double clicks the name of the view {string}', async ({ world }, name: string) => {
  await world.next.doubleClickView(name);
});

When('the human removes the view {string} in its menu', async ({ world }, name: string) => {
  await world.next.removeView(name);
});

When('a question is asked on {string}', async ({ world }, title: string) => {
  await ask(world, title);
});

Then('the left column has the view {string}', async ({ world }, name: string) => {
  await world.next.expectView(name);
});

Then('the left column has the view {string} with the count {int}', async ({ world }, name: string, count: number) => {
  await world.next.expectViewCount(name, count);
});

Then('the left column has the view {string} and no view {string}', async ({ world }, name: string, gone: string) => {
  await world.next.expectView(name);
  await world.next.expectNoView(gone);
});

Then('the left column has no view {string}', async ({ world }, name: string) => {
  await world.next.expectNoView(name);
});

Then('the view {string} is open', async ({ world }, name: string) => {
  await world.next.expectViewOpen(name);
});

Then('the view {string} shows that it is changed', async ({ world }, name: string) => {
  await world.next.expectViewChanged(name, true);
});

Then('the view {string} does not show that it is changed', async ({ world }, name: string) => {
  await world.next.expectViewChanged(name, false);
});

Then('the view offers {string} and {string}', async ({ world }, first: string, second: string) => {
  for (const action of [first, second]) await world.next.expectViewAction(action, true);
});

Then('the view offers no {string}', async ({ world }, action: string) => {
  await world.next.expectViewAction(action, false);
});

Then('the view {string} has a lock and no menu', async ({ world }, name: string) => {
  await world.next.expectViewLocked(name);
});

Then('no box for a name is open', async ({ world }) => {
  await world.next.expectNoNameBox();
});

Then('the list shows the row of {string} and not the row of {string}', async ({ world }, shown: string, hidden: string) => {
  await world.next.expectShownOnly(idsOf(world, [shown]), idsOf(world, [hidden]));
});

Then('the list shows the tasks in development', async ({ world }) => {
  for (const id of idsOf(world, developmentTasks)) await world.next.expectRowVisible(id, true);
});

Then('the list shows no task in development', async ({ world }) => {
  for (const id of idsOf(world, developmentTasks)) await world.next.expectRowVisible(id, false);
});

Then('the top of the list names the view {string} with the count {int}', async ({ world }, name: string, count: number) => {
  await world.next.expectTopOfList(name, count);
});

Then('the count of the view {string} is orange', async ({ world }, name: string) => {
  await world.next.expectViewCountOrange(name);
});
