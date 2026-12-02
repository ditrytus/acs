import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// The titles of the tasks of a scenario that does not name them, by status.
const unnamed = { new: 'Fresh', 'in-development': 'Built', 'in-review': 'Read' };

// Only the sessions workflow of the fixture profile has the status in-review,
// so a task that goes there is of the type session.
const reviewable = 'session';

async function openWithUnticked(world: World, value: string, block: string): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.untick(block, value);
  await world.next.noteRows();
}

Given(
  'tasks {string} and {string} in new, and a task {string} in development',
  async ({ world }, first: string, second: string, third: string) => {
    for (const title of [first, second]) await createTaskIn(world, title, 'new');
    await createTaskIn(world, third, 'in-development');
  },
);

Given('tasks {string} in new and {string} in development', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new');
  await createTaskIn(world, second, 'in-development');
});

Given('a task {string} in new and a task {string} in development', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new');
  await createTaskIn(world, second, 'in-development', { type: reviewable });
});

Given('tasks in new and in development', async ({ world }) => {
  for (const status of ['new', 'in-development'] as const) await createTaskIn(world, unnamed[status], status);
});

Given('tasks in new, in development and in review', async ({ world }) => {
  for (const [status, title] of Object.entries(unnamed)) await createTaskIn(world, title, status, { type: reviewable });
});

Given('the new dashboard is open with {string} unticked in the Status block', async ({ world }, value: string) => {
  await openWithUnticked(world, value, 'Status');
});

When('the human unticks {string} in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.untick(block, value);
});

When('the human chooses "only" on {string} in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.chooseOnly(block, value);
});

When(
  'the human tabs from the tick of {string} in the {word} block and presses Enter',
  async ({ world }, value: string, block: string) => {
    await world.next.chooseOnlyByKeyboard(block, value);
  },
);

When('the human chooses "all" in the {word} block', async ({ world }, block: string) => {
  await world.next.chooseAll(block);
});

When('the human moves {string} to review', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'in-review');
});

When('the human reloads the page', async ({ world }) => {
  await world.next.reload();
});

When('the human presses the key for the left column', async ({ world }) => {
  await world.next.pressColumnKey();
});

Then(
  'the {word} block lists {string} with the count {int} and {string} with the count {int}',
  async ({ world }, block: string, first: string, firstCount: number, second: string, secondCount: number) => {
    await world.next.expectCount(block, first, firstCount);
    await world.next.expectCount(block, second, secondCount);
  },
);

Then('every value of the {word} block is ticked', async ({ world }, block: string) => {
  await world.next.expectAllTicked(block);
});

Then('the {word} block lists {string}, ticked', async ({ world }, block: string, value: string) => {
  await world.next.expectTicked(block, value, true);
});

Then('{string} is unticked in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.expectTicked(block, value, false);
});

Then('the list shows {int} rows', async ({ world }, count: number) => {
  await world.next.expectShownCount(count);
});

Then('the list shows {string} and not {string}', async ({ world }, shown: string, hidden: string) => {
  await world.next.expectShownOnly([world.tasks.get(shown)!], [world.tasks.get(hidden)!]);
});

Then('the list shows only the task in review', async ({ world }) => {
  const others = [unnamed.new, unnamed['in-development']];
  await world.next.expectShownOnly([world.tasks.get(unnamed['in-review'])!], others.map((t) => world.tasks.get(t)!));
});

Then('the list shows only the task in new', async ({ world }) => {
  await world.next.expectShownOnly([world.tasks.get(unnamed.new)!], [world.tasks.get(unnamed['in-development'])!]);
});

Then('no box is open', async ({ world }) => {
  await world.next.expectNoBox();
});

Then('the list shows both tasks', async ({ world }) => {
  await world.next.expectShownOnly([world.tasks.get(unnamed.new)!, world.tasks.get(unnamed['in-development'])!], []);
});

Then('the row of {string} is the same element as before', async ({ world }, title: string) => {
  await world.next.expectSameRow(world.tasks.get(title)!);
});

Then('the left column is hidden and the list is wider', async ({ world }) => {
  await world.next.expectColumnHidden();
});

Then('the left column is shown', async ({ world }) => {
  await world.next.expectColumnShown();
});

Given('a browser that refuses its storage', async ({ world }) => {
  await world.next.refuseStorage();
});

When('the human opens the {word} block', async ({ world }, block: string) => {
  await world.next.openBlock(block);
});
