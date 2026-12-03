import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

async function openRecording(world: World): Promise<void> {
  await world.next.recordFlashes();
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
}

async function openOnList(world: World): Promise<void> {
  await openRecording(world);
  await world.next.pointAtList();
}

async function createTask(world: World, title: string): Promise<void> {
  world.remember(title, await world.project.createTask(title));
  await world.next.waitForBoard();
}

Given(
  'a task {string} and a task {string} in development, and the new dashboard is open, ordered by last change',
  async ({ world }, steady: string, mover: string) => {
    // The newer change is first, so that the next change of the other task
    // moves it above.
    for (const [title, minutes] of [[mover, 10], [steady, 5]] as const) {
      const at = new Date(Date.now() - minutes * 60_000).toISOString();
      const { stdout } = await world.project.acsAt(at, 'create', '--title', title, '--type', 'feature');
      const id = stdout.split(/\s+/)[0];
      for (const status of ['new', 'in-development']) await world.project.acsAt(at, 'move', id, status);
      world.remember(title, id);
    }
    await openRecording(world);
    await world.next.orderBy('last change');
    await world.next.expectAbove(idOf(world, steady), idOf(world, mover));
  },
);

Given('the pointer is on the row of {string}', async ({ world }, title: string) => {
  await world.next.pointAt(idOf(world, title));
  await world.next.notePlace(idOf(world, title));
});

Given('a task {string} in development, and the new dashboard is open', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'in-development');
  await openRecording(world);
  await world.next.expectNoFlash();
});

Given('a task {string} in development, and the new dashboard is open with the done tasks hidden', async ({ world }, title: string) => {
  // The filters list a stage only when a task has it.
  await createTaskIn(world, 'Finished', 'done');
  await createTaskIn(world, title, 'in-development');
  await openRecording(world);
  await world.next.untick('Stage', 'done');
});

Given('the pointer is on the list', async ({ world }) => {
  await world.next.pointAtList();
});

Given('the new dashboard is open and the pointer is on the list', async ({ world }) => {
  await openOnList(world);
});

Given('the new dashboard is open, the pointer is on the list and a new task {string} is held', async ({ world }, title: string) => {
  await openOnList(world);
  await createTask(world, title);
  await world.next.expectPill('1 new');
});

Given('a task {string} in development, and the new dashboard is open with the note box of {string} open', async ({ world }, title: string, _same: string) => {
  await createTaskIn(world, title, 'in-development');
  await openRecording(world);
  await world.next.pressNote(idOf(world, title));
  await world.next.pointAway();
});

Given('a task {string} in review, and the new dashboard is open with the cursor in the box of its card', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await openRecording(world);
  await world.next.focusCardBox(idOf(world, title));
  await world.next.pointAway();
});

When('the cursor leaves the box', async ({ world }) => {
  await world.next.leaveBox();
});

When('the task {string} changes on the board, so that the order would change', async ({ world }, title: string) => {
  await world.project.acs('move', idOf(world, title), 'review');
  await world.next.waitForBoard();
});

When('the task {string} moves to review', async ({ world }, title: string) => {
  await world.project.acs('move', idOf(world, title), 'review');
  await world.next.waitForBoard();
});

When('the task {string} is dropped', async ({ world }, title: string) => {
  await world.project.acs('move', idOf(world, title), 'dropped', '--force');
  await world.next.waitForBoard();
});

When('a task {string} is created', async ({ world }, title: string) => {
  await createTask(world, title);
});

When('the pointer leaves the list', async ({ world }) => {
  await world.next.pointAway();
});

When('the human presses {string}', async ({ world }, button: string) => {
  await world.next.pressPillButton(button);
});

When('the age of the row of {string} has changed', async ({ world }, title: string) => {
  await world.next.waitForNewAge(idOf(world, title));
});

Then('the row of {string} is at the same place on the screen', async ({ world }, title: string) => {
  await world.next.expectSamePlace(idOf(world, title));
});

Then('a pill says that a new order is held', async ({ world }) => {
  await world.next.expectPill('new order');
});

Then('a pill says that 1 row left', async ({ world }) => {
  await world.next.expectPill('1 left');
});

Then('a pill says that 1 new row is held', async ({ world }) => {
  await world.next.expectPill('1 new');
});

Then('the page has no pill', async ({ world }) => {
  await world.next.expectNoPill();
});

Then('the row of {string} shows review', async ({ world }, title: string) => {
  await world.next.expectStatus(idOf(world, title), 'review');
});

Then('the row of {string} is still in the list, dimmed', async ({ world }, title: string) => {
  await world.next.expectDimmed(idOf(world, title));
});

Then('the list has no row of {string}', async ({ world }, title: string) => {
  await world.next.expectNoRow(idOf(world, title));
});

Then('the list has the row of {string}', async ({ world }, title: string) => {
  await world.next.expectRow(idOf(world, title), title);
});

Then('the status of the row of {string} flashes once', async ({ world }, title: string) => {
  await world.next.expectOneFlash(idOf(world, title), 'status');
});

Then('nothing flashed', async ({ world }) => {
  await world.next.expectNoFlash();
});

Given('the human watches the new dashboard', async ({ world }) => {
  await openRecording(world);
});

Then('the note box of {string} still has the cursor', async ({ world }, title: string) => {
  await world.next.expectNoteBox(idOf(world, title));
});
