import { Given, When, Then, createTaskIn, developing } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

Given('a task {string} in development with an open question {string}', async ({ world }, title: string, question: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, question);
});

Given('a task {string} in development with {int} open assumptions', async ({ world }, title: string, count: number) => {
  const id = await developing(world, title);
  for (let n = 1; n <= count; n++) await world.project.acsAs('developer', id, 'assume', id, `Assumption ${n}.`);
});

Given(
  'a task {string} in proposed, a task {string} in blocked and a task {string} in human-review',
  async ({ world }, offered: string, stuck: string, built: string) => {
    await createTaskIn(world, offered, 'proposed');
    await createTaskIn(world, stuck, 'blocked');
    await createTaskIn(world, built, 'human-review');
  },
);

async function waitsForPermission(world: World, id: string, tool: string): Promise<void> {
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
  await world.project.recordTurnStart('developer', id, 'go');
  await world.project.recordPermissionRequest('developer', id, tool);
  await world.project.recordWaiting('developer', id);
}

Given('a task {string} in development with a developer session that waits for a permission', async ({ world }, title: string) => {
  await waitsForPermission(world, await developing(world, title), 'Bash');
});

const LONG_TOOL = 'mcp__plugin_atlassian_atlassian__searchJiraIssuesUsingJql';

Given('a developer session of {string} that waits for a permission to use a tool with a long name', async ({ world }, title: string) => {
  await waitsForPermission(world, world.tasks.get(title)!, LONG_TOOL);
});

Given('a window {int} pixels wide', async ({ world }, width: number) => {
  await world.next.resizeTo(width);
});

Then('the row of {string} shows {string} on its second line, not cut to nothing', async ({ world }, title: string, text: string) => {
  await world.next.expectNoteReadable(world.tasks.get(title)!, text);
});

Then('the chip of the permission ends in an ellipsis', async ({ world }) => {
  await world.next.expectPermissionChipCut(world.current);
});

Then("the tooltip of that chip has the tool's full name", async ({ world }) => {
  await world.next.expectPermissionTooltip(world.current, LONG_TOOL);
});

When('the human unticks {string} in the Needs you block', async ({ world }, value: string) => {
  await world.next.untick('needs', value);
});

When('the human answers the question of {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.next.expectChips(id, ['question']);
  await world.project.acs('answer', id, 'Port 80.');
});

Then('the row of {string} has the orange edge and the chip {string}', async ({ world }, title: string, chip: string) => {
  const id = world.tasks.get(title)!;
  await world.next.expectOrangeEdge(id);
  await world.next.expectChips(id, [chip]);
});

Then('the row of {string} has the orange edge and a chip for the permission', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.next.expectOrangeEdge(id);
  await world.next.expectChips(id, ['waits for a permission to use Bash']);
});

Then('the row of {string} has the chip {string}', async ({ world }, title: string, chip: string) => {
  await world.next.expectChip(world.tasks.get(title)!, chip);
});

Then('the row of {string} shows {string} on its second line', async ({ world }, title: string, text: string) => {
  await world.next.expectNote(title, world.tasks.get(title)!, text);
});

Then('the row of {string} has no orange edge and no chip of a need', async ({ world }, title: string) => {
  await world.next.expectNoNeed(world.tasks.get(title)!);
});

Then('the Needs you block is the first block of the left column', async ({ world }) => {
  await world.next.expectFirstBlock('needs', 'Needs you');
});

Then(
  'the Needs you block lists {string} with the count {int}, {string} with the count {int} and {string} with the count {int}',
  async ({ world }, first: string, a: number, second: string, b: number, third: string, c: number) => {
    await world.next.expectCount('needs', first, a);
    await world.next.expectCount('needs', second, b);
    await world.next.expectCount('needs', third, c);
  },
);

Then('the row of {string} has the orange edge and the chips {string} and {string}', async ({ world }, title: string, first: string, second: string) => {
  const id = world.tasks.get(title)!;
  await world.next.expectOrangeEdge(id);
  await world.next.expectChips(id, [first, second]);
});

Then('the tooltip of the chip {string} names the move, the action and {string}', async ({ world }, chip: string, output: string) => {
  await world.next.expectChipTooltip(chip, ['human-review -> in-development', 'free-worktree', output]);
});

Then('the Needs you block lists "failed move" with the count {int} and "nothing" with the count {int}', async ({ world }, failed: number, nothing: number) => {
  await world.next.expectCount('needs', 'failed move', failed);
  await world.next.expectCount('needs', 'nothing', nothing);
});

When('the human opens the view {string} of the new dashboard', async ({ world }, name: string) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.openView(name);
});

Then('the badge counts {int}', async ({ world }, count: number) => {
  await world.next.expectBadge(count);
});

Then('the row of {string} has no chip {string}', async ({ world }, title: string, chip: string) => {
  await world.next.expectNoChip(world.tasks.get(title)!, chip);
});
