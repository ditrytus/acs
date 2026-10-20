import { expect } from '@playwright/test';
import { When, Then } from '../support/fixtures.ts';

When('the human creates a task {string}', async ({ world }, title: string) => {
  world.remember(title, await world.project.createTask(title));
});

When('the human creates a task {string} of type {word}', async ({ world }, title: string, type: string) => {
  world.remember(title, await world.project.createTask(title, { type }));
});

When('the human releases the task to new with the CLI', async ({ world }) => {
  await world.project.acs('move', world.current, 'new');
});

When('the developer asks {string} on the task', async ({ world }, question: string) => {
  await world.project.acsAs('developer', world.current, 'ask', world.current, question);
});

Then('acs list shows {string} in {word}', async ({ world }, title: string, status: string) => {
  const { stdout } = await world.project.acs('list', '-o', 'json');
  const tasks: { id: string; status: string }[] = JSON.parse(stdout);
  expect(tasks.find((task) => task.id === world.tasks.get(title))?.status).toBe(status);
});

Then('acs show says {string} is in {word}', async ({ world }, title: string, status: string) => {
  const { stdout } = await world.project.acs('show', world.tasks.get(title)!, '-o', 'json');
  expect(JSON.parse(stdout).status).toBe(status);
});

Then('acs show says the task is in {word}', async ({ world }, status: string) => {
  const { stdout } = await world.project.acs('show', world.current, '-o', 'json');
  expect(JSON.parse(stdout).status).toBe(status);
});
