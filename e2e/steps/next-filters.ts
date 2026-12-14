import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, statusOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// The titles of the tasks of a scenario that does not name them, by status.
const unnamed = { new: 'Fresh', 'in-development': 'Built', 'in-review': 'Read' };

// Only the sessions workflow of the fixture profile has the status in-review,
// so a task that goes there is of the type session.
const reviewable = 'session';

async function openWithUnticked(world: World, value: string, block: string): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.untick(block, value);
  await world.next.noteRows();
}

Given(
  'tasks {string} and {string} in new, and a task {string} in development',
  async ({ world }, first: string, second: string, third: string) => {
    for (const title of [first, second]) await createTaskIn(world, title, 'new');
    await createTaskIn(world, third, 'in-development');
  },
);

Given('tasks {string} in new and {string} in development', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new');
  await createTaskIn(world, second, 'in-development');
});

Given('a task {string} in new and a task {string} in development', async ({ world }, first: string, second: string) => {
  await createTaskIn(world, first, 'new');
  await createTaskIn(world, second, 'in-development', { type: reviewable });
});

Given('tasks in new and in development', async ({ world }) => {
  for (const status of ['new', 'in-development'] as const) await createTaskIn(world, unnamed[status], status);
});

Given('tasks in new, in development and in review', async ({ world }) => {
  for (const [status, title] of Object.entries(unnamed)) await createTaskIn(world, title, status, { type: reviewable });
});

Given('the new dashboard is open with {string} unticked in the {word} block', async ({ world }, value: string, block: string) => {
  await openWithUnticked(world, value, block);
});

Given('a task {string} with no priority', async ({ world }, title: string) => {
  world.remember(title, await world.project.createTask(title));
});

Then(
  'the Priority block lists {string} with the count {int}, {string} with the count {int} and {string} with the count {int}',
  async ({ world }, first: string, firstCount: number, second: string, secondCount: number, third: string, thirdCount: number) => {
    await world.next.expectCount('Priority', first, firstCount);
    await world.next.expectCount('Priority', second, secondCount);
    await world.next.expectCount('Priority', third, thirdCount);
    expect(await world.next.valuesOf('Priority')).toEqual([first, second, third]);
  },
);

When('the human unticks {string} in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.untick(block, value);
});

When('the human chooses "only" on {string} in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.chooseOnly(block, value);
});

When(
  'the human tabs from the tick of {string} in the {word} block and presses Enter',
  async ({ world }, value: string, block: string) => {
    await world.next.chooseOnlyByKeyboard(block, value);
  },
);

When('the human chooses "all" in the {word} block', async ({ world }, block: string) => {
  await world.next.chooseAll(block);
});

When('the human reloads the page', async ({ world }) => {
  await world.next.reload();
});

When('the human presses the key for the left column', async ({ world }) => {
  await world.next.pressColumnKey();
});

Then(
  'the {word} block lists {string} with the count {int} and {string} with the count {int}',
  async ({ world }, block: string, first: string, firstCount: number, second: string, secondCount: number) => {
    await world.next.expectCount(block, first, firstCount);
    await world.next.expectCount(block, second, secondCount);
  },
);

Then('every value of the {word} block is ticked', async ({ world }, block: string) => {
  await world.next.expectAllTicked(block);
});

Then('the {word} block lists {string}, ticked', async ({ world }, block: string, value: string) => {
  await world.next.expectTicked(block, value, true);
});

Then('{string} is unticked in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.expectTicked(block, value, false);
});

Then('the list shows {int} rows', async ({ world }, count: number) => {
  await world.next.expectShownCount(count);
});

Then('the list shows {string} and not {string}', async ({ world }, shown: string, hidden: string) => {
  await world.next.expectShownOnly([world.tasks.get(shown)!], [world.tasks.get(hidden)!]);
});

Then('the list shows only the task in review', async ({ world }) => {
  const others = [unnamed.new, unnamed['in-development']];
  await world.next.expectShownOnly([world.tasks.get(unnamed['in-review'])!], others.map((t) => world.tasks.get(t)!));
});

Then('the list shows only the task in new', async ({ world }) => {
  await world.next.expectShownOnly([world.tasks.get(unnamed.new)!], [world.tasks.get(unnamed['in-development'])!]);
});

Then('no box is open', async ({ world }) => {
  await world.next.expectNoBox();
});

Then('the list shows both tasks', async ({ world }) => {
  await world.next.expectShownOnly([world.tasks.get(unnamed.new)!, world.tasks.get(unnamed['in-development'])!], []);
});

Then('the row of {string} is the same element as before', async ({ world }, title: string) => {
  await world.next.expectSameRow(world.tasks.get(title)!);
});

Then('the left column is hidden and the list is wider', async ({ world }) => {
  await world.next.expectColumnHidden();
});

When('the human drags the edge of the left column to make it wider', async ({ world }) => {
  await world.next.dragColumnWider();
});

When('the human drags the edge of the left column as far to the left as it goes', async ({ world }) => {
  await world.next.dragColumnNarrowest();
});

When('the human presses on the edge of the left column and moves it', async ({ world }) => {
  await world.next.holdColumnEdgeMoved();
});

Then('the edge of the left column is highlighted', async ({ world }) => {
  await world.next.expectColumnEdgeLit(true);
});

Then('the edge of the detail is not highlighted', async ({ world }) => {
  await world.next.expectDetailEdgeLit(false);
});

When('the human double-clicks the edge of the left column', async ({ world }) => {
  await world.next.doubleClickColumnEdge();
});

Then('the left column is wider and the list is narrower', async ({ world }) => {
  await world.next.expectColumnWiderListNarrower();
});

Then('the left column has the width the human set', async ({ world }) => {
  await world.next.expectColumnChosenWidth();
});

Then('the left column is as wide as its least width', async ({ world }) => {
  await world.next.expectColumnLeastWidth();
});

Then('the left column is shown with the width the human set', async ({ world }) => {
  await world.next.expectColumnShown();
  await world.next.expectColumnChosenWidth();
});

Then('the left column has its default width', async ({ world }) => {
  await world.next.expectColumnDefaultWidth();
});

Then('the left column is shown', async ({ world }) => {
  await world.next.expectColumnShown();
});

Given('a browser that refuses its storage', async ({ world }) => {
  await world.next.refuseStorage();
});

When('the human opens the {word} block', async ({ world }, block: string) => {
  await world.next.openBlock(block);
});

// profileWorkflows returns the statuses of each workflow of the project's
// profile, by the name of the workflow, as `acs workflow` draws them.
async function profileWorkflows(world: World): Promise<Map<string, string[]>> {
  const { stdout } = await world.project.acs('workflow');
  const workflows = new Map<string, string[]>();
  for (const drawn of stdout.split('%% workflow ').slice(1)) {
    const statuses = [...drawn.matchAll(/^\s+\w+ : (\S+) \(/gm)].map((m) => m[1]);
    workflows.set(drawn.split('\n')[0], statuses);
  }
  return workflows;
}

const keptView = 'Kept only';

Given('a project with a task {string} in new and no parked task', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new');
});

Given('a project whose profile has two workflows', async ({ world }) => {
  expect((await profileWorkflows(world)).size).toBeGreaterThanOrEqual(2);
});

Given(
  'a task {string} in {word} with the label {word} set to {string}',
  async ({ world }, title: string, status: string, label: string, value: string) => {
    await createTaskIn(world, title, status, { labels: [`${label}=${value}`] });
  },
);

Given('a task {string} in new with no label', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new');
});

Given('a task {string} in new with an emoji label', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { labels: ['emoji=🧪'] });
});

Given('a saved view that keeps the initiative {string} only', async ({ world }, initiative: string) => {
  await createTaskIn(world, 'Kept', 'new', { labels: [`initiative=${initiative}`] });
  await createTaskIn(world, 'Other', 'new', { labels: ['initiative=beta'] });
  await createTaskIn(world, 'Plain', 'new');
  await world.next.keepView({ id: 'kept', name: keptView, filters: { initiative: [initiative] } });
});

When('the human opens the view on the new dashboard', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.openView(keptView);
});

When('the human keeps only the status parked', async ({ world }) => {
  await world.next.chooseOnly('Status', 'parked');
});

When('{string} moves to parked', async ({ world }, title: string) => {
  await world.project.moveToStatus(world.tasks.get(title)!, 'parked');
});

Then('the list is empty', async ({ world }) => {
  await world.next.expectShownCount(0);
});

Then('the {word} block lists {word} with the count {int}', async ({ world }, block: string, value: string, count: number) => {
  await world.next.expectCount(block, value, count);
});

Then('the Status block lists every status of both workflows', async ({ world }) => {
  const statuses = [...(await profileWorkflows(world)).values()].flat();
  await world.next.expectValues('Status', [...new Set(statuses)]);
});

Then('the column has a block {string} with the values {string} and none', async ({ world }, name: string, value: string) => {
  await world.next.expectValues(name, [value, '—']);
});

Then('the column has no block {string}', async ({ world }, name: string) => {
  await world.next.expectNoBlock(name);
});

Then('the block {string} lists {string} and {string}', async ({ world }, name: string, first: string, second: string) => {
  await world.next.expectValues(name, [first, second, '—']);
});

Then('the column has no block for the emoji', async ({ world }) => {
  await world.next.expectNoBlock('emoji');
});

Then('the list shows the tasks of the initiative {string} only', async ({ world }, initiative: string) => {
  const ids = async (...where: string[]): Promise<string[]> => {
    const { stdout } = await world.project.acs('list', '-o', 'json', ...where);
    return (JSON.parse(stdout) as { id: string }[]).map((t) => t.id);
  };
  const kept = await ids('--label', `initiative=${initiative}`);
  const others = (await ids()).filter((id) => !kept.includes(id));
  expect(kept).not.toEqual([]);
  expect(others).not.toEqual([]);
  await world.next.expectShownOnly(kept, others);
});

// The tasks of a scenario of the search boxes, one in new and one in
// development.
const findTasks = [unnamed.new, unnamed['in-development']];

// openForFind opens the page on a board that has two tasks.
async function openForFind(world: World): Promise<void> {
  await createTaskIn(world, unnamed.new, 'new');
  await createTaskIn(world, unnamed['in-development'], 'in-development');
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.expectShownCount(findTasks.length);
}

Given('a project whose Status block lists more than eight options', async ({ world }) => {
  const statuses = [...(await profileWorkflows(world)).values()].flat();
  expect(new Set(statuses).size).toBeGreaterThan(8);
});

When('the human opens the filter column', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.expectColumnVisible();
});

Given('the filter column with the Status block open', async ({ world }) => {
  await openForFind(world);
});

Given('the filter column with {string} unticked in the Status block', async ({ world }, value: string) => {
  await openForFind(world);
  await world.next.untick('Status', value);
});

Given('the Status block filtered to only {string}', async ({ world }, value: string) => {
  await openForFind(world);
  await world.next.chooseOnly('Status', value);
});

Given('a text in the box of the Status block', async ({ world }) => {
  await openForFind(world);
  await world.next.typeInFind('Status', 'review');
});

Given('a text in the box of the Status block of a changed view', async ({ world }) => {
  await openForFind(world);
  await world.next.untick('Status', 'draft');
  await world.next.typeInFind('Status', 'review');
});

Given('the box of the Status block has the focus', async ({ world }) => {
  await openForFind(world);
  // The key "2" opens the second view, so another one has to be open.
  await world.next.openView('Needs you');
  await world.next.focusFind('Status');
});

When('the human types {string} in the box of the Status block', async ({ world }, text: string) => {
  await world.next.typeInFind('Status', text);
});

When('the human folds and opens the Status block', async ({ world }) => {
  await world.next.foldAndOpen('Status');
});

When('the human clears the box of the Status block with its cross', async ({ world }) => {
  await world.next.clearFind('Status');
});

Then('the Status block has a search box', async ({ world }) => {
  await world.next.expectFindBox('Status', true);
});

Then('a block with eight options or fewer has none', async ({ world }) => {
  for (const block of ['Stage', 'Session']) await world.next.expectFindBox(block, false);
});

Then(
  'the block shows only the options whose name holds {string}, with that part marked',
  async ({ world }, text: string) => {
    // The statuses of the fixture profile that hold "review".
    await world.next.expectNarrowed('Status', ['review', 'in-review'], text);
  },
);

Then('the list shows the same tasks as before', async ({ world }) => {
  await world.next.expectShownOnly(findTasks.map((t) => world.tasks.get(t)!), []);
  await world.next.expectViewChanged('All tasks', false);
});

Then('{string} shows under "also ticked"', async ({ world }, value: string) => {
  await world.next.expectAlsoTicked('Status', [value]);
});

Then('nothing shows under "also ticked"', async ({ world }) => {
  await world.next.expectAlsoTicked('Status', []);
});

Then('the block says that no option has {string}', async ({ world }, text: string) => {
  await world.next.expectNoOption('Status', text);
});

Then('the box of the Status block is empty', async ({ world }) => {
  await world.next.expectFindEmpty('Status');
});

Then('the box of the Status block is empty and has the focus', async ({ world }) => {
  await world.next.expectFindEmpty('Status');
  await world.next.expectFindFocused('Status');
});

Then('the box holds {string} and the view does not change', async ({ world }, text: string) => {
  await world.next.expectBoxText(text);
  await world.next.expectViewOpen('Needs you');
});

Given('a text in the box of the Status block, beside an open note box', async ({ world }) => {
  await openForFind(world);
  await world.next.selectRow(world.tasks.get(unnamed.new)!);
  await world.next.press('n');
  await world.next.expectNoteBoxOpen();
  // The focus gets to the box with no press of the pointer, which would close
  // the note box.
  await world.next.focusFind('Status');
  await world.next.typeInFind('Status', 'review');
});

When('an Escape ends an input composition in the box of the Status block', async ({ world }) => {
  await world.next.endCompositionWithEscape('Status');
});

Then('the note box is still open', async ({ world }) => {
  await world.next.expectNoteBoxOpen();
});

Then('the box of the Status block holds {string}', async ({ world }, text: string) => {
  await world.next.expectFindText('Status', text);
});

Then('the line that says no option has it ends in an ellipsis', async ({ world }) => {
  await world.next.expectNoOptionEllipsis('Status');
});

Given('the filter column of a project', async ({ world }) => {
  await openForFind(world);
  world.noted.set('owners', JSON.stringify(await world.next.valuesOf('Owner')));
});

Given('the filter column with the Status block folded', async ({ world }) => {
  await openForFind(world);
  await world.next.foldBlock('Status');
});

Given('the new page with the filter column hidden', async ({ world }) => {
  await openForFind(world);
  await world.next.pressColumnKey();
  await world.next.expectColumnHidden();
});

Given('a text in the box over the blocks', async ({ world }) => {
  await openForFind(world);
  await world.next.typeOverBlocks('parked');
});

When('the human types {string} in the box over the blocks', async ({ world }, text: string) => {
  await world.next.typeOverBlocks(text);
});

When('the human types {string} in the box over the blocks and then clears it', async ({ world }, text: string) => {
  await world.next.typeOverBlocks(text);
  await world.next.expectOpenWith('Status', [text]);
  await world.next.clearOverBlocks();
});

When('the human asks for the rest of the Status block', async ({ world }) => {
  await world.next.showWhole('Status');
});

When('the human presses the key of the box over the blocks', async ({ world }) => {
  await world.next.pressFindKey();
});

Then(
  'the column shows the Owner block whole, with {string} marked in its name',
  async ({ world }, text: string) => {
    await world.next.expectValues('Owner', JSON.parse(world.noted.get('owners')!) as string[]);
    await world.next.expectMarkedName('Owner', text);
  },
);

Then('no other block shows', async ({ world }) => {
  await world.next.expectOnlyBlock('Owner');
});

Then('the Status block shows open with only the option {string}', async ({ world }, value: string) => {
  await world.next.expectOpenWith('Status', [value]);
});

// The fixture project has no task with a status that no workflow names, so the
// Status block lists the statuses of the workflows.
async function statusesOf(world: World): Promise<string[]> {
  return [...new Set([...(await profileWorkflows(world)).values()].flat())];
}

Then('a line says how many more options the Status block has', async ({ world }) => {
  await world.next.expectMore('Status', (await statusesOf(world)).length - 1);
});

Then('the Status block shows every option, with {string} marked', async ({ world }, value: string) => {
  await world.next.expectValues('Status', await statusesOf(world));
  await world.next.expectMarkedValue('Status', value, value);
});

Then('the Status block has no search box', async ({ world }) => {
  await world.next.expectFindBox('Status', false);
});

When('the human clicks the header of the Status block', async ({ world }) => {
  await world.next.clickHeader('Status');
});

When('the human clears the box over the blocks', async ({ world }) => {
  await world.next.clearOverBlocks();
});

Then('the Status block is open with every option', async ({ world }) => {
  await world.next.expectOpenWith('Status', await statusesOf(world));
});

Then('the column shows and its box has the focus', async ({ world }) => {
  await world.next.expectColumnVisible();
  await world.next.expectOverBlocksFocused();
  await world.next.expectOverBlocksEmpty();
});

Then('the column says that no block and no option has {string}', async ({ world }, text: string) => {
  await world.next.expectNothingFound(text);
});

Then('the Status block is folded', async ({ world }) => {
  await world.next.expectBlockFolded('Status');
});

Then('the box over the blocks is empty and has the focus', async ({ world }) => {
  await world.next.expectOverBlocksEmpty();
  await world.next.expectOverBlocksFocused();
});

Then('the box over the blocks is empty', async ({ world }) => {
  await world.next.expectOverBlocksEmpty();
});

Given('the box over the blocks has the focus', async ({ world }) => {
  await openForFind(world);
  await world.next.focusOverBlocks();
});

Given('the focus is on the first option of the Status block', async ({ world }) => {
  await openForFind(world);
  await world.next.focusFirstOption('Status');
});

Given('the focus is on the name of the Status block', async ({ world }) => {
  await world.next.focusName('Status');
});

Given('the text {string} in the box of the Status block', async ({ world }, text: string) => {
  await openForFind(world);
  await world.next.typeInFind('Status', text);
});

Given('the filter column in a low window', async ({ world }) => {
  await openForFind(world);
  await world.next.lowerWindow();
  await world.next.focusOverBlocks();
});

Given('a selected row, and the focus on the first option of the Status block', async ({ world }) => {
  await openForFind(world);
  await world.next.selectRow(world.tasks.get(unnamed.new)!);
  await world.next.focusFirstOption('Status');
});

Given('the new page with the focus on the list of tasks', async ({ world }) => {
  await openForFind(world);
  await world.next.selectRow(world.tasks.get(unnamed.new)!);
  await world.next.noteArrows();
});

When('the human presses the down arrow', async ({ world }) => {
  await world.next.press('ArrowDown');
});

When('the human presses the up arrow', async ({ world }) => {
  await world.next.press('ArrowUp');
});

When('the human presses the up arrow twice', async ({ world }) => {
  await world.next.press('ArrowUp');
  await world.next.press('ArrowUp');
});

When('the human presses Space', async ({ world }) => {
  await world.next.press('Space');
});

When('the human presses the down arrow twice', async ({ world }) => {
  await world.next.press('ArrowDown');
  world.noted.set('first stop', await world.next.focusedStop());
  await world.next.press('ArrowDown');
});

When('the human walks the options of the Status block with the down arrow', async ({ world }) => {
  const walked = (await world.next.walkDown()).map((w) => w.stop);
  const inStatus = (stop: string) => stop.split(':')[1] === 'status';
  const end = walked.findIndex((stop) => !inStatus(stop));
  world.noted.set('walk', JSON.stringify(end < 0 ? walked : walked.slice(0, end)));
});

When('the human walks down to the end of the column', async ({ world }) => {
  // The walk starts at the line with the focus, such as the box that the human
  // typed in.
  world.noted.set('walk', JSON.stringify(await world.next.walkDown()));
});

Then('the focus is on the name of the first block, then on its box or its first option', async ({ world }) => {
  // "Needs you" is the first block, and it has no box.
  expect(world.noted.get('first stop')).toBe('name:needs');
  expect(await world.next.focusedStop()).toBe('tick:needs:question');
});

Then('the focus is on the box of the Status block', async ({ world }) => {
  await world.next.expectFindFocused('Status');
});

Then('the focus lands only on options whose name holds "review"', async ({ world }) => {
  const walked = JSON.parse(world.noted.get('walk')!) as string[];
  expect([...walked].sort()).toEqual(['tick:status:in-review', 'tick:status:review']);
});

Then('the walk went over the Status block, its option "parked" and its line of the rest', async ({ world }) => {
  const walked = (JSON.parse(world.noted.get('walk')!) as { stop: string }[]).map((w) => w.stop);
  expect(walked).toEqual(['name:status', 'tick:status:parked', 'more:status']);
});

Then('the focus is on the name of the next block', async ({ world }) => {
  expect(await world.next.focusedStop()).toBe('name:owner');
});

Then('the first option of the Status block is unticked and has the focus', async ({ world }) => {
  await world.next.expectFirstOptionUntickedAndFocused('Status');
});

Then('the focus goes to the name of the Status block', async ({ world }) => {
  await expect.poll(() => world.next.focusedStop()).toBe('name:status');
});

Then('every line that the walk reached was in view', async ({ world }) => {
  const walked = JSON.parse(world.noted.get('walk')!) as { stop: string; inView: boolean }[];
  expect(walked.length).toBeGreaterThan(20);
  expect(walked.filter((w) => !w.inView)).toEqual([]);
});

Then('no element of the column has the focus', async ({ world }) => {
  await world.next.expectNoFocusInColumn();
});

Then('the row is still selected', async ({ world }) => {
  await world.next.expectSelected(world.tasks.get(unnamed.new)!);
});

Then('the arrow is left to the browser, and the same row stays selected', async ({ world }) => {
  await world.next.expectArrowLeftToBrowser();
  await world.next.expectNoFocusInColumn();
  await world.next.expectSelected(world.tasks.get(unnamed.new)!);
});

Given('the text {string} in the box of the Status block of that column', async ({ world }, text: string) => {
  await world.next.typeInFind('Status', text);
});

Given('the focus is on {string} under "also ticked"', async ({ world }, value: string) => {
  await world.next.expectAlsoTicked('Status', [value]);
  await world.next.focusOption('Status', value);
});

Given('the focus is on the button "all" of the Status block', async ({ world }) => {
  await world.next.focusAll('Status');
});

Then('the focus goes to the name of the block after the Status block', async ({ world }) => {
  await expect.poll(() => world.next.focusedStop()).toBe('name:owner');
});

Given('a task {string} of type {word} in {word}', async ({ world }, title: string, type: string, status: string) => {
  await createTaskIn(world, title, statusOf(status), { type });
});

Given('a task {string} in new with an initiative and the label team', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'new', { labels: ['initiative=redesign', 'team=red'] });
});

Given('a task {string} with the label team set to {string}', async ({ world }, title: string, value: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [`team=${value}`] }));
});

Given('a task {string} with the label team set to {string} that waits for {string}', async ({ world }, title: string, value: string, blocker: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [`team=${value}`], blockedBy: [world.tasks.get(blocker)!] }));
});

When('the human puts the pointer on {string} in the {word} block', async ({ world }, value: string, block: string) => {
  await world.next.pointAtValue(block, value);
});

When('the human unticks every value of the {word} block', async ({ world }, block: string) => {
  await world.next.untickEvery(block);
});

When('the human keeps only the type {string} and only the status {string}', async ({ world }, type: string, status: string) => {
  await world.next.chooseOnly('Type', type);
  await world.next.chooseOnly('Status', status);
});

When('the human chooses "only" on {string} in the block of the label {word}', async ({ world }, value: string, label: string) => {
  await world.next.chooseOnly(`label:${label}`, value);
});

Then('no value of the Status block offers "only"', async ({ world }) => {
  for (const value of await world.next.valuesOf('Status')) await world.next.expectOnlyOffered('Status', value, false);
});

Then('{string} in the {word} block offers "only"', async ({ world }, value: string, block: string) => {
  await world.next.expectOnlyOffered(block, value, true);
});

Then('{string} in the {word} block does not offer "only"', async ({ world }, value: string, block: string) => {
  await world.next.expectOnlyOffered(block, value, false);
});

Then('only {string} is ticked in the Status block', async ({ world }, ticked: string) => {
  for (const value of await world.next.valuesOf('Status')) await world.next.expectTicked('Status', value, value === ticked);
});

Then('the list shows only {string}', async ({ world }, title: string) => {
  const shown = world.tasks.get(title)!;
  await world.next.expectShownOnly([shown], [...new Set(world.tasks.values())].filter((id) => id !== shown));
});

Then(
  'the Needs you block lists "review" with the count {int} and "nothing" with the count {int}',
  async ({ world }, review: number, nothing: number) => {
    await world.next.expectCount('needs', 'review', review);
    await world.next.expectCount('needs', 'nothing', nothing);
  },
);

Then('the blocks of the column are {string}', async ({ world }, names: string) => {
  await world.next.expectBlocks(names.split(', '));
});
