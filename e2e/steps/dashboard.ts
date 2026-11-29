import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { projectName, projectEmoji } from '../support/project.ts';
import type { Point } from '../support/dashboard-page.ts';

const emojiKey = 'chip id';

When('the human opens the dashboard', async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
});

Given('the dashboard is open', async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
});

When('the human opens the dashboard with select set to the task\'s id', async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl(), { select: world.current });
});

When('the human opens the dashboard with theme set to {word}', async ({ world }, theme: string) => {
  await world.dashboard.preferScheme(theme === 'dark' ? 'light' : 'dark');
  await world.dashboard.open(await world.dashboardUrl(), { theme });
});

When('the human reloads the dashboard', async ({ world }) => {
  await world.dashboard.reload();
});

When('the human resizes the window to {int} pixels wide', async ({ world }, width: number) => {
  await world.dashboard.resizeTo(width);
});

Then('the dashboard shows {string} in {word}', async ({ world }, title: string, status: string) => {
  await world.dashboard.expectTaskInStatus(world.tasks.get(title)!, status);
});

When('the human moves {string} to {word} on the dashboard', async ({ world }, title: string, status: string) => {
  const id = world.tasks.get(title)!;
  await world.dashboard.select(id);
  await world.dashboard.pressMoveTo(status);
});

Then(
  /^the (\w+) graph shows the statuses left to right in the order (.+)$/,
  async ({ world }, workflow: string, statuses: string) => {
    await world.dashboard.expectLayerOrder(workflow, statuses.split(', '));
  },
);

Then('{word} sits in a later layer than {word}', async ({ world }, status: string, than: string) => {
  await world.dashboard.expectLaterLayer('delivery', status, than);
});

Then('{word} and {word} sit on the shelf below the path', async ({ world }, first: string, second: string) => {
  await world.dashboard.expectOnShelf('delivery', first);
  await world.dashboard.expectOnShelf('delivery', second);
});

Then('{word} and {word} are not drawn as status boxes', async ({ world }, first: string, second: string) => {
  await world.dashboard.expectNoStatusBox(first);
  await world.dashboard.expectNoStatusBox(second);
});

Then('each workflow has a heading bar with its name and {string}', async ({ world }, counts: string) => {
  for (const workflow of await world.dashboard.workflowNames()) {
    await world.dashboard.expectHeadingBar(workflow, counts);
  }
});

Then('within two seconds a chip for the task shows in the draft box of delivery', async ({ world }) => {
  await world.dashboard.expectTaskInStatusOf(world.current, 'draft', 'delivery', 2000);
});

Then("the chip's first line is the task's emoji and its id", async ({ world }) => {
  await world.dashboard.expectChipFirstLine(world.current);
});

Then("the chip's second line is {string}", async ({ world }, title: string) => {
  await world.dashboard.expectChipSecondLine(world.current, title);
});

Then("the task's chip shows the badges {string} and {string}", async ({ world }, first: string, second: string) => {
  await world.dashboard.expectBadges(world.current, [first, second]);
});

Then("the task's chip shows the emoji {word} before its id", async ({ world }, emoji: string) => {
  await world.dashboard.expectChipEmoji(world.current, emoji);
});

When("the human notes the emoji on the task's chip", async ({ world }) => {
  world.noted.set(emojiKey, await world.dashboard.chipIdText(world.current));
});

Then("the task's chip shows the same emoji", async ({ world }) => {
  await world.dashboard.expectChipIdText(world.current, world.noted.get(emojiKey)!);
});

Then("within two seconds the task's chip shows in the new box and not in the draft box", async ({ world }) => {
  await world.dashboard.expectTaskInStatusOf(world.current, 'new', 'delivery', 2000);
  await world.dashboard.expectTaskNotInStatus(world.current, 'draft', 2000);
});

Then("the task's chip shows in the {word} box", async ({ world }, status: string) => {
  await world.dashboard.expectTaskInStatusOf(world.current, status, 'delivery');
});

Then('the chip carries the interrupt badge', async ({ world }) => {
  await world.dashboard.expectInterruptBadge(world.current);
});

Given('a task {string} is selected', async ({ world }, title: string) => {
  world.remember(title, await world.project.createTask(title));
  await world.dashboard.clickChip(world.current);
  await world.dashboard.expectSelected(world.current);
});

When("the human clicks the task's chip", async ({ world }) => {
  await world.dashboard.expectChipVisible(world.current);
  const positions: Map<string, Point> = await world.dashboard.chipPositions();
  world.positions = positions;
  await world.dashboard.clickChip(world.current);
});

When('the human clicks the chip of {string}', async ({ world }, title: string) => {
  await world.dashboard.clickChip(world.tasks.get(title)!);
});

When("the human clicks the close control on the task's tab", async ({ world }) => {
  await world.dashboard.clickCloseTab();
});

When('the human presses Escape', async ({ world }) => {
  await world.dashboard.pressKey('Escape');
});

When('the human presses the right arrow key', async ({ world }) => {
  await world.dashboard.pressKey('ArrowRight');
});

When('the human types {string} in the task\'s note box', async ({ world }, text: string) => {
  await world.dashboard.typeInNoteBox(text);
});

When('the human clicks the Needs you tab', async ({ world }) => {
  await world.dashboard.clickNeedsYouTab();
});

When('the human clicks the id of {string} in the note', async ({ world }, title: string) => {
  await world.dashboard.clickTaskLinkInNote(world.tasks.get(title)!);
});

Then('the chip is highlighted', async ({ world }) => {
  await world.dashboard.expectSelected(world.current);
});

Then("the task's chip is highlighted", async ({ world }) => {
  await world.dashboard.expectSelected(world.current);
});

Then("the task's chip is still highlighted", async ({ world }) => {
  await world.dashboard.expectSelected(world.current);
});

Then('the chip of {string} is highlighted', async ({ world }, title: string) => {
  await world.dashboard.expectSelected(world.tasks.get(title)!);
});

Then('no chip is highlighted', async ({ world }) => {
  await world.dashboard.expectNoneSelected();
});

Then('the right column shows a tab named with the task\'s emoji and id, with a close control', async ({ world }) => {
  const id = world.current;
  const chipText = await world.dashboard.chipIdText(id);
  await world.dashboard.expectTaskTab(id, chipText);
});

Then('the right column shows the task\'s tab', async ({ world }) => {
  await world.dashboard.expectTaskTab(world.current);
});

Then('the right column shows the tab of {string}', async ({ world }, title: string) => {
  await world.dashboard.expectTaskTab(world.tasks.get(title)!);
});

Then('the right column shows the Needs you tab', async ({ world }) => {
  await world.dashboard.expectNeedsYouTab();
});

Then("the tab strip still offers the task's tab", async ({ world }) => {
  await world.dashboard.expectTaskTabOffered(world.current);
});

Then('the header shows {string} with a clear control', async ({ world }, text: string) => {
  await world.dashboard.expectSelectionNote(text.replace('<id>', world.current));
});

Then('no chip changed its position', async ({ world }) => {
  await world.dashboard.expectChipPositions(world.positions!);
});

Then('the page did not reload', async ({ world }) => {
  await world.dashboard.expectNoReload();
});

Then('the done box of delivery shows the count {int} and no chips', async ({ world }, count: number) => {
  await world.dashboard.expectDoneCount('delivery', count);
});

When('the human opens the done list of delivery', async ({ world }) => {
  await world.dashboard.openDoneList('delivery');
});

Then('it lists {string} then {string}, each with its emoji, id and title', async ({ world }, first: string, second: string) => {
  await world.dashboard.expectDoneEntries(
    'delivery',
    [first, second].map((title) => ({ id: world.tasks.get(title)!, title })),
  );
});

When('the human clicks the id of {string} in the list', async ({ world }, title: string) => {
  await world.dashboard.clickDoneEntry('delivery', world.tasks.get(title)!);
});

When('the human clicks the id of {string} in the list again', async ({ world }, title: string) => {
  await world.dashboard.clickDoneEntry('delivery', world.tasks.get(title)!);
});

Then('the entry is marked selected', async ({ world }) => {
  await world.dashboard.expectDoneEntrySelected('delivery', world.current);
});

Then('the done list of delivery is open', async ({ world }) => {
  await world.dashboard.expectDoneListOpen('delivery');
});

Then('the entry for {string} is marked selected', async ({ world }, title: string) => {
  await world.dashboard.expectDoneEntrySelected('delivery', world.tasks.get(title)!);
});

Then('the header shows {string} before the project\'s name', async ({ world }, emoji: string) => {
  expect(emoji).toBe(projectEmoji);
  await world.dashboard.expectHeaderName(emoji, projectName);
});

Then('the page renders in the {word} theme', async ({ world }, theme: string) => {
  await world.dashboard.expectTheme(theme as 'dark' | 'light');
});

Then('the right column is below the graph', async ({ world }) => {
  await world.dashboard.expectRightColumnBelowGraph();
});

Then('the right column has no resize handle', async ({ world }) => {
  await world.dashboard.expectNoResizeHandle();
});

Then('the graph is taller than its pane', async ({ world }) => {
  await world.dashboard.expectGraphScrolls();
});

Then('the page has no scroll of its own', async ({ world }) => {
  await world.dashboard.expectPageDoesNotScroll();
});

Then('the page has a scroll of its own', async ({ world }) => {
  await world.dashboard.expectPageScrolls();
});

When('the human scrolls the graph down by {int} pixels', async ({ world }, pixels: number) => {
  await world.dashboard.scrollGraph(pixels);
  await world.dependencyView.noteScroll();
});

When('the human scrolls the right column down by {int} pixels', async ({ world }, pixels: number) => {
  await world.dashboard.scrollRightColumn(pixels);
});

Then("the graph's content moved up", async ({ world }) => {
  await world.dashboard.expectMoved('graph');
});

Then("the graph's content did not move", async ({ world }) => {
  await world.dashboard.expectStill('graph');
});

Then("the right column's content moved up", async ({ world }) => {
  await world.dashboard.expectMoved('column');
});

Then("the right column's content did not move", async ({ world }) => {
  await world.dashboard.expectStill('column');
});

Then('the header did not move', async ({ world }) => {
  await world.dashboard.expectStill('header');
});

Then("the right column's bottom edge meets the top of the event bar", async ({ world }) => {
  await world.dashboard.expectColumnReachesEventBar();
});

Then("the right column's top edge meets the bottom of the header", async ({ world }) => {
  await world.dashboard.expectColumnStartsBelowHeader();
});

Then('the resize handle is as tall as the right column', async ({ world }) => {
  await world.dashboard.expectHandleSpansColumn();
});

When(
  'the human drags the resize handle {int} pixels to the left, starting near the bottom of the window',
  async ({ world }, pixels: number) => {
    await world.dashboard.dragHandleLeft(pixels);
  },
);

Then('the right column is {int} pixels wider than before', async ({ world }, pixels: number) => {
  await world.dashboard.expectColumnWiderBy(pixels);
});

Then("the task's chip is within the graph's visible area", async ({ world }) => {
  await world.dashboard.expectChipInGraphView(world.current);
});

Then('the dependency line still ends at the chip of {string}', async ({ world }, title: string) => {
  await world.dashboard.expectDependencyLineAtChip(world.tasks.get(title)!);
});

Then("the developer's session line says that its process is gone", async ({ world }) => {
  await world.dashboard.expectChipSessionLines(world.current, ['developer · its process is gone']);
});

Then("the Needs you row of {string} says that the session's process is gone", async ({ world }, title: string) => {
  await world.dashboard.expectWaitingRowText(world.tasks.get(title)!, 'developer · its process is gone');
});

Then('the Needs you row of {string} has no button to jump to a window', async ({ world }, title: string) => {
  await world.dashboard.expectWaitingRowWithoutFocusButton(world.tasks.get(title)!);
});

Then("the developer's session line says that it is in {word}", async ({ world }, tool: string) => {
  await world.dashboard.open(await world.dashboardUrl());
  await world.dashboard.expectChipSessionText(world.current, new RegExp(`^developer · in ${tool} for \\d+s$`));
});

Then("the developer's session line does not say that it is in a tool", async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
  await world.dashboard.expectChipSessionText(world.current, /^developer · running · \d+s ago$/);
});

Then("the developer's session line still says that it waits", async ({ world }) => {
  await world.dashboard.open(await world.dashboardUrl());
  await world.dashboard.expectChipSessionText(world.current, /^developer · waits for input$/);
});

Given("the project's sessions run in cmux", async ({ world }) => {
  await world.project.useFakeCmux();
});

Then("the developer's session line shows how long it is in the tool, not cut off", async ({ world }) => {
  await world.dashboard.expectToolTimeInView(world.current);
});

Then("the developer's session line shows how long it is in {word}, not cut off", async ({ world }, tool: string) => {
  await world.dashboard.expectToolNameInView(world.current, tool);
  await world.dashboard.expectToolTimeInView(world.current);
});

Then("the task's chip shows the session lines {string} then {string}", async ({ world }, first: string, second: string) => {
  await world.dashboard.expectChipSessionLines(world.current, [first, second]);
});
