import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// An id that no task of a fixture project has.
const NO_TASK = 'E-999';

const HUMAN_TEXT = 'The human reads this part first.';

Given('a task {string} in in-development whose developer session was resumed by acs', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  const id = await world.project.createTask(title, { type: 'session' });
  world.remember(title, id);
  await world.project.resumeByAcs(
    'developer',
    id,
    () => world.project.acsAs('coordinator', id, 'move', id, 'in-development'),
    () => world.project.acsAs('coordinator', id, 'spawn', id),
  );
});

When('the human opens the detail of {string} in the narrowest panel', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.nextDetail.open(world.current);
  await world.nextDetail.dragNarrowest();
});

Then('the head shows the type {string} between the id and the status', async ({ world }, type: string) => {
  await world.nextDetail.expectType(type);
});

Then('the tooltip of the type names the type {string} and the workflow {string}', async ({ world }, type: string, workflow: string) => {
  await world.nextDetail.expectTypeTooltip(`type ${type}, workflow ${workflow}`);
});

Then('the head shows the whole id and the whole status', async ({ world }) => {
  await world.nextDetail.expectWholeIdAndStatus((await world.project.show(world.current)).status);
});

Then('the type of the head is cut short', async ({ world }) => {
  await world.nextDetail.expectTypeCut();
});

Given('the developer waits for the human', async ({ world }) => {
  await world.project.recordWaiting('developer', world.current);
});

Then("the developer's line says that it waits, not that it starts", async ({ world }) => {
  await world.nextDetail.expectOwnerWaits('developer');
});

Then('acs show gives the developer one session, which waits', async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current, '-o', 'json');
  expect(JSON.parse(stdout).sessions).toEqual([expect.objectContaining({ agent: 'developer', state: 'waiting' })]);
});

Given('{string} has a {string} text', async ({ world }, title: string, heading: string) => {
  await world.project.acs('edit', idOf(world, title), '--body', `${heading}\n${HUMAN_TEXT}`);
});

Given('a task {string} in new whose body has a section for the human and a section {string}', async ({ world }, title: string, section: string) => {
  await createTaskIn(world, title, 'new', { body: `For the human\n${HUMAN_TEXT}\n\n## ${section}\n\n- It works.` });
});

Given('a task {string} in new whose body starts with the heading {string} and has a section {string}', async ({ world }, title: string, heading: string, section: string) => {
  await createTaskIn(world, title, 'new', { body: `## ${heading}\n\n${HUMAN_TEXT}\n\n## ${section}\n\n- It works.` });
});

Then('the detail shows the {string} text', async ({ world }, _heading: string) => {
  await world.nextDetail.expectHumanText(HUMAN_TEXT);
});

Given('a task {string} in new with a long body', async ({ world }, title: string) => {
  const lines = Array.from({ length: 150 }, (_, n) => `Line ${n + 1} for the human.`);
  await createTaskIn(world, title, 'new', { body: ['For the human', ...lines].join('\n') });
});

Given('a task {string} in new with a file link {string}', async ({ world }, title: string, kind: string) => {
  await createTaskIn(world, title, 'new');
  await world.project.acs('link', world.current, kind, 'file:///tmp/page.html');
  await world.nextDetail.keepOpenRequests();
});

Given('the server cannot answer for one task', async ({ world }) => {
  await world.nextDetail.failReads();
});

Then('the head of the detail shows no owner', async ({ world }) => {
  await world.nextDetail.expectOwnerEmpty();
});

Then('the head of the detail says {string} where the row\'s cell says it', async ({ world }, words: string) => {
  await world.nextDetail.expectOwnerSays(words);
  await world.next.expectSessionCell(world.current, words);
});

Then('the head of the detail says {string}', async ({ world }, words: string) => {
  await world.nextDetail.expectOwnerSays(words);
});

Then('the move {string} looks the same in the detail and on the row of {string}', async ({ world }, move: string, title: string) => {
  await world.nextDetail.expectSameLook(move, idOf(world, title));
});

Then('the detail says that the page could not read the task', async ({ world }) => {
  await world.nextDetail.expectReadFailed();
});

Then('the close button of the detail is in view', async ({ world }) => {
  await world.nextDetail.expectCloseInView();
});

When('the human opens the detail of {string}', async ({ world }, title: string) => {
  world.current = idOf(world, title);
  await world.nextDetail.open(world.current);
});

When('the human opens the task', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.nextDetail.open(world.current);
});

Given('the human opens the detail of {string} and scrolls it down', async ({ world }, title: string) => {
  await world.nextDetail.open(idOf(world, title));
  await world.nextDetail.scrollDown();
});

When('the human opens {string}', async ({ world }, label: string) => {
  await world.nextDetail.openBlock(label);
});

When('the human presses the move {string} in the detail', async ({ world }, move: string) => {
  await world.nextDetail.pressMove(move);
});

When('a minute passes under the open detail', async ({ world }) => {
  await world.nextDetail.passMinute();
});

Then('nothing of the detail but its ages was redrawn', async ({ world }) => {
  await world.nextDetail.expectOnlyAgesRedrawn();
});

When('the human drags the edge of the detail to make it wider', async ({ world }) => {
  await world.nextDetail.dragWider();
});

When("the human presses the window button of the developer's session in the detail", async ({ world }) => {
  await world.nextDetail.pressWindow('developer');
});

When('the human presses Enter', async ({ world }) => {
  await world.next.press('Enter');
});

When('the human closes the detail with its button', async ({ world }) => {
  await world.nextDetail.close();
});

When('the human presses the link {string} in the detail', async ({ world }, kind: string) => {
  await world.nextDetail.pressLink(kind);
});

When('the human opens the address of the detail of a task that is not there', async ({ world }) => {
  await world.nextDetail.visitTask(NO_TASK);
});

Then('the detail shows {string} with its status and its {string} text', async ({ world }, title: string, _heading: string) => {
  await world.nextDetail.expectTitle(title);
  await world.nextDetail.expectStatus((await world.project.show(idOf(world, title))).status);
  await world.nextDetail.expectHumanText(HUMAN_TEXT);
});

Then('the list still shows the rows of {string} and {string}', async ({ world }, first: string, second: string) => {
  for (const title of [first, second]) await world.next.expectRow(idOf(world, title), title);
});

Then('the detail does not show the section {string}', async ({ world }, section: string) => {
  await world.nextDetail.expectSection(section, false);
});

Then('the detail shows the section {string}', async ({ world }, section: string) => {
  await world.nextDetail.expectSection(section, true);
});

Then('the detail shows the status {word}', async ({ world }, status: string) => {
  await world.nextDetail.expectStatus(status);
});

Then('the detail has not scrolled', async ({ world }) => {
  await world.nextDetail.expectNotScrolled();
});

Then('the head of the detail is still in view', async ({ world }) => {
  await world.nextDetail.expectHeadInView();
});

Then('the detail of {string} is open with the width the human chose', async ({ world }, title: string) => {
  await world.nextDetail.expectTask(idOf(world, title));
  await world.nextDetail.expectChosenWidth();
});

Then('the detail shows {string}', async ({ world }, title: string) => {
  await world.nextDetail.expectTitle(title);
});

Then('no detail is open', async ({ world }) => {
  await world.nextDetail.expectNoDetail();
});

Then('the row of {string} is still selected', async ({ world }, title: string) => {
  await world.next.expectSelected(idOf(world, title));
});

Then('the page asked the server to open the link {string} of {string}', async ({ world }, kind: string, title: string) => {
  await world.nextDetail.expectOpenAsked(idOf(world, title), kind);
});

Then('the page says that the task is not on the board', async ({ world }) => {
  await world.nextDetail.expectNotice(`${NO_TASK} is not on the board`);
});

// More tasks than the list shows at once.
const MANY = 40;

async function createMany(world: World): Promise<void> {
  for (let n = 1; n <= MANY; n++) await createTaskIn(world, `Task ${n}`, 'new');
}

Given('many tasks in new and a task {string} in development', async ({ world }, title: string) => {
  await createMany(world);
  await createTaskIn(world, title, 'in-development');
});

Given('many tasks in new', async ({ world }) => {
  await createMany(world);
});

Given('the new dashboard is open with the detail of {string} and the list at its top', async ({ world }, title: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.nextDetail.open(idOf(world, title));
  await world.next.scrollList(0);
  await world.next.noteRowsPlace();
  await world.nextDetail.noteTextPlace();
});

Then('the list is taller than its region', async ({ world }) => {
  await world.next.expectListScrolls();
});

Then('the page has no scroll of its own', async ({ world }) => {
  await world.next.expectPageDoesNotScroll();
});

When('the human scrolls the list down by {int} pixels', async ({ world }, pixels: number) => {
  await world.next.scrollListBy(pixels);
});

When('the human scrolls the detail down by {int} pixels', async ({ world }, pixels: number) => {
  await world.nextDetail.scrollDetailBy(pixels);
});

Then('the rows moved up', async ({ world }) => {
  await world.next.expectRowsMoved();
});

Then('the rows did not move', async ({ world }) => {
  await world.next.expectRowsStill();
});

Then('the text of the detail moved up', async ({ world }) => {
  await world.nextDetail.expectTextMoved();
});

Then('the text of the detail did not move', async ({ world }) => {
  await world.nextDetail.expectTextStill();
});

Then('the top bar did not move', async ({ world }) => {
  await world.next.expectTopBarStill();
});

Then('the detail and its handle run from the top bar to the bottom of the window', async ({ world }) => {
  await world.nextDetail.expectDetailFillsTheHeight();
});

When(
  'the human drags the handle of the detail {int} pixels to the left, starting near the bottom of the window',
  async ({ world }, pixels: number) => {
    await world.nextDetail.dragWiderNearTheBottom(pixels);
  },
);

Then('the detail is {int} pixels wider than before', async ({ world }, pixels: number) => {
  await world.nextDetail.expectWiderBy(pixels);
});

Given('the human scrolls the list and selects a row', async ({ world }) => {
  world.current = idOf(world, `Task ${MANY / 2}`);
  await world.next.scrollList(400);
  await world.next.selectRow(world.current);
  await world.nextDetail.noteList();
});

Given('a task {string} in new whose text for the human names {string}', async ({ world }, title: string, named: string) => {
  await createTaskIn(world, title, 'new', { body: `For the human\nSee ${idOf(world, named)}.` });
});

When('the human opens the detail of the selected task', async ({ world }) => {
  await world.nextDetail.open(world.current);
});

When('the human follows the link to {string} in the text of the detail', async ({ world }, title: string) => {
  await world.nextDetail.followTaskLink(idOf(world, title));
});

When('the human goes back in the browser', async ({ world }) => {
  await world.nextDetail.goBack();
});

When('the human goes forward in the browser', async ({ world }) => {
  await world.nextDetail.goForward();
});

Given('the human opened the address of the detail of {string} directly', async ({ world }, title: string) => {
  await world.nextDetail.openByAddress(await world.dashboardUrl(), idOf(world, title));
});

Then('the detail is closed', async ({ world }) => {
  await world.nextDetail.expectClosedOnTheDashboard();
});

Then('the list has the same filter, the same place and the same selected row', async ({ world }) => {
  await world.nextDetail.expectSameList();
});

Then('the browser has left the dashboard', async ({ world }) => {
  await world.nextDetail.expectLeftDashboard();
});

const SMALL_TABLE = '| Name | Value |\n| --- | --- |\n| one | 1 |\n| two | 2 |';
const LONG_ROW = '| Name | Value |\n| --- | --- |\n| one | 1 | the extra cell |';
const BARRED_COMMAND = 'ls | wc -l';
const COMMAND_TABLE = `| Command | What it does |\n| --- | --- |\n| \`${BARRED_COMMAND}\` | counts the files |`;
const PADDED_ROW = `| Step | Command | Note |\n| :---: | --- | --- |\n|    one | \`${BARRED_COMMAND}\` | counts |`;
const SCRIPT_TAG = '<script>window.bodyRan = true</script>';

const WIDE_COLUMNS = Array.from({ length: 12 }, (_, n) => `unbreakable_column_name_${n + 1}`);
const WIDE_TABLE = [WIDE_COLUMNS, WIDE_COLUMNS.map(() => '---'), WIDE_COLUMNS].map((cells) => `| ${cells.join(' | ')} |`).join('\n');

Given('a task {string} whose body has a table of two columns and two rows', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: SMALL_TABLE });
});

Given('a task {string} whose body has a table wider than the detail panel', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: WIDE_TABLE });
});

Given('a task {string} whose body has a table row with one cell more than the header', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: LONG_ROW });
});

Given('a task {string} whose body has a table cell with a command that has a bar in it', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: COMMAND_TABLE });
});

Given('a task {string} whose body has a table row with a padded first cell and a command that has a bar', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: PADDED_ROW });
});

Given('a task {string} with a note that has a table', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new');
  await world.project.acs('note', idOf(world, title), SMALL_TABLE);
});

Given('a task {string} whose body has a script tag', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { body: SCRIPT_TAG });
});

Given('tasks {string} and {string}, and the body of {string} names the id of {string}', async ({ world }, first: string, second: string, holder: string, named: string) => {
  expect([holder, named].sort()).toEqual([first, second].sort());
  await createTaskIn(world, named, 'new');
  await createTaskIn(world, holder, 'new', { body: `See ${idOf(world, named)} first.` });
});

Then('the body shows a table with two columns and two rows', async ({ world }) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectBodyTable(['Name', 'Value'], 2);
});

Then('the body shows the text of that cell', async ({ world }) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectBodyRow(['one', '1 | the extra cell']);
});

Then('the body shows the whole command', async ({ world }) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectBodyCode(BARRED_COMMAND);
});

Then('the detail panel does not scroll sideways, and the table does', async ({ world }) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectOnlyTableScrollsSideways();
});

Then('the note shows a table', async ({ world }) => {
  await world.nextDetail.expectNoteTable(['Name', 'Value'], 2);
});

Then('the body shows the tag as text, and no script of the body runs', async ({ world }) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectInertText(SCRIPT_TAG, 'bodyRan');
});

Then('the id of {string} in the body is a link to {string}', async ({ world }, named: string, target: string) => {
  await world.nextDetail.openBlock('Written for agents');
  await world.nextDetail.expectBodyTaskLink(idOf(world, named), idOf(world, target));
});
