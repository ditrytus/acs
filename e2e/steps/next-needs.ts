import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

async function developing(world: World, title: string): Promise<string> {
  await createTaskIn(world, title, 'in-development');
  return world.current;
}

Given('a task {string} in development with an open question {string}', async ({ world }, title: string, question: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'ask', id, question);
});

Given('a task {string} in development with {int} open assumptions', async ({ world }, title: string, count: number) => {
  const id = await developing(world, title);
  for (let n = 1; n <= count; n++) await world.project.acsAs('developer', id, 'assume', id, `Assumption ${n}.`);
});

// The delivery workflow of the fixture profile has no status human-review, so
// this step adds one, and the move that leads there.
Given(
  'a task {string} in proposed, a task {string} in blocked and a task {string} in human-review',
  async ({ world }, offered: string, stuck: string, built: string) => {
    await createTaskIn(world, offered, 'proposed');
    await createTaskIn(world, stuck, 'blocked');
    const parked = 'parked:            {category: frozen, owner: human}';
    await world.project.replaceInProfile(parked, `${parked}\n      human-review:      {category: active, owner: human}`);
    const block = 'block:      {from: in-development, to: blocked, restrict: [coordinator, human]}';
    await world.project.replaceInProfile(block, `${block}\n      present:    {from: in-development, to: human-review, restrict: human}`);
    const id = await developing(world, built);
    await world.project.acs('move', id, 'human-review');
  },
);

Given('a task {string} in development with a developer session that waits for a permission', async ({ world }, title: string) => {
  const id = await developing(world, title);
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
  await world.project.recordTurnStart('developer', id, 'go');
  await world.project.recordPermissionRequest('developer', id, 'Bash');
  await world.project.recordWaiting('developer', id);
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
  await world.next.expectChips(world.tasks.get(title)!, [chip]);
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
