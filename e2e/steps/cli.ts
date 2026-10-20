import { expect } from '@playwright/test';
import { When, Then } from '../support/fixtures.ts';

When('the human creates a task {string}', async ({ world }, title: string) => {
  const { stdout } = await world.project.acs('create', '--title', title, '--type', 'feature');
  world.tasks.set(title, stdout.split(/\s+/)[0]);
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
