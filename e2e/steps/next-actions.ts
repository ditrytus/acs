import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const idOf = (world: World, title: string) => world.tasks.get(title)!;

// The server makes a note mandatory for every send-back, and the delivery
// workflow of the fixture project has one, so there is nothing to set up.
Given('a workflow whose move {string} needs a note', async ({}, _move: string) => {});

Given('a task {string} in new that is blocked by a task that is not done', async ({ world }, title: string) => {
  const blocker = await world.project.createTask('Blocker');
  const id = await world.project.createTask(title, { blockedBy: [blocker] });
  await world.project.moveToStatus(id, 'new');
  world.remember(title, id);
});

Given('a task {string} in review with a PR link', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'review');
  await world.project.acs('link', world.current, 'pr', 'https://example.com/pull/7');
});

Given('a task {string} whose developer session waits in its window, with a window the server can show', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  world.remember(title, id);
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
  await world.project.recordWaiting('developer', id);
  await world.next.serveFocusableSessions();
});

When('the human selects the row of {string}', async ({ world }, title: string) => {
  await world.next.selectRow(idOf(world, title));
});

When('the human moves the pointer to the row of {string}', async ({ world }, title: string) => {
  await world.next.pointAt(idOf(world, title));
});

When('the human presses the move {string} on the row of {string}', async ({ world }, move: string, title: string) => {
  await world.next.pressMove(idOf(world, title), move);
  world.remember(title, idOf(world, title));
  world.noted.set('move', move);
});

When('the human presses the move {string} on the row of {string}, types {string} and sends', async ({ world }, move: string, title: string, text: string) => {
  await world.next.pressMove(idOf(world, title), move);
  await world.next.typeInBox(text);
  await world.next.sendBox();
});

When('the human types {string} and sends', async ({ world }, text: string) => {
  await world.next.typeInBox(text);
  await world.next.sendBox();
  await world.next.expectNoBox();
});

When('the human types {string}', async ({ world }, text: string) => {
  await world.next.typeInBox(text);
});

When('the human types {string} in the box of {string} on {string} and closes it', async ({ world }, text: string, move: string, title: string) => {
  await world.next.pressMove(idOf(world, title), move);
  await world.next.typeInBox(text);
  await world.next.closeBox();
});

When('the human writes the note {string} from the row of {string}', async ({ world }, note: string, title: string) => {
  world.remember(title, idOf(world, title));
  await world.next.pressNote(idOf(world, title));
  await world.next.typeInBox(note);
  await world.next.sendBox();
  await world.next.expectNoBox();
});

When('the human opens the menu of the row of {string}', async ({ world }, title: string) => {
  await world.next.openMenu(idOf(world, title));
});

When('the human presses the key for the next row twice', async ({ world }) => {
  await world.next.press('j');
  await world.next.press('j');
});

When('the human presses the key for a note', async ({ world }) => {
  await world.next.press('n');
});

When('the human types {string} in it', async ({ world }, text: string) => {
  await world.next.press(text);
});

When('the human presses the window button on the row of {string}', async ({ world }, title: string) => {
  await world.next.pressWindow(idOf(world, title));
});

Then('the row of {string} shows its actions', async ({ world }, title: string) => {
  await world.next.expectActions(idOf(world, title));
});

Then('a box with a note field is open for that move', async ({ world }) => {
  await world.next.expectMoveBox(world.current, world.noted.get('move')!);
});

Then('the row of {string} shows the status {word}', async ({ world }, title: string, status: string) => {
  await world.next.expectStatus(idOf(world, title), status);
});

Then('the send button is off', async ({ world }) => {
  await world.next.expectSend(false);
});

Then('the send button is on', async ({ world }) => {
  await world.next.expectSend(true);
});

Then('the box is empty', async ({ world }) => {
  await world.next.expectBoxText('');
});

Then('the box holds {string}', async ({ world }, text: string) => {
  await world.next.expectBoxText(text);
});

Then('the box shows the refusal of the board', async ({ world }) => {
  const refused = await world.project.acsOutcome('move', world.current, 'in-development');
  expect(refused.code).not.toBe(0);
  await world.next.expectRefusal(refused.stderr.replace(/^acs[^:]*:\s*/, '').trim().split('\n')[0]);
});

Then('acs show says the task has the note {string}', async ({ world }, note: string) => {
  await expect
    .poll(async () => ((await world.project.show(world.current)).history ?? []).some((e) => e.type === 'task.noted' && e.summary.includes(note)))
    .toBe(true);
});

Then('the menu lists the moves of {string} under one heading and its links under another', async ({ world }, _title: string) => {
  await world.next.expectMenu(['send-back', 'accept', 'refuse-me'], ['pr']);
});

Then('the note box of {string} is open', async ({ world }, title: string) => {
  await world.next.expectNoteBox(idOf(world, title));
});

Then('no other box opens', async ({ world }) => {
  await world.next.expectBoxText('n');
  await world.next.expectOneBox();
});

Then('the page asked the server to show the developer\'s window of {string}', async ({ world }, title: string) => {
  await world.next.expectFocusAsked({ task: idOf(world, title), agent: 'developer' });
});
