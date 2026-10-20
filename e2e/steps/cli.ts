import { expect } from '@playwright/test';
import { When, Then } from '../support/fixtures.ts';

async function createTask({ world }: { world: import('../support/fixtures.ts').World }, title: string) {
  const { stdout } = await world.project.acs('create', '--title', title, '--type', 'feature');
  const id = stdout.split(/\s+/)[0];
  world.tasks.set(title, id);
}

When('the human creates a task {string}', createTask);

Then('acs list shows {string} in {word}', async ({ world }, title: string, status: string) => {
  const { stdout } = await world.project.acs('list');
  expect(stdout).toMatch(new RegExp(`^${world.tasks.get(title)}\\s+\\S+\\s+${status}\\s+${title}$`, 'm'));
});

Then('acs show says {string} is in {word}', async ({ world }, title: string, status: string) => {
  const { stdout } = await world.project.acs('show', world.tasks.get(title)!);
  expect(stdout).toMatch(new RegExp(`^status\\s+${status}\\b`, 'm'));
});
