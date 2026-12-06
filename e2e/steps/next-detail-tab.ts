import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import { expectHistory, withdrawAssumption } from './next-cards.ts';
import { openDetail } from './next-notes-history.ts';

const HUMAN_TEXT = 'The human reads this part first.';
const EMOJI = '🧪';

const shownBody = (heading: string) =>
  [
    'For the human',
    HUMAN_TEXT,
    '',
    `## ${heading}`,
    '',
    '- first item',
    '- second item',
    '',
    'Some `inline code` and **bold text** in a line.',
    '',
    '```',
    'acs list',
    '```',
  ].join('\n');

Given(
  'a task {string} with an emoji whose body has a text for the human, a heading {string}, a list of two items, inline code, bold text and a fenced code block',
  async ({ world }, title: string, heading: string) => {
    await createTaskIn(world, title, 'new', { labels: [`emoji=${EMOJI}`], body: shownBody(heading) });
  },
);

Then('the head shows the emoji of {string} before its id, above its title', async ({ world }, title: string) => {
  await world.nextDetail.expectHeadOrder(EMOJI, idOf(world, title), title);
});

Then('the text for the human is shown before the text for agents', async ({ world }) => {
  await world.nextDetail.expectHumanBeforeAgents(HUMAN_TEXT);
});

Then(
  'the body shows the heading {string}, the list, the inline code, the bold text and the code block',
  async ({ world }, heading: string) => {
    await world.nextDetail.openBlock('Written for agents');
    await world.nextDetail.expectBodyMarkup({ heading, items: ['first item', 'second item'], code: 'inline code', bold: 'bold text', block: 'acs list' });
  },
);

Then('the History tab lists the creation of the task by human', async ({ world }) => {
  await world.notesHistory.openTab('History');
  await world.notesHistory.expectHistoryLine('human', 'created');
});

Given('a task {string} in in-development whose session acs spawned', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await createTaskIn(world, title, 'in-development');
});

When('the human opens the detail of {string} on its History tab', async ({ world }, title: string) => {
  await openDetail(world, title, 'History');
});

Then('the history line of the spawn shows the session name as one piece of text, with no link', async ({ world }) => {
  await world.notesHistory.expectSpawnLineWithoutLink();
});

Given('the human notes the ids of {string} and {string} joined by a slash on {string}', async ({ world }, first: string, second: string, title: string) => {
  await world.project.acs('note', idOf(world, title), `${idOf(world, first)}/${idOf(world, second)}`);
});

Then('the history line of the note links {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.notesHistory.expectLineLinks('noted', [idOf(world, first), idOf(world, second)]);
});

Given(
  'a task {string} whose body names the URL {string} and a link {string} to {string}',
  async ({ world }, title: string, url: string, name: string, target: string) => {
    await createTaskIn(world, title, 'new', { body: `For the human\nRead ${url} and [${name}](${target}).` });
  },
);

Then('the text for the human has a link to {string} that opens in a new tab', async ({ world }, url: string) => {
  await world.nextDetail.expectHumanLink(url, url);
});

Then('the text for the human has a link named {string} to {string} that opens in a new tab', async ({ world }, name: string, url: string) => {
  await world.nextDetail.expectHumanLink(url, name);
});

Then('the detail offers the moves {string}, {string} and {string} in that order', async ({ world }, first: string, second: string, third: string) => {
  await world.nextDetail.expectMoves([first, second, third]);
});

Then('the status card offers the moves {string}, {string} and {string} in that order', async ({ world }, first: string, second: string, third: string) => {
  await world.nextCards.expectMoves([first, second, third]);
});

Then('the status card of {string} is gone, and the task is in new', async ({ world }, title: string) => {
  await expect.poll(async () => (await world.project.show(idOf(world, title))).status).toBe('new');
  await world.nextCards.expectCards('status', 0);
});

Then('acs show lists the move of {string} as done by human', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await expectHistory(world, `human moved **${world.current}** draft → new`);
});

When('the human writes the note {string} in the detail', async ({ world }, note: string) => {
  await world.nextDetail.pressNote();
  await world.next.typeInBox(note);
  await world.next.sendBox();
  await world.next.expectNoBox();
});

Then('acs show lists the answer and the note of {string} as done by human', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await expectHistory(world, 'human answered');
  await expectHistory(world, 'human noted');
});

Then('the board holds the answer {string} on {string}', async ({ world }, answer: string, title: string) => {
  world.current = idOf(world, title);
  await expectHistory(world, `: ${answer}`);
  await expectHistory(world, 'human answered');
});

Given('the human has written {string} in the box of the status card', async ({ world }, text: string) => {
  await world.nextCards.write(text, 'status');
});

When('the human writes {string} in the box of the status card and presses the move {string}', async ({ world }, text: string, move: string) => {
  await world.nextCards.write(text, 'status');
  await world.nextCards.pressMove(move);
});

Then('the box of the status card has {string}', async ({ world }, text: string) => {
  await world.nextCards.expectBox('status', text);
});

When('the human goes to the address of the detail of {string}', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.nextDetail.visitTask(world.current);
  await world.nextDetail.expectTask(world.current);
});

Given('the human typed {string} in the note box of {string}', async ({ world }, text: string, title: string) => {
  await world.nextDetail.open(idOf(world, title));
  await world.nextDetail.pressNote();
  await world.next.typeInBox(text);
  await world.next.closeBox();
});

Then('the note box of the open detail is empty', async ({ world }) => {
  await world.nextDetail.pressNote();
  await world.next.expectBoxText('');
  await world.next.closeBox();
});

Then('the note box of {string} holds {string} when its detail is opened again', async ({ world }, title: string, text: string) => {
  await world.nextDetail.open(idOf(world, title));
  await world.nextDetail.pressNote();
  await world.next.expectBoxText(text);
});

When('{string} asks the human the question {string}', async ({ world }, title: string, question: string) => {
  await world.project.acsAs('developer', idOf(world, title), 'ask', idOf(world, title), question);
});

Then('the detail shows the question {string} with an empty box that has no focus', async ({ world }, question: string) => {
  await world.nextCards.expectQuestion(question);
  await world.nextCards.expectBox('question', '');
  await world.nextCards.expectNoFocus('question');
});

Given('the reply to the next answer is held back after the board took the answer', async ({ world }) => {
  await world.nextCards.holdAnswer();
});

When('the held reply arrives', async ({ world }) => {
  await world.nextCards.releaseAnswer();
});

Given('the replies to the list of tasks are held back after a note on {string}', async ({ world }, title: string) => {
  await world.next.waitForBoard();
  await world.next.countReads();
  await world.next.holdReads(['/api/tasks']);
  await world.project.acsAs('developer', idOf(world, title), 'note', idOf(world, title), 'A note.');
  await world.next.expectReadAsked('/api/tasks');
});

When('the held replies arrive', async ({ world }) => {
  await world.next.releaseReads();
});

When('one more note is written on {string} and shows on its row', async ({ world }, title: string) => {
  await world.project.acsAs('developer', idOf(world, title), 'note', idOf(world, title), 'One more.');
  await world.next.expectNote(title, idOf(world, title), 'One more.');
});

Then('the card of the assumption says that an objection needs a text', async ({ world }) => {
  await world.nextCards.expectSaid('assumption', 'An objection needs a text');
});

When('the developer withdraws the assumption {string} with the note {string}', async ({ world }, text: string, note: string) => {
  await withdrawAssumption(world, text, note);
});

Then(
  'the Notes tab shows the assumption {string} as withdrawn, with {string}, and no button to acknowledge or reject it',
  async ({ world }, text: string, reason: string) => {
    await world.notesHistory.openTab('Notes');
    await world.notesHistory.expectState('assumption', text, 'withdrawn', reason);
    await world.nextCards.expectNoButton(/Acknowledge|Object with this text/);
  },
);

Then('the history has a line that says that the return waits, with the reason', async ({ world }) => {
  await world.notesHistory.expectLineWith('deferred the return');
  await world.notesHistory.expectLineWith('limit in-flight is full');
});

Then('the box of the question is empty', async ({ world }) => {
  await world.nextCards.expectBox('question', '');
});

Then('the detail shows no refusal', async ({ world }) => {
  await world.nextCards.expectNoRefusal();
});
