import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { projectName } from '../support/project.ts';
import { firstText } from './assumptions.ts';

const humanParagraph = 'Check the colour before Friday.';
const bodyHeading = 'body heading';

const showBody = (line: string, heading: string) => [
  line,
  humanParagraph,
  '',
  `## ${heading}`,
  '',
  '- first item',
  '- second item',
  '',
  'Run `acs list` for **the list**.',
  '',
  '```',
  'echo fenced',
  '```',
].join('\n');

const clickedMove = 'clicked move';
const namedMove = 'named move';
const clickedStatus = 'status at click';
const clickedHistory = 'history at click';

// summariesOf are the history lines of the task that "the task" names.
const summariesOf = (world: World) => world.project.summaries(world.current);

async function expectSummary(world: World, pattern: RegExp): Promise<void> {
  await expect
    .poll(async () => (await summariesOf(world)).filter((line) => pattern.test(line)).length, { timeout: 5000 })
    .toBeGreaterThan(0);
}

// expectStatus waits for the board to say the task is in status: a write
// from the page lands a moment after its click.
async function expectStatus(world: World, status: string): Promise<void> {
  await expect.poll(async () => (await world.project.show(world.current)).status, { timeout: 5000 }).toBe(status);
}

const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

async function expectMovedWithNote(world: World, status: string, note: string): Promise<void> {
  await expectSummary(world, new RegExp(`human moved \\*\\*${world.current}\\*\\* \\S+ → ${status} .*: ${escaped(note)}$`));
  await expectStatus(world, status);
}

// noteClick records the state a click starts from. The page is open when the
// CLI moves the task, and the chip follows over the event stream, behind the
// CLI: the status is read once the chip shows it.
async function noteClick(world: World, move: string): Promise<void> {
  world.noted.set(clickedMove, move);
  const status = (await world.project.show(world.current)).status;
  await world.dashboard.expectTaskInStatusOf(world.current, status, 'delivery');
  world.noted.set(clickedStatus, status);
  world.noted.set(clickedHistory, String((await summariesOf(world)).length));
}

const clickedMoveName = (world: World) => world.noted.get(clickedMove)!;

Given(
  'a task {string} whose body starts with the line {string}, then a paragraph, a heading {string}, a list of two items, inline code, bold text and a fenced code block',
  async ({ world }, title: string, line: string, heading: string) => {
    world.noted.set(bodyHeading, heading);
    world.remember(title, await world.project.createTask(title, { body: showBody(line, heading) }));
  },
);

Given('a task {string} whose body contains the text {string}', async ({ world }, title: string, text: string) => {
  world.remember(title, await world.project.createTask(title, { body: `Some text: ${text}` }));
});

Given(
  /^a task "([^"]*)" whose body names the URL (\S+) and a markdown link "([^"]*)" to (\S+)$/,
  async ({ world }, title: string, url: string, label: string, target: string) => {
    world.remember(title, await world.project.createTask(title, { body: `See ${url} or [${label}](${target}) for more.` }));
  },
);

Given('the developer assumed {string} on the task', async ({ world }, text: string) => {
  await world.project.acsAs('developer', world.current, 'assume', world.current, text);
});

Then('Needs you lists no assumption of {string}', async ({ world }, title: string) => {
  await world.taskTab.expectNoNeedsYouAssumption(world.tasks.get(title)!);
});

Then(
  'the tab of {string} shows the assumption as withdrawn, with {string}, and no button to acknowledge or reject it',
  async ({ world }, title: string, reason: string) => {
    await world.dashboard.select(world.tasks.get(title)!);
    await world.taskTab.expectWithdrawnAssumption(firstText, reason);
  },
);

When('the human selects the task', async ({ world }) => {
  await world.dashboard.select(world.current);
});

When('the human selects {string}', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  await world.dashboard.select(world.current);
});

When(
  "the human opens the dashboard with select set to the task's id and open_move set to {word}",
  async ({ world }, move: string) => {
    await world.dashboard.open(await world.dashboardUrl(), { select: world.current, open_move: move });
  },
);

Then(
  "the tab's header shows the task's emoji before its id, above the title {string}",
  async ({ world }, title: string) => {
    const chipText = await world.dashboard.chipIdText(world.current);
    await world.taskTab.expectHeader(chipText, title);
  },
);

Then('the paragraph under {string} is shown first, set apart from the rest', async ({ world }, heading: string) => {
  await world.taskTab.expectHumanParagraphFirst(heading, humanParagraph);
});

Then('the body shows the heading, the list, the inline code, the bold text and the code block', async ({ world }) => {
  await world.taskTab.expectRichBody({
    heading: world.noted.get(bodyHeading)!,
    items: ['first item', 'second item'],
    code: 'acs list',
    bold: 'the list',
    block: 'echo fenced',
  });
});

Then("the history lists the task's creation by human", async ({ world }) => {
  await world.taskTab.expectHistoryEntry(new RegExp(`human created .*${world.current}`));
});

Then("the history line of the task's creation starts with its sequence number, once", async ({ world }) => {
  const created = (await world.project.show(world.current)).history!.find((e) => e.type === 'task.created')!;
  await world.taskTab.expectHistoryLineNumberedOnce(world.current, created.sequence);
});

Then(
  "the history line for the developer's spawn shows the session name as one piece of text, with no link and no emoji inside it",
  async ({ world }) => {
    await world.taskTab.expectSpawnLineNamesSession(`acs-${projectName}-${world.current}-developer`);
  },
);

Then('the same line links the task id that follows {string}', async ({ world }, word: string) => {
  await world.taskTab.expectSpawnLineLinks(world.current, word);
});

Given('the human notes both ids joined by a slash on {string}', async ({ world }, title: string) => {
  await world.project.acs('note', world.tasks.get(title)!, [...world.tasks.values()].join('/'));
});

Then("the note's history line links each of the two ids", async ({ world }) => {
  await world.taskTab.expectNoteLineLinks([...world.tasks.values()]);
});

Then("the task's id in that line is bold text, with no asterisk around it", async ({ world }) => {
  await world.taskTab.expectHistoryLineBoldId(world.current);
});

Then("the event panel's line for the task's creation shows its id in bold, with no asterisk around it", async ({ world }) => {
  await world.filter.openEventPanel();
  await world.filter.expectCreationBoldId(world.current);
});

Then('the body shows the text {string} and has no bold element', async ({ world }, text: string) => {
  await world.taskTab.expectBodyText(text);
  await world.taskTab.expectNoBoldElement();
});

Then(/^the body has a link to (\S+) that opens in a new tab$/, async ({ world }, url: string) => {
  await world.taskTab.expectBodyLink(url);
});

Then(/^the body has a link named "([^"]*)" to (\S+) that opens in a new tab$/, async ({ world }, name: string, url: string) => {
  await world.taskTab.expectBodyLink(url, name);
});

Then(/^the moves show the buttons ([\w-]+(?:, [\w-]+)*?)(?: in that order)?$/, async ({ world }, names: string) => {
  await world.taskTab.expectMoveButtons(names.split(', '));
});

Then('the {word} button is disabled', async ({ world }, name: string) => {
  await world.taskTab.expectMoveDisabled(name);
  world.noted.set(namedMove, name);
});

Then('under it the reason names {string} as a blocker that is not done', async ({ world }, blocker: string) => {
  await world.taskTab.expectMoveReason(world.noted.get(namedMove)!, `${world.tasks.get(blocker)!}`);
  await world.taskTab.expectMoveReason(world.noted.get(namedMove)!, 'not done');
});

Then('the moves show {string} and no button for it', async ({ world }, text: string) => {
  await world.taskTab.expectTriggeredMove(text);
});

When('the human clicks the {word} button', async ({ world }, name: string) => {
  await noteClick(world, name);
  await world.taskTab.clickMove(name);
});

Then("within two seconds the task's chip shows in the {word} box", async ({ world }, status: string) => {
  await world.dashboard.expectTaskInStatusOf(world.current, status, 'delivery', 2000);
});

Then('acs show says the task is in {word}, moved by human', async ({ world }, status: string) => {
  await expectStatus(world, status);
  await expectSummary(world, new RegExp(`^#\\d+ \\d{4}-\\d\\d-\\d\\d \\S+ human moved \\*\\*${world.current}\\*\\* \\S+ → ${status} `));
});

Then('acs show says the task is still in {word}', async ({ world }, status: string) => {
  await expectStatus(world, status);
});

Then('a note box opens under the button and nothing was sent', async ({ world }) => {
  await world.taskTab.expectNoteBoxUnder(clickedMoveName(world));
  expect(String((await summariesOf(world)).length)).toBe(world.noted.get(clickedHistory));
});

Then('a note box opens and nothing was sent', async ({ world }) => {
  await world.taskTab.expectNoteBoxOpen();
  expect(String((await summariesOf(world)).length)).toBe(world.noted.get(clickedHistory));
});

When('the human types {string} in the note box and sends it', async ({ world }, text: string) => {
  await world.taskTab.sendNoteBox(text);
});

Then('acs show says the task is in {word} with the note {string}', async ({ world }, status: string, note: string) => {
  await expectMovedWithNote(world, status, note);
});

When('the human opens {string} on the {word} button', async ({ world }, toggle: string, name: string) => {
  world.noted.set(clickedMove, name);
  await world.taskTab.openNoteOnMove(name, toggle);
});

When('the human types {string} and clicks {word}', async ({ world }, text: string, name: string) => {
  await world.taskTab.typeNoteOnMove(name, text);
  await world.taskTab.clickMove(name);
});

Then('under the button the text contains {string}', async ({ world }, text: string) => {
  await world.taskTab.expectMoveError(clickedMoveName(world), text);
});

Then("the task's chip did not move", async ({ world }) => {
  expect(await world.dashboard.statusOfChip(world.current)).toBe(world.noted.get(clickedStatus));
});

When('the human clicks the force control beside {word}', async ({ world }, name: string) => {
  await noteClick(world, name);
  await world.taskTab.clickForce(name);
});

Then('a confirmation names the validator {string}', async ({ world }, validator: string) => {
  await world.taskTab.expectForceNames(validator);
});

Then('the confirmation does not name {string}', async ({ world }, text: string) => {
  await world.taskTab.expectForceDoesNotName(text);
});

When('the human confirms', async ({ world }) => {
  await world.taskTab.confirmForce();
});

Then('acs show says the task is in {word}, moved by human with force', async ({ world }, status: string) => {
  await expectSummary(world, new RegExp(`human moved \\*\\*${world.current}\\*\\* \\S+ → ${status} .*\\(forced\\)`));
  await expectStatus(world, status);
});

Then('the task\'s tab is shown with the {word} note box open', async ({ world }, move: string) => {
  await world.taskTab.expectOpenMoveNote(move);
});

Then(
  'the tab shows the question {string} with an answer box and no move buttons',
  async ({ world }, question: string) => {
    await world.taskTab.expectQuestion(question);
    await world.taskTab.expectNoMoveButtons();
  },
);

When('the human types {string} in the answer box and sends it', async ({ world }, text: string) => {
  await world.taskTab.sendAnswer(text);
});

Then('the history has the answer {string} by human', async ({ world }, text: string) => {
  await expectSummary(world, new RegExp(`human answered .*: ${escaped(text)}$`));
});

Then('the tab lists the open assumption {string} with acknowledge and reject controls', async ({ world }, text: string) => {
  await world.taskTab.expectOpenAssumption(text);
});

When('the human clicks acknowledge', async ({ world }) => {
  await world.taskTab.acknowledge();
});

Then('the tab lists no open assumption', async ({ world }) => {
  await world.taskTab.expectNoOpenAssumption();
});

Then('acs show says the assumption is acknowledged by human', async ({ world }) => {
  await expectSummary(world, /human acked /);
});

When('the human clicks reject on the assumption', async ({ world }) => {
  world.noted.set(clickedHistory, String((await summariesOf(world)).length));
  await world.taskTab.reject();
});

Then('acs show says the assumption is rejected by human with the note {string}', async ({ world }, note: string) => {
  await expectSummary(world, new RegExp(`human rejected .*${escaped(note)}$`));
});

When('the human sets the priority to {int}', async ({ world }, value: number) => {
  await world.taskTab.setPriority(value);
});

When('the human clears the priority', async ({ world }) => {
  await world.taskTab.clearPriority();
});

Then("the task's chip shows the badge {string}", async ({ world }, badge: string) => {
  await world.dashboard.expectBadge(world.current, badge);
});

Then("the task's chip shows no priority badge", async ({ world }) => {
  await world.dashboard.expectNoPriorityBadge(world.current);
});

Then('acs show says the priority is {int}', async ({ world }, value: number) => {
  await expect.poll(async () => (await world.project.show(world.current)).priority).toBe(value);
});

Then('acs show says the task has no priority', async ({ world }) => {
  await expect.poll(async () => (await world.project.show(world.current)).priority).toBeUndefined();
});

When(
  'the human posts the note {string} followed by a fenced code block containing {string}',
  async ({ world }, text: string, code: string) => {
    await world.taskTab.postNote(`${text}\n\n\`\`\`\n${code}\n\`\`\``);
  },
);

Then(
  'the history shows the note with a code block containing {string} and a copy control on it',
  async ({ world }, code: string) => {
    await world.taskTab.expectHistoryCodeBlock(code);
  },
);

Then('acs show says the last note is by human', async ({ world }) => {
  await expect
    .poll(async () => (await summariesOf(world)).filter((line) => / noted on /.test(line)).at(-1), { timeout: 5000 })
    .toMatch(/ human noted on /);
});

When('another task is created with the CLI', async ({ world }) => {
  world.remember('Another', await world.project.createTask('Another'));
});

Then("within two seconds the new task's chip shows", async ({ world }) => {
  await world.dashboard.expectTaskInStatusOf(world.current, 'draft', 'delivery', 2000);
});

Then('the note box still holds {string} with the caret at its end', async ({ world }, text: string) => {
  await world.taskTab.expectNoteBoxHolds(text);
});

Then('acs show lists the move as done by human', async ({ world }) => {
  await expectSummary(world, new RegExp(`^#\\d+ \\d{4}-\\d\\d-\\d\\d \\S+ human moved \\*\\*${world.current}\\*\\* draft → new \\(release\\)`));
});

Then('the Sessions section shows {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.taskTab.expectSessionLines([first, second]);
});

When('the human opens the line {string}', async ({ world }, line: string) => {
  await world.taskTab.openSessionGroup(line);
});

Then('{int} rows read {string}, each with its session\'s message, in the order of the board\'s sessions', async ({ world }, count: number, text: string) => {
  const [agent, , state] = text.split(' ');
  const ids = ((await world.project.show(world.current)).sessions ?? []).filter((s) => s.agent === agent && s.state === state).map((s) => s.session_id);
  expect(ids).toHaveLength(count);
  await world.taskTab.expectGroupRows(ids, text);
});

Given('a task {string} that asks the human a question', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.acsAs('developer', id, 'ask', id, 'Which colour?');
  world.remember(title, id);
});

const typeUnderNeedsYou = async ({ world }: { world: World }, text: string, title: string) => {
  await world.dashboard.typeNeedsYouAnswer(world.tasks.get(title)!, text);
};

When('the human types {string} in the answer box of {string} under Needs you', typeUnderNeedsYou);

When(
  'the human types {string} in the answer box of {string} under Needs you and sends it',
  async ({ world }, text: string, title: string) => {
    await world.dashboard.typeNeedsYouAnswer(world.tasks.get(title)!, text);
    await world.dashboard.sendNeedsYouAnswer(world.tasks.get(title)!);
  },
);

When('a note is added to another task', async ({ world }) => {
  const id = await world.project.createTask('Another');
  await world.dashboard.redrawAnswerBox(() => world.project.acs('note', id, 'unrelated'));
});

Then('the answer box of {string} holds {string}', async ({ world }, title: string, text: string) => {
  await world.dashboard.expectNeedsYouAnswer(world.tasks.get(title)!, text);
});

Then('the answer box of {string} is empty', async ({ world }, title: string) => {
  await world.dashboard.expectNeedsYouAnswer(world.tasks.get(title)!, '');
});

Then('the answer button of {string} is disabled', async ({ world }, title: string) => {
  await world.dashboard.expectNeedsYouAnswerDisabled(world.tasks.get(title)!);
});

Then('the board holds the answer {string} on {string}', async ({ world }, text: string, title: string) => {
  world.current = world.tasks.get(title)!;
  await expectSummary(world, new RegExp(`human answered .*: ${escaped(text)}$`));
});

Then('{string} still waits for its answer', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect((await world.project.show(id)).status).toBe('awaiting-decision');
  const types = (await world.project.history(id)).map((event) => event.type);
  const sinceAsk = types.slice(types.findLastIndex((type) => type.endsWith('task.asked')));
  expect(sinceAsk.filter((type) => type.endsWith('task.answered'))).toHaveLength(0);
});

const openTab = async ({ world }: { world: World }, title: string) => {
  await world.dashboard.clickChip(world.tasks.get(title)!);
  await world.dashboard.expectTaskTab(world.tasks.get(title)!);
};

When('the human opens the tab of {string} and types {string} in the note box', async ({ world }, title: string, text: string) => {
  await openTab({ world }, title);
  await world.dashboard.typeInNoteBox(text);
});

When('the human opens the tab of {string}', openTab);

Then('the note box of {string} is empty', async ({ world }, title: string) => {
  await world.dashboard.expectTaskTab(world.tasks.get(title)!);
  await world.taskTab.expectNoteText('');
});

Then('the note box of {string} still holds {string} when its tab is opened again', async ({ world }, title: string, text: string) => {
  await world.dashboard.clickChip(world.tasks.get(title)!);
  await world.dashboard.expectTaskTab(world.tasks.get(title)!);
  await world.taskTab.expectNoteText(text);
});

When('the human types {string} in the answer box of {string} and does not send it', typeUnderNeedsYou);

When('the question of {string} is answered from the command line', async ({ world }, title: string) => {
  await world.project.acs('answer', world.tasks.get(title)!, 'green');
});

When('{string} asks the human a second question', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'ask', id, 'Which size?');
  await world.dashboard.expectNeedsYouQuestion(id, 'Which size?');
});

When('{string} asks the human while that read is held back', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'ask', id, 'Which size?');
});

Then("the tab's answer box holds {string}", async ({ world }, text: string) => {
  await world.taskTab.expectAnswerText(text);
});

Given('a task {string} that waits on another task', async ({ world }, title: string) => {
  const other = await world.project.createTask('Other');
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.acsAs('developer', id, 'ask', id, '--blocked-by', other);
  world.remember(title, id);
});

When("the human types {string} in the tab's answer box", async ({ world }, text: string) => {
  await world.taskTab.typeAnswer(text);
});

Given('a read of the tasks is held back after a note on another task', async ({ world }) => {
  const id = await world.project.createTask('Another');
  await world.dashboard.holdNextTasksRead(() => world.project.acs('note', id, 'unrelated'));
});

When('the held read arrives', async ({ world }) => {
  await world.dashboard.releaseTasksRead();
});

When('one more note is added to another task', async ({ world }) => {
  const id = await world.project.createTask('Third');
  await world.project.acs('note', id, 'unrelated');
});

Then('the answer box of the second question is empty', async ({ world }) => {
  await world.dashboard.expectNeedsYouAnswer(world.tasks.get('First')!, '');
});

Then(
  'the unsent text {string} is shown apart, marked as belonging to a question that was answered elsewhere',
  async ({ world }, text: string) => {
    await world.dashboard.expectAnsweredElsewhere(text);
  },
);

When(
  'the human types {string} in the answer box of {string} under Needs you and keeps the focus there',
  async ({ world }, text: string, title: string) => {
    await typeUnderNeedsYou({ world }, text, title);
    await world.dashboard.expectNeedsYouAnswerFocused(world.tasks.get(title)!);
  },
);

Then('the box with {string} says that its question was answered elsewhere, and has no send button', async ({ world }, text: string) => {
  await world.dashboard.expectAnsweredElsewhere(text);
  await world.dashboard.expectAnsweredElsewhereFocusedWithoutSend();
});

Then('the second question has its own empty answer box, without the focus', async ({ world }) => {
  await world.dashboard.expectNeedsYouAnswer(world.tasks.get('First')!, '');
  await world.dashboard.expectNeedsYouAnswerNotFocused(world.tasks.get('First')!);
});

When('the human discards the box with {string}', async ({ world }, text: string) => {
  await world.dashboard.discardAnsweredElsewhere(text);
});

Then("only the second question's answer box is left", async ({ world }) => {
  await world.dashboard.expectOnlyOpenAnswerBox(world.tasks.get('First')!);
});

When('the human puts the focus in the answer box of {string} under Needs you', async ({ world }, title: string) => {
  await world.dashboard.focusNeedsYouAnswer(world.tasks.get(title)!);
});

Then('the empty box with the focus says that its question was answered elsewhere', async ({ world }) => {
  await world.dashboard.expectAnsweredElsewhere('');
  await world.dashboard.expectAnsweredElsewhereFocusedWithoutSend();
});

Then('the tab keeps {string}, marked as belonging to a question that was answered elsewhere', async ({ world }, text: string) => {
  await world.taskTab.expectAnsweredElsewhere(text);
});

Then('no box is marked as answered elsewhere', async ({ world }) => {
  await world.dashboard.expectNoneAnsweredElsewhere();
});

Given('the response to the next answer is held back', async ({ world }) => {
  await world.dashboard.holdNextAnswer('response');
});

Given('the next answer is held back before it reaches the board', async ({ world }) => {
  await world.dashboard.holdNextAnswer('request');
});

When('the board has closed the question of {string} on the page', async ({ world }, title: string) => {
  await world.dashboard.expectQuestionClosed(world.tasks.get(title)!);
});

When('the held response arrives', async ({ world }) => {
  await world.dashboard.releaseAnswer();
});

When('the held answer reaches the board', async ({ world }) => {
  await world.dashboard.releaseAnswer();
});

Then('the marked box shows why the answer was refused', async ({ world }) => {
  await world.dashboard.expectAnsweredElsewhereRefusal();
});

When(
  'the question of {string} is answered from the command line, and {string} asks again, before the page redraws',
  async ({ world }, answered: string, asking: string) => {
    await world.dashboard.holdTasksReads();
    await world.project.acs('answer', world.tasks.get(answered)!, 'green');
    const id = world.tasks.get(asking)!;
    await world.project.acsAs('developer', id, 'ask', id, 'Which size?');
  },
);

When('the human presses the answer button of the box with {string}', async ({ world }, text: string) => {
  await world.dashboard.pressAnswerOfBoxWith(text);
});

Then('the board holds no answer {string} on {string}', async ({ world }, text: string, title: string) => {
  const summaries = await world.project.summaries(world.tasks.get(title)!);
  expect(summaries.filter((line) => line.includes(' answered ') && line.endsWith(`: ${text}`))).toHaveLength(0);
});

Then('the box with {string} says that its question was answered elsewhere', async ({ world }, text: string) => {
  await world.dashboard.expectAnsweredElsewhere(text);
  await world.dashboard.expectAnsweredElsewhereRefusal('that question was already answered; the task now asks another');
  await world.dashboard.expectQuestionClosed(world.current);
});

Then('the second question of {string} still waits for its answer', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect((await world.project.show(id)).status).toBe('awaiting-decision');
  const types = (await world.project.history(id)).map((event) => event.type);
  const sinceAsk = types.slice(types.findLastIndex((type) => type.endsWith('task.asked')));
  expect(sinceAsk.filter((type) => type.endsWith('task.answered'))).toHaveLength(0);
});

When("the human sends the tab's answer box", async ({ world }) => {
  await world.taskTab.pressSendAnswer();
});

Then('the tab offers no answer to send', async ({ world }) => {
  await world.taskTab.expectNoAnswerRow();
});

const linkedFile = 'linked file';

// createLinkedTask makes a task whose wiki link names a file in the fixture
// project, with a space in its name, so that the link's URL is escaped.
async function createLinkedTask(world: World, title: string, exists: boolean): Promise<void> {
  const path = join(world.project.dir, 'a page.md');
  if (exists) await writeFile(path, '# A page\n');
  const id = await world.project.createTask(title);
  await world.project.acs('link', id, 'wiki', pathToFileURL(path).href);
  world.noted.set(linkedFile, path);
  world.remember(title, id);
}

Given('a task {string} with a wiki link to a file that exists', async ({ world }, title: string) => {
  await createLinkedTask(world, title, true);
});

Given('a task {string} with a wiki link to a file that does not exist', async ({ world }, title: string) => {
  await createLinkedTask(world, title, false);
});

When("the human opens the task's tab and presses open on the wiki link", async ({ world }) => {
  await world.dashboard.select(world.current);
  await world.taskTab.pressOpen('wiki');
});

Then('the dashboard has asked the system to open that file, once', async ({ world }) => {
  await expect.poll(() => world.project.opened(), { timeout: 5000 }).toEqual([world.noted.get(linkedFile)!]);
});

Then('the tab says that the file does not exist', async ({ world }) => {
  await world.taskTab.expectLinkRefusal('wiki', 'the file does not exist');
});

Then('the dashboard has asked the system to open nothing', async ({ world }) => {
  expect(await world.project.opened()).toEqual([]);
});

const sendBack = 'send-back-proposal';
const noteBoxTask = 'the task of the open note box';

// The proposed status is added for these steps only, so that the other
// scenarios keep the moves and the columns of the e2e profile.
Given('a task {string} in proposed and a task {string} in proposed', async ({ world }, first: string, second: string) => {
  await world.project.addProposedStatus();
  for (const title of [first, second]) {
    const id = await world.project.createTask(title);
    await world.project.acs('move', id, 'proposed');
    world.remember(title, id);
  }
});

Given('the human has the tab of {string} open', async ({ world }, title: string) => {
  await openTab({ world }, title);
  await world.dashboard.clickNeedsYouTab();
});

const openNoteUnderNeedsYou = async (world: World, title: string): Promise<void> => {
  await world.dashboard.clickNeedsYouTab();
  await world.dashboard.pressNeedsYouMove(world.tasks.get(title)!, sendBack);
  world.noted.set(noteBoxTask, world.tasks.get(title)!);
};

const expectNeedsYouNote = async (world: World, taskId: string, text: string): Promise<void> => {
  await expect(world.dashboard.needsYouNoteBox(taskId)).toHaveValue(text);
};

const typeNoteUnderNeedsYou = async (world: World, title: string, text: string): Promise<void> => {
  await openNoteUnderNeedsYou(world, title);
  await world.dashboard.needsYouNoteBox(world.tasks.get(title)!).fill(text);
};

When(
  'the human opens the note box of the move that sends {string} back, under Needs you, and types {string}',
  async ({ world }, title: string, text: string) => {
    await typeNoteUnderNeedsYou(world, title, text);
  },
);

When('the human opens the tab of {string} and presses the move that sends it back', async ({ world }, title: string) => {
  await world.dashboard.clickTaskTabOf(world.tasks.get(title)!);
  await world.taskTab.clickMove(sendBack);
});

Then('the note box of that move is empty', async ({ world }) => {
  await expect(world.taskTab.noteBoxOfMove(sendBack)).toHaveValue('');
});

When('the human opens the note box of the move that sends {string} back again', async ({ world }, title: string) => {
  await openNoteUnderNeedsYou(world, title);
});

Then('that note box holds {string}', async ({ world }, text: string) => {
  await expectNeedsYouNote(world, world.noted.get(noteBoxTask)!, text);
});

When(
  'the human types {string} for the move that sends {string} back, and {string} for the move that sends {string} back',
  async ({ world }, firstText: string, first: string, secondText: string, second: string) => {
    await typeNoteUnderNeedsYou(world, first, firstText);
    await typeNoteUnderNeedsYou(world, second, secondText);
  },
);

When('the human sends the move of {string}', async ({ world }, title: string) => {
  await world.dashboard.sendNeedsYouNote(world.tasks.get(title)!);
});

Then('{string} is in draft with the note {string}', async ({ world }, title: string, note: string) => {
  world.current = world.tasks.get(title)!;
  await expectMovedWithNote(world, 'draft', note);
});

Then('the note box of the move that sends {string} back still holds {string}', async ({ world }, title: string, text: string) => {
  await openNoteUnderNeedsYou(world, title);
  await expectNeedsYouNote(world, world.tasks.get(title)!, text);
});

When('{string} leaves proposed and comes back, from the command line', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acs('move', id, 'draft', '--note', 'again');
  await world.project.acs('move', id, 'proposed');
  const last = await world.project.lastSequence();
  await expect.poll(() => world.dashboard.drawnSequence()).toBeGreaterThanOrEqual(last);
});

Then('the note box of that task under Needs you is empty', async ({ world }) => {
  await expectNeedsYouNote(world, world.noted.get(noteBoxTask)!, '');
});
