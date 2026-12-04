import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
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

Given('the new dashboard is open with {string} unticked in the Status block', async ({ world }, value: string) => {
  await openWithUnticked(world, value, 'Status');
});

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
