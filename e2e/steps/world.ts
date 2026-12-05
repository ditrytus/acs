import { Given, createTaskIn, useProposed } from '../support/fixtures.ts';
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

Given('a task {string} of type {word} with priority {int}', async ({ world }, title: string, type: string, priority: number) => {
  world.remember(title, await world.project.createTask(title, { type, priority }));
});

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

Given('tasks {string} and {string}', async ({ world }, first: string, second: string) => {
  world.remember(first, await world.project.createTask(first));
  world.remember(second, await world.project.createTask(second));
});

Given('tasks {string} and {string} in {word}', async ({ world }, first: string, second: string, status: string) => {
  if (status === 'proposed') await useProposed(world);
  for (const title of [first, second]) {
    const id = await world.project.createTask(title);
    await world.project.moveToStatus(id, status);
    world.remember(title, id);
  }
});

Given('tasks {string} and {string} moved to done, {string} first', async ({ world }, first: string, second: string, earlier: string) => {
  for (const title of earlier === first ? [first, second] : [second, first]) {
    const id = await world.project.createTask(title);
    await world.project.moveToStatus(id, 'done');
    world.remember(title, id);
  }
});

Given('a note on {string} that names the id of {string}', async ({ world }, title: string, other: string) => {
  await world.project.acs('note', world.tasks.get(title)!, `See ${world.tasks.get(other)!} for the rest.`);
});

Given('forty tasks in draft', async ({ world }) => {
  for (let n = 1; n <= 40; n++) await world.project.createTask(`Filler ${n}`);
});

Given('a task {string} with a body of two hundred lines', async ({ world }, title: string) => {
  const body = Array.from({ length: 200 }, (_, n) => `Line ${n + 1} of the body.`).join('\n\n');
  world.remember(title, await world.project.createTask(title, { body }));
});

Given('a task {string} in draft created after them', async ({ world }, title: string) => {
  world.remember(title, await world.project.createTask(title));
});
