import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, developing, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { checkOutcome } from './check.ts';
import { writeFile } from 'node:fs/promises';
import { releaseFile, slowScript, writeAcceptCheck } from '../support/accept-check.ts';

// The fixture's send-back goes from review back to in-development, and the
// server makes a note mandatory for every move backward, so there is nothing
// to set up.
Given('a workflow whose move {string} needs a note', async ({}, _move: string) => {});

Given('a task {string} in new that is blocked by a task that is not done', async ({ world }, title: string) => {
  const blocker = await world.project.createTask('Blocker');
  const id = await world.project.createTask(title, { blockedBy: [blocker] });
  await world.project.moveToStatus(id, 'new');
  world.remember(title, id);
});

const PR_URL = 'https://example.com/pull/7';

// humanMoves returns the names of the moves of the task that the human can make.
async function humanMoves(world: World, id: string): Promise<string[]> {
  const task = await world.project.show(id);
  // An ask has a verb and no name.
  return task.transitions!.flatMap((t) => (t.name && !t.on && t.restrict?.includes('human') ? [t.name] : []));
}

Given('a task {string} in review with a PR link', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'review');
  await world.project.acs('link', world.current, 'pr', PR_URL);
});

async function createWaitingTask(world: World, title: string): Promise<void> {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  world.remember(title, id);
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
  await world.project.recordWaiting('developer', id);
}

Given('a task {string} whose developer session waits in its window, with a window the server can show', async ({ world }, title: string) => {
  await createWaitingTask(world, title);
  await world.next.serveFocusableSessions();
});

Given('a task {string} whose developer session waits in its window, with no window the server can find', async ({ world }, title: string) => {
  await createWaitingTask(world, title);
  await world.next.serveFocusableSessions({ ref: '' });
});

Given('a task {string} whose developer session waits in its window, with a window the server refuses to show', async ({ world }, title: string) => {
  await createWaitingTask(world, title);
  await world.next.serveFocusableSessions({ refusal: 'no such window' });
});

Given('the new dashboard is open with a clock that a step can move', async ({ world }) => {
  await world.next.installClock();
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
});

Given('the server answers a note late', async ({ world }) => {
  await world.next.holdNotes();
});

When('the human types {string} in the note box of {string} and drags the selection out of it', async ({ world }, text: string, title: string) => {
  await world.next.pressNote(idOf(world, title));
  await world.next.typeInBox(text);
  await world.next.dragOutOfBox();
});

When('the human sends the note {string} from {string}, closes the box, opens it again and sends', async ({ world }, note: string, title: string) => {
  await world.next.pressNote(idOf(world, title));
  await world.next.typeInBox(note);
  await world.next.sendBox();
  await world.next.closeBox();
  await world.next.pressNote(idOf(world, title));
  await world.next.sendByKeys();
});

When('the server answers', async ({ world }) => {
  await world.next.releaseNotes();
});

Then('the row of {string} has no window button', async ({ world }, title: string) => {
  await world.next.expectNoWindowButton(idOf(world, title));
});

Then('the page sent one note', async ({ world }) => {
  await world.next.expectNotesSent(1);
});

Then('the page shows the refusal {string} for a time and then does no more work', async ({ world }, refusal: string) => {
  await world.next.expectPassingNotice(refusal);
});

When('the human selects the row of {string}', async ({ world }, title: string) => {
  await world.next.selectRow(idOf(world, title));
});

When('the human moves the pointer to the row of {string}', async ({ world }, title: string) => {
  await world.next.pointAt(idOf(world, title));
});

When('the human presses the move {string} on the row of {string}', async ({ world }, move: string, title: string) => {
  world.current = idOf(world, title);
  await world.next.pressMove(world.current, move);
  world.noted.set('move', move);
});

When('the human presses the move {string} on the row of {string}, types {string} and sends', async ({ world }, move: string, title: string, text: string) => {
  await world.next.pressMove(idOf(world, title), move);
  await world.next.typeInBox(text);
  world.noted.set('refusal', await world.next.sendForRefusal());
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
  world.current = idOf(world, title);
  await world.next.pressNote(world.current);
  await world.next.typeInBox(note);
  await world.next.sendBox();
  await world.next.expectNoBox();
});

When('the human opens the menu of the row of {string}', async ({ world }, title: string) => {
  await world.next.openMenu(idOf(world, title));
});

Given('the browser refuses the clipboard', async ({ world }) => {
  await world.next.refuseClipboard();
});

When('the human chooses {string}', async ({ world }, label: string) => {
  await world.next.chooseInMenu(label);
});

When('the human chooses the developer\'s window in the menu', async ({ world }) => {
  await world.next.chooseInMenu('⧉ developer window');
});

Then('the clipboard holds the id of {string}', async ({ world }, title: string) => {
  await world.next.expectClipboard(idOf(world, title));
});

Then('the page says that it copied the id of {string}', async ({ world }, title: string) => {
  await world.next.expectNotice(`Copied ${idOf(world, title)}`);
});

Then('the page says that the copy of the id of {string} failed', async ({ world }, title: string) => {
  await world.next.expectNotice(`Could not copy ${idOf(world, title)}`);
});

Then('no menu is open', async ({ world }) => {
  await world.next.expectNoMenu();
});

When('the human presses the key for the next row twice', async ({ world }) => {
  await world.next.press('j');
  await world.next.press('j');
});

When('the human presses the key for a note', async ({ world }) => {
  await world.next.press('n');
});

When('the human types {string} in it', async ({ world }, text: string) => {
  await world.next.type(text);
});

When('the human presses the window button on the row of {string}', async ({ world }, title: string) => {
  await world.next.pressWindow(idOf(world, title));
});

async function openWithTask(world: World, title: string, status: string): Promise<void> {
  await createTaskIn(world, title, status);
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
}

async function expectDetailOf(world: World, title: string): Promise<void> {
  await world.next.expectSelected(idOf(world, title));
  await world.nextDetail.expectTask(idOf(world, title));
}

// A done task has no move, so its shortcuts leave its status in view under the
// pointer.
Given('the new dashboard is open with a task {string}', async ({ world }, title: string) => {
  await openWithTask(world, title, 'done');
});

Given('the new dashboard is open with a task {string} that the human can move', async ({ world }, title: string) => {
  await openWithTask(world, title, 'proposed');
});

Given('the new dashboard is open with the detail of {string} open', async ({ world }, title: string) => {
  await openWithTask(world, title, 'new');
  await world.nextDetail.open(idOf(world, title));
});

When('the human selects {string} and puts the pointer on {string}', async ({ world }, selected: string, pointed: string) => {
  await world.next.selectRow(idOf(world, selected));
  await world.next.pointAt(idOf(world, pointed));
});

When('the human selects {string} with the keys and presses m', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.next.selectRow(world.current);
  await world.next.press('m');
});

When('the human clicks the status of the row of {string}', async ({ world }, title: string) => {
  await world.next.clickStatus(idOf(world, title));
});

When('the human clicks the empty space of the row of {string}', async ({ world }, title: string) => {
  await world.next.clickEmptySpace(idOf(world, title));
});

When('the human clicks the row of {string}', async ({ world }, title: string) => {
  await world.next.clickRow(idOf(world, title));
});

When('the human clicks the menu button of the row of {string}', async ({ world }, title: string) => {
  await world.next.openMenu(idOf(world, title));
});

When('the human presses the note shortcut on the row of {string}', async ({ world }, title: string) => {
  await world.next.pressNote(idOf(world, title));
});

When('the human follows the PR link on the row of {string}', async ({ world }, title: string) => {
  await world.next.followPR(idOf(world, title));
});

Then('the browser opened the PR', async ({ world }) => {
  await world.next.expectOpened(PR_URL);
});

When('the human moves the pointer off the list', async ({ world }) => {
  await world.next.pointAway();
});

When('the human drags over the title of {string} to select its text', async ({ world }, title: string) => {
  await world.next.selectTitleText(idOf(world, title));
});

Then('the row of {string} shows its shortcuts', async ({ world }, title: string) => {
  await world.next.expectActions(idOf(world, title));
});

Then('the row of {string} shows none', async ({ world }, title: string) => {
  await world.next.expectNoActions(idOf(world, title));
});

Then('{string} is selected and its detail is open', async ({ world }, title: string) => {
  await expectDetailOf(world, title);
});

Then('the menu is open and no detail is open', async ({ world }) => {
  await world.next.expectMenuOpen();
  await world.nextDetail.expectNoDetail();
});

Then('no row is selected and no detail is open', async ({ world }) => {
  await world.next.expectNoSelection();
  await world.nextDetail.expectNoDetail();
});

Then('the box of the first move of {string} is open', async ({ world }, title: string) => {
  const [first] = await humanMoves(world, idOf(world, title));
  await world.next.expectMoveBox(idOf(world, title), first);
});

Then('the row of {string} is as high with the pointer on it as without', async ({ world }, title: string) => {
  await world.next.expectSameHeightUnderPointer(idOf(world, title));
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
  const refusal = world.noted.get('refusal')!;
  expect(refusal).toContain('is not done');
  await world.next.expectRefusal(refusal);
});

Then('acs show says the task has the note {string}', async ({ world }, note: string) => {
  await expect
    .poll(async () => ((await world.project.show(world.current)).history ?? []).some((e) => e.type === 'task.noted' && e.summary.includes(note)))
    .toBe(true);
});

Then('the menu lists the moves of {string} under one heading and its links under another', async ({ world }, title: string) => {
  const task = await world.project.show(idOf(world, title));
  const moves = await humanMoves(world, idOf(world, title));
  expect(moves.length).toBeGreaterThan(1);
  await world.next.expectMenu(moves, Object.keys(task.links!));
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

Given('a profile whose status human-review lists the shortcuts {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.project.addReviewMoves();
  await world.project.listShortcuts('human-review', [first, second]);
});

Given('a profile whose status new lists no shortcuts', async ({ world }) => {
  await world.project.listShortcuts('new', []);
});

Given('a profile whose statuses carry no list of shortcuts', async ({ world }) => {
  await world.project.addReviewMoves();
});

Given('a profile whose status new lists the shortcut {string}', async ({ world }, name: string) => {
  await world.project.listShortcuts('new', [name]);
});

Given('a library profile whose status human-review lists the shortcut {string}', async ({ world }, name: string) => {
  await world.project.addReviewMoves();
  await world.project.listShortcuts('human-review', [name]);
  await world.project.moveProfileToLibrary();
});

Given('a project profile whose status human-review lists the shortcut {string}', async ({ world }, name: string) => {
  await world.project.addToProfile(`workflows:\n  delivery:\n    statuses:\n      human-review: {shortcuts: [${name}]}\n`);
});

When('the human puts the pointer on the row of {string} on the new dashboard', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.pointAt(world.current);
});

Then('the row offers {string} then {string}, and no other move', async ({ world }, first: string, second: string) => {
  await world.next.expectRowMoves(world.current, [first, second]);
});

Then('the menu lists the moves {string}, {string} and {string} in that order', async ({ world }, first: string, second: string, third: string) => {
  await world.next.expectMenuMoves([first, second, third]);
});

Then('the row offers no move', async ({ world }) => {
  await world.next.expectRowMoves(world.current, []);
});

Then('the menu of the row lists every move of {string}', async ({ world }, title: string) => {
  await world.next.openMenu(idOf(world, title));
  await world.next.expectMenuMoves(await humanMoves(world, idOf(world, title)));
});

Then('the row offers the first two moves of the profile', async ({ world }) => {
  await world.next.expectRowMoves(world.current, (await humanMoves(world, world.current)).slice(0, 2));
});

Then('the row offers {string} only', async ({ world }, name: string) => {
  await world.next.expectRowMoves(world.current, [name]);
});

Then('the check fails and names the status new and the shortcut {string}', async ({ world }, name: string) => {
  const { code, stdout, stderr } = checkOutcome(world);
  expect(code).not.toBe(0);
  expect(stdout + stderr).toContain(`workflows.delivery: statuses.new: shortcuts: "${name}"`);
});

const LONG_LIST = ['accept', 'human-sends-back', 'human-parks', 'human-checks-it-again-later', 'human-drops-the-review'];

Given('a profile whose status human-review lists five long shortcuts', async ({ world }) => {
  await world.project.addReviewMoves();
  await world.project.addReviewMove('human-checks-it-again-later', 'draft');
  await world.project.addReviewMove('human-drops-the-review', 'dropped');
  await world.project.listShortcuts('human-review', LONG_LIST);
});

Given('a task {string} in human-review with a developer window and a pull request', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await world.project.acs('link', world.current, 'pr', PR_URL);
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
  await world.next.serveFocusableSessions();
});

Then('the row shows the first moves of the list that fit, each with its whole name', async ({ world }) => {
  await world.next.expectFirstMovesThatFit(world.current, LONG_LIST);
});

Then('the row keeps its note, window, PR and menu actions', async ({ world }) => {
  await world.next.expectOtherActionsInsideRow(world.current, ['note', 'window', 'pr', 'more']);
});

Then('the list does not scroll sideways', async ({ world }) => {
  await world.next.expectNoSidewaysScroll();
});

Then('the menu of the row lists the five moves in the order of the list', async ({ world }) => {
  await world.next.openMenu(world.current);
  await world.next.expectMenuMoves(LONG_LIST);
});

When('the human opens the detail of {string} and puts the pointer on its row', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.nextDetail.open(world.current);
  await world.next.pointAtRow(world.current);
});

Then('the row offers its first two moves, each with its whole name', async ({ world }) => {
  await world.next.expectWholeMoves(world.current, (await humanMoves(world, world.current)).slice(0, 2));
});

Then('the row shows only its menu', async ({ world }) => {
  await world.next.expectOnlyMenu(world.current);
});

Given('a task {string} with a move whose check is slow', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'review');
  await writeAcceptCheck(world.project.dir, slowScript(world.project.dir));
});

Given('a task {string} with a move that its check refuses after a moment', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'review');
  await writeAcceptCheck(world.project.dir, 'sleep 1; echo the check says no; exit 1');
});

Given('a task {string} with a question, and a server whose answer does not come yet', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, 'Which colour?');
  await world.next.holdWrites('answer');
});

Given('a task {string} with an assumption, and a server whose answer does not come yet', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'assume', id, 'Blue will do.');
  await world.next.holdWrites('ack');
  await world.next.holdWrites('reject');
});

Given('the human asks the browser for less motion', async ({ world }) => {
  await world.next.preferLessMotion();
});

async function sendAccept(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.pressMove(world.current, 'accept');
  await world.next.typeInBox('ship it');
  await world.next.sendBox();
}

When('the human sends that move from its box', async ({ world }) => {
  await sendAccept(world);
});

When('the human sends that move and closes the box', async ({ world }) => {
  await sendAccept(world);
  await world.next.expectButtonSign('Moving…');
  await world.next.closeBox();
});

async function openDetail(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(world.current);
}

When('the human sends an answer from the card', async ({ world }) => {
  await openDetail(world);
  await world.nextCards.write('blue', 'question');
  await world.nextCards.press('question', 'Answer');
});

When('the human acknowledges the assumption on its card', async ({ world }) => {
  await openDetail(world);
  await world.nextCards.press('assumption', 'Acknowledge');
});

When('the human objects to the assumption on its card', async ({ world }) => {
  await openDetail(world);
  await world.nextCards.write('use red', 'assumption');
  await world.nextCards.press('assumption', 'Object with this text');
});

Then('the button of the box says that the move is in progress', async ({ world }) => {
  await world.next.expectButtonSign('Moving…');
});

Then('the text of the box cannot be changed', async ({ world }) => {
  await world.next.expectBoxReadOnly();
});

Then('after a moment the box says how long the move has run', async ({ world }) => {
  await world.next.expectElapsed(/checks\/pass\.sh.*[2-9]s/);
});

Then('the button of the card says that the answer is in progress', async ({ world }) => {
  await world.nextCards.expectSign('question', 'Answering…');
});

Then('the button of the card says that the acknowledgement is in progress', async ({ world }) => {
  await world.nextCards.expectSign('assumption', 'Acknowledging…');
});

Then('the button of the card says that the rejection is in progress', async ({ world }) => {
  await world.nextCards.expectSign('assumption', 'Rejecting…');
});

Then('the row of {string} shows that an action is in progress until the move ends', async ({ world }, title: string) => {
  const id = idOf(world, title);
  await world.next.expectRowSign(id);
  await writeFile(releaseFile(world.project.dir), '');
  await expect.poll(async () => (await world.project.show(id)).status).toBe('done');
  await world.next.expectNoRowSign(id);
});

Then('the box shows the refusal, keeps the text, and can be sent again', async ({ world }) => {
  await world.next.expectRefusal('the check says no');
  await world.next.expectBoxReady('ship it', 'Move');
});

Then('the sign on the button does not move', async ({ world }) => {
  await world.next.expectStillSign();
});

Given('a task {string} with a window that the server does not show yet', async ({ world }, title: string) => {
  await createWaitingTask(world, title);
  await world.next.serveFocusableSessions();
  await world.next.holdFocus();
});

When('the human presses the window button of the detail with the keyboard', async ({ world }) => {
  await openDetail(world);
  await world.next.pressDetailWindow('developer');
});

Then('the window button says that it opens, keeps its look and the focus, and sends once', async ({ world }) => {
  await world.next.expectDetailWindowBusy('developer');
});

// A path that a line can break only inside a part of it.
const LONG_CHECK = 'checks/verify_the_pull_request_body_has_a_verification_section.sh';

// The page is told the long name, so that the profile keeps its checks.
Given('a task {string} with a move whose slow check has a long name with no break point', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'review');
  await writeAcceptCheck(world.project.dir, slowScript(world.project.dir));
  await world.next.nameRunningCheck(LONG_CHECK);
});

When('the human sends that move from its status card', async ({ world }) => {
  await openDetail(world);
  await world.nextCards.pressMove('accept');
});

Then('after a moment the line that names the check stays clear of the buttons of the box', async ({ world }) => {
  await world.next.expectLongLineFits('.act-box');
});

Then('after a moment the line that names the check stays clear of the buttons of the card', async ({ world }) => {
  await world.next.expectLongLineFits('[data-card="status"]');
});
