import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const HUMAN_TEXT = 'The human reads this part first.';
const EMOJI = '🧪';

const shownBody = (heading: string) => [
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

const summaries = (world: World, title: string) => world.project.summaries(idOf(world, title));

async function expectSummary(world: World, title: string, pattern: RegExp): Promise<void> {
  await expect.poll(async () => (await summaries(world, title)).some((line) => pattern.test(line))).toBe(true);
}

Given(
  'a task {string} with an emoji whose body has a text for the human, a heading {string}, a list of two items, inline code, bold text and a fenced code block',
  async ({ world }, title: string, heading: string) => {
    const id = await world.project.createTask(title, { labels: [`emoji=${EMOJI}`], body: shownBody(heading) });
    world.remember(title, id);
    await world.project.moveToStatus(id, 'new');
  },
);

Then('the head shows the emoji of {string} before its id, above the title {string}', async ({ world }, _task: string, title: string) => {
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

When('the human opens the detail of {string} on its History tab with the sessions shown', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
  await world.notesHistory.openTab('History');
  await world.notesHistory.turnOn('sessions, checks and actions');
});

When('the human opens the detail of {string} on its History tab', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
  await world.notesHistory.openTab('History');
});

Then('the history line of the spawn shows the session name as one piece of text, with no link', async ({ world }) => {
  await world.notesHistory.expectSpawnLineWithoutLink();
  await world.notesHistory.expectLineLinks('spawned', []);
});

When('the human goes to the detail of {string}', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.nextDetail.visitTask(world.current);
  await world.nextDetail.expectTask(world.current);
});

Given('the human notes both ids joined by a slash on {string}', async ({ world }, title: string) => {
  await world.project.acs('note', idOf(world, title), [...world.tasks.values()].join('/'));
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

Then('the task {string} is still in draft', async ({ world }, title: string) => {
  expect((await world.project.show(idOf(world, title))).status).toBe('draft');
});

Then('the task {string} is in new, and the card shows no refusal', async ({ world }, title: string) => {
  await expect.poll(async () => (await world.project.show(idOf(world, title))).status).toBe('new');
  await world.nextCards.expectNoRefusal();
});

Then('acs show lists the move of {string} as done by human', async ({ world }, title: string) => {
  await expectSummary(world, title, new RegExp(`human moved \\*\\*${idOf(world, title)}\\*\\* draft → new`));
});

Then('the board holds the answer {string} on {string}', async ({ world }, answer: string, title: string) => {
  await expectSummary(world, title, new RegExp(`human answered .*: ${answer}$`));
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

Then('the task {string} is in draft, with the note {string}', async ({ world }, title: string, note: string) => {
  await expect.poll(async () => (await world.project.show(idOf(world, title))).status).toBe('draft');
  await expectSummary(world, title, new RegExp(`human moved .* → draft .*: ${note}$`));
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

When('{string} asks the human a second question {string}', async ({ world }, title: string, question: string) => {
  await world.project.acsAs('developer', idOf(world, title), 'ask', idOf(world, title), question);
});

Then('the detail shows the question {string} with an empty box', async ({ world }, question: string) => {
  await world.nextCards.expectQuestion(question);
  await world.nextCards.expectBox('question', '');
});

Then('the box of the question is empty', async ({ world }) => {
  await world.nextCards.expectBox('question', '');
});

Then('that box does not have the focus', async ({ world }) => {
  await world.nextCards.expectNoFocus('question');
});

Given('the reply to the next answer is held back after the board took the answer', async ({ world }) => {
  await world.nextCards.holdAnswer();
});

When('the held reply arrives', async ({ world }) => {
  await world.nextCards.releaseAnswer();
});

Then('the detail shows no refusal', async ({ world }) => {
  await world.nextCards.expectNoRefusal();
});

Given('the replies to the list of tasks are held back after a note on {string}', async ({ world }, title: string) => {
  await world.next.waitForBoard();
  await world.next.holdReads(['/api/tasks']);
  await world.project.acsAs('developer', idOf(world, title), 'note', idOf(world, title), 'A note.');
});

When('{string} asks the human a question {string} while the list is held back', async ({ world }, title: string, question: string) => {
  await world.project.acsAs('developer', idOf(world, title), 'ask', idOf(world, title), question);
});

When('the held replies arrive', async ({ world }) => {
  await world.next.releaseReads();
});

When('one more note is written on {string}', async ({ world }, title: string) => {
  await world.project.acsAs('developer', idOf(world, title), 'note', idOf(world, title), 'One more.');
});

Then('the card of the assumption says that an objection needs a text', async ({ world }) => {
  await world.nextCards.expectSaid('assumption', 'An objection needs a text');
});

Then("the task's history has no rejection", async ({ world }) => {
  expect((await world.project.summaries(world.current)).filter((line) => line.includes(' rejected '))).toEqual([]);
});

When('the developer withdraws the assumption {string} with the note {string}', async ({ world }, text: string, note: string) => {
  const history = (await world.project.show(world.current)).history ?? [];
  const sequence = history.find((event) => event.summary.includes(text))!.sequence;
  await world.project.acsAs('developer', world.current, 'withdraw', world.current, String(sequence), note);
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
