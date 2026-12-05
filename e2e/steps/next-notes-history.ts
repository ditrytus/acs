import { Given, When, Then, createTaskIn, developing, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const LONG_NOTE_LINES = 200;
const longNote = Array.from({ length: LONG_NOTE_LINES }, (_, n) => `line ${n + 1}`).join('\n');
const LAST_LINE = `line ${LONG_NOTE_LINES}`;

const write = (world: World, id: string, text: string) => world.project.acsAsWithInput('developer', id, text, 'note', id, '--file', '-');

export async function openDetail(world: World, title: string, tab?: string): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
  if (tab) await world.notesHistory.openTab(tab);
}

Given('a task {string} in development with the notes {string} and then {string}', async ({ world }, title: string, first: string, second: string) => {
  const id = await developing(world, title);
  await write(world, id, first);
  await write(world, id, second);
});

Given('a task {string} in development with a note that has a list of two items', async ({ world }, title: string) => {
  await write(world, await developing(world, title), '- one\n- two');
});

Given('a task {string} in development with a question {string} that has the answer {string}', async ({ world }, title: string, question: string, answer: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, question);
  await world.project.acs('answer', id, answer);
});

Given(
  'a task {string} in development with an assumption {string} that the human rejected with the note {string}',
  async ({ world }, title: string, assumption: string, note: string) => {
    const id = await developing(world, title);
    await world.project.acsAs('developer', id, 'assume', id, assumption);
    const shown = await world.project.show(id);
    const sequence = shown.history!.find((e) => e.type === 'task.assumed')!.sequence;
    await world.project.acs('reject', id, String(sequence), note);
  },
);

Given('a task {string} in development with a note of two hundred lines', async ({ world }, title: string) => {
  await write(world, await developing(world, title), longNote);
});

async function fiftyNotes(world: World, title: string): Promise<string> {
  const id = await developing(world, title);
  for (let n = 1; n <= 50; n++) await write(world, id, `note ${n}`);
  return id;
}

Given('a task {string} in development with fifty notes', async ({ world }, title: string) => {
  await fiftyNotes(world, title);
});

Given('a task {string} in development with fifty notes and an open question {string}', async ({ world }, title: string, question: string) => {
  const id = await fiftyNotes(world, title);
  await world.project.acsAs('developer', id, 'ask', id, question);
});

When('the human answers {string} on {string}', async ({ world }, answer: string, title: string) => {
  await world.project.acs('answer', idOf(world, title), answer);
});

Then('the tab has a line for the answer', async ({ world }) => {
  await world.notesHistory.expectAnswerLine();
});

Given('the human scrolls to the line of the note {string}', async ({ world }, text: string) => {
  await world.notesHistory.scrollToLine(text);
});

Then('the line of the note {string} is where it was', async ({ world }, text: string) => {
  await world.notesHistory.expectLineInPlace(text);
});

Given('a task {string} that the reviewer sent back with the note {string}', async ({ world }, title: string, note: string) => {
  await createTaskIn(world, title, 'review');
  await world.project.letReviewerSendBack();
  const id = idOf(world, title);
  await world.project.acsAs('reviewer', id, 'move', id, 'in-development', '--note', note);
});

Given('a task {string} that was moved to development with no note', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'in-development');
});

Then('the tab has an item for the move back to development, with the note {string}', async ({ world }, note: string) => {
  await world.notesHistory.expectMove('reviewer', 'review → in-development', note);
});

Then('the tab has no item for a move', async ({ world }) => {
  await world.notesHistory.expectNoMove();
});

Given('a task {string} that was created and moved to development', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'in-development');
});

Given('a task {string} in development with a session that started', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
});

Given('the detail of {string} is open on the new dashboard, on the tab {string}', async ({ world }, title: string, tab: string) => {
  await openDetail(world, title, tab);
});

Given('the detail of a task {string} is open on the new dashboard, on the tab {string}', async ({ world }, title: string, tab: string) => {
  await write(world, await developing(world, title), 'first');
  await openDetail(world, title, tab);
});

When('the human opens the tab {string}', async ({ world }, tab: string) => {
  await world.notesHistory.openTab(tab);
});

When('the human presses {string} on the note', async ({ world }, label: string) => {
  await world.notesHistory.pressOnNote(label);
});

When('the human scrolls to the last line of the note', async ({ world }) => {
  await world.notesHistory.scrollToEndOfNote(LAST_LINE);
});

When('the human turns on {string}', async ({ world }, label: string) => {
  await world.notesHistory.turnOn(label);
});

Then('the tab shows {string} above {string}', async ({ world }, above: string, below: string) => {
  await world.notesHistory.expectAbove(above, below);
});

Then('the tab shows {string} first', async ({ world }, text: string) => {
  await world.notesHistory.expectFirst(text);
});

Then('the note shows a list of two items', async ({ world }) => {
  await world.notesHistory.expectList(['one', 'two']);
});

Then('the answer {string} names the question {string}', async ({ world }, answer: string, question: string) => {
  await world.notesHistory.expectAnswer(answer, question);
});

Then('the question {string} reads as answered', async ({ world }, question: string) => {
  await world.notesHistory.expectState('question', question, 'answered');
});

Then('the assumption {string} reads as rejected, with the note {string}', async ({ world }, assumption: string, note: string) => {
  await world.notesHistory.expectState('assumption', assumption, 'rejected', note);
});

Then('the note is clipped', async ({ world }) => {
  await world.notesHistory.expectClipped();
});

Then('the note shows its last line', async ({ world }) => {
  await world.notesHistory.expectWhole(LAST_LINE);
});

Then('the long note is still open, with its last line where it was', async ({ world }) => {
  await world.notesHistory.expectSamePlace(LAST_LINE);
});

Then('the tab has a line for the move to development above a line for the creation', async ({ world }) => {
  await world.notesHistory.expectAbove('→ in-development', 'created');
});

Then('the tab has no line for the start of the session', async ({ world }) => {
  await world.notesHistory.expectSessionStart(false);
});

Then('the tab has a line for the start of the session', async ({ world }) => {
  await world.notesHistory.expectSessionStart(true);
});

Then('the tab {string} is open', async ({ world }, tab: string) => {
  await world.notesHistory.expectTabOpen(tab);
});
