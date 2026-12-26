import { Given, When, createTaskIn, useProposed } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

// The `world` fixture makes the project before any step runs, so these two
// steps only name the starting point of a scenario.
Given('an empty project', async () => {});

Given('a fixture project with the e2e profile', async () => {});

async function aTask({ world }: { world: World }, title: string): Promise<void> {
  world.remember(title, await world.project.createTask(title));
}

Given('a task {string}', aTask);
Given('a project with a task {string}', aTask);
Given('a project with a task {string} that has no note', aTask);
Given('a task {string} that can start', aTask);

Given('a task {string} with the label {word}', async ({ world }, title: string, label: string) => {
  world.remember(title, await world.project.createTask(title, { labels: [label] }));
});

Given('a task {string} in {word}', async ({ world }, title: string, status: string) => {
  await createTaskIn(world, title, status);
});

Given('a task {string} in {word} with a developer session', async ({ world }, title: string, status: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
});

Given('tasks {string} and {string} in {word}', async ({ world }, first: string, second: string, status: string) => {
  if (status === 'proposed') await useProposed(world);
  for (const title of [first, second]) {
    const id = await world.project.createTask(title);
    await world.project.moveToStatus(id, status);
    world.remember(title, id);
  }
});

Given(
  'a task {string} in {word} that is blocked by {string}',
  async ({ world }, title: string, status: string, blocker: string) => {
    const id = await world.project.createTask(title, { blockedBy: [world.tasks.get(blocker)!] });
    await world.project.moveToStatus(id, status, { force: true });
    world.remember(title, id);
  },
);

Given('a task {string} in {word} that waits for {string}', async ({ world }, title: string, status: string, other: string) => {
  await createTaskIn(world, title, status);
  await world.project.acsAs('developer', world.current, 'ask', world.current, '--blocked-by', world.tasks.get(other)!);
});

When('the human releases {string} to new with the CLI', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'new');
});

Given('a task {string} of (the )type {word}', async ({ world }, title: string, type: string) => {
  await world.project.ensureTaskType(type, 'delivery');
  world.remember(title, await world.project.createTask(title, { type }));
});
