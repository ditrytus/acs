import { expect } from '@playwright/test';
import { Given, When, Then, idOf, developing } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import type { CardKind } from '../support/next-cards-page.ts';

const assume = (world: World, id: string, text: string) => world.project.acsAs('developer', id, 'assume', id, text);

// sequenceOf is the sequence number of the first event of the current task
// whose history line has the text.
async function sequenceOf(world: World, text: string): Promise<number> {
  const history = (await world.project.show(world.current)).history ?? [];
  return history.find((event) => event.summary.includes(text))!.sequence;
}

async function expectHistory(world: World, line: string): Promise<void> {
  await expect.poll(() => world.project.summaries(world.current)).toContainEqual(expect.stringContaining(line));
}

Given('a task {string} in development with an open assumption {string}', async ({ world }, title: string, text: string) => {
  await assume(world, await developing(world, title), text);
});

Given('a task {string} in development with open assumptions {string} and {string}', async ({ world }, title: string, first: string, second: string) => {
  const id = await developing(world, title);
  await assume(world, id, first);
  await assume(world, id, second);
});

Given('a task {string} in development with the open assumption {string}', async ({ world }, title: string, text: string) => {
  await assume(world, await developing(world, title), text);
});

Given('a task {string} in development with the open assumptions {string} and {string}', async ({ world }, title: string, first: string, second: string) => {
  const id = await developing(world, title);
  await assume(world, id, first);
  await assume(world, id, second);
});

Given('a task {string} that waits for an answer of the human', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, 'Which port?');
});

Given('the human has opened and closed the detail of {string}', async ({ world }, title: string) => {
  await world.nextDetail.open(idOf(world, title));
  await world.nextCards.expectSomeCard();
  await world.nextDetail.close();
});

// The page must hear of a change before the detail opens again, so that the
// scenario is about what the detail kept.
When('the assumption {string} of {string} is acknowledged', async ({ world }, text: string, title: string) => {
  const id = idOf(world, title);
  await world.project.acs('ack', id, String(await sequenceOf(world, text)));
  await world.next.waitForBoard();
});

When('the question of {string} is answered', async ({ world }, title: string) => {
  await world.project.acs('answer', idOf(world, title), '8080');
  await world.next.waitForBoard();
});

When('the human opens the detail of {string} while the answer about what waits is held back', async ({ world }, title: string) => {
  await world.next.holdReads(['/api/needs-you']);
  await world.nextDetail.open(idOf(world, title));
  await world.nextDetail.waitDrawn();
});

Then('the detail has no card for {string}', async ({ world }, text: string) => {
  await expect(world.nextCards.card('assumption', text)).toHaveCount(0);
});

Then('the detail has the card for {string}', async ({ world }, text: string) => {
  await expect(world.nextCards.card('assumption', text)).toBeVisible();
});

Given('the detail of {string} is open on the new dashboard', async ({ world }, title: string) => {
  // A fixture project has no window to show, so the page is told that each
  // session has one.
  await world.next.serveFocusableSessions();
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
});

Given('the human has written {string} in the box of the question', async ({ world }, text: string) => {
  await world.nextCards.write(text, 'question');
});

Given('the human has written {string} in the box of {string}', async ({ world }, text: string, assumption: string) => {
  await world.nextCards.write(text, 'assumption', assumption);
});

When('the human opens the detail of {string} on the new dashboard', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(idOf(world, title));
});

When('the human writes {string} in the box of the question and presses {string}', async ({ world }, text: string, button: string) => {
  await world.nextCards.write(text, 'question');
  await world.nextCards.press('question', button);
});

When('the human presses {string} with an empty box', async ({ world }, button: string) => {
  await world.nextCards.press('question', button);
});

When('the human presses {string} on the card of the assumption', async ({ world }, button: string) => {
  await world.nextCards.press('assumption', button);
});

When('the human writes {string} in the box of the assumption and presses {string}', async ({ world }, text: string, button: string) => {
  await world.nextCards.write(text, 'assumption');
  await world.nextCards.press('assumption', button);
});

When('the human writes {string} in the box of {string} and presses its {string}', async ({ world }, text: string, assumption: string, button: string) => {
  await world.nextCards.write(text, 'assumption', assumption);
  await world.nextCards.press('assumption', button, assumption);
});

When('the human writes {string} in the box of the status card and presses the move to new', async ({ world }, text: string) => {
  await world.nextCards.write(text, 'status');
  await world.nextCards.pressMove('accept-proposal');
});

When('the human presses the move {string} on the status card with an empty box', async ({ world }, move: string) => {
  await world.nextCards.pressMove(move);
});

When('the human presses the window button on the card of the permission', async ({ world }) => {
  await world.nextCards.pressWindow();
});

When('an agent writes a note on {string}', async ({ world }, title: string) => {
  const id = idOf(world, title);
  await world.project.acsAs('developer', id, 'note', id, 'A note.');
  // A check of what a redraw leaves alone must come after the redraw.
  await world.nextDetail.waitDrawn();
});

When('the developer withdraws the assumption {string}', async ({ world }, text: string) => {
  await world.project.acsAs('developer', world.current, 'withdraw', world.current, String(await sequenceOf(world, text)), 'No longer.');
});

When('the human types {string} in the box of the question and presses the key for send', async ({ world }, text: string) => {
  await world.nextCards.write(text, 'question');
  await world.nextCards.pressSendKey();
});

When('the human types {string} in the box of the assumption and presses the key for send', async ({ world }, text: string) => {
  await world.nextCards.write(text, 'assumption');
  await world.nextCards.pressSendKey();
});

When('the human presses the key for send in the box of the assumption', async ({ world }) => {
  await world.nextCards.focusBox('assumption');
  await world.nextCards.pressSendKey();
});

When("an agent's answer closes the question, and the human presses {string}", async ({ world }, button: string) => {
  await world.nextCards.pressOnStaleCard(() => world.project.acsAs('coordinator', world.current, 'answer', world.current, '9000'), 'question', button);
});

Given('the detail has the card of the question', async ({ world }) => {
  await world.nextCards.expectCards('question', 1);
});

Then('the detail has no card', async ({ world }) => {
  await world.nextCards.expectNoCard();
});

Then("the task's history has the answer {string} to that question", async ({ world }, answer: string) => {
  await expectHistory(world, `: ${answer}`);
  await expectHistory(world, 'human answered');
});

Then('the detail has no card for the {word}', async ({ world }, kind: string) => {
  await world.nextCards.expectCards(kind as CardKind, 0);
});

Then('the card says that an answer needs a text', async ({ world }) => {
  await world.nextCards.expectSaid('question', 'An answer needs a text');
});

Then("the task's history has no answer", async ({ world }) => {
  expect((await world.project.summaries(world.current)).filter((line) => line.includes(' answered '))).toEqual([]);
});

Then("the task's history says that the human acknowledged the assumption", async ({ world }) => {
  await expectHistory(world, 'human acked the assumptions');
});

Then("the task's history says that the human rejected the assumption with the note {string}", async ({ world }, note: string) => {
  await expectHistory(world, `human rejected assumption #${await sequenceOf(world, 'assumed on')} on **${world.current}**: ${note}`);
});

Then("the task's history says that the human rejected {string} with the note {string}", async ({ world }, assumption: string, note: string) => {
  await expectHistory(world, `human rejected assumption #${await sequenceOf(world, assumption)} on **${world.current}**: ${note}`);
});

Then('the detail still has the card of {string}', async ({ world }, assumption: string) => {
  await expect(world.nextCards.card('assumption')).toHaveCount(1);
  await expect(world.nextCards.card('assumption', assumption)).toBeVisible();
});

Then('the detail has no card of {string}', async ({ world }, assumption: string) => {
  await expect(world.nextCards.card('assumption', assumption)).toHaveCount(0);
});

Then('the task {string} is in new, with the note {string}', async ({ world }, title: string, note: string) => {
  const id = idOf(world, title);
  await expect.poll(async () => (await world.project.show(id)).status).toBe('new');
  await expectHistory(world, `(accept-proposal): ${note}`);
});

Then('the card says that this move needs a note', async ({ world }) => {
  await world.nextCards.expectSaid('status', 'needs a note');
});

Then('the task {string} is still in review', async ({ world }, title: string) => {
  expect((await world.project.show(idOf(world, title))).status).toBe('review');
});

Then(
  'the move button of {string} stays disabled after a move, also when the human looks at {string} before the answer',
  async ({ world }, title: string, other: string) => {
    await world.nextCards.expectDisabledAfterLookingAway(idOf(world, title), idOf(world, other), 'accept-proposal');
  },
);

Then('the window of that session is asked for', async ({ world }) => {
  await world.next.expectFocusAsked({ task: world.current, agent: 'developer' });
});

const expectAnswerBox = ({ world }: { world: World }, text: string) => world.nextCards.expectBox('question', text);

Then('the box of the question has {string}', expectAnswerBox);

Then('the box is the same element as before, and still has the focus', async ({ world }) => {
  await world.nextCards.expectSameBoxWithFocus();
});

Then('the page has opened no box, and the left column is shown', async ({ world }) => {
  await world.next.expectNoBox();
  await world.next.expectColumnVisible();
});

Then('the page says that the question is already closed', async ({ world }) => {
  await world.nextCards.expectSaid('question', 'already closed');
});

Then('the text {string} is not lost', expectAnswerBox);
