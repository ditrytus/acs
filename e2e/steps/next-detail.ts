import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const idOf = (world: World, title: string) => world.tasks.get(title)!;

// An id that no task of a fixture project has.
const NO_TASK = 'E-999';

const HUMAN_TEXT = 'The human reads this part first.';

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

Then("the head of the detail shows the developer's session", async ({ world }) => {
  await world.nextDetail.expectOwnerSession('developer');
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
