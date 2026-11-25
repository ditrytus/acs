import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { outcomeOf } from '../support/project.ts';
import { outcomes } from './check.ts';

// The fixture profile names the workflow "operations"; a scenario that needs
// an old name renames it first and runs the task to done; a later Given renames it again.
Given('a done task recorded under the workflow {string}', async ({ world }, name: string) => {
  const { project } = world;
  await project.replaceInProfile('ops: operations', `ops: ${name}`);
  await project.replaceInProfile('\n  operations:\n', `\n  ${name}:\n`);
  const id = await project.createTask('renamed', { type: 'ops' });
  for (const to of ['rollout', 'done']) await project.acs('move', id, to);
  world.remember('renamed', id);
});

Given('the profile renames the workflow {string} to {string} with was', async ({ world }, from: string, to: string) => {
  await world.project.replaceInProfile('ops: ' + from, 'ops: ' + to);
  await world.project.replaceInProfile(`\n  ${from}:\n    initial: new\n`, `\n  ${to}:\n    was: [${from}]\n    initial: new\n`);
});

Given('the profile renames the workflow {string} to {string} without was', async ({ world }, from: string, to: string) => {
  await world.project.replaceInProfile('ops: ' + from, 'ops: ' + to);
  await world.project.replaceInProfile(`\n  ${from}:\n`, `\n  ${to}:\n`);
});

Given('the profile declares the workflow {string} with was {string}', async ({ world }, name: string, was: string) => {
  await world.project.replaceInProfile(`\n  ${name}:\n    initial: new\n`, `\n  ${name}:\n    was: [${was}]\n    initial: new\n`);
});

When('the human runs acs list', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('list', '--all')));
});

When('the human notes the task', async ({ world }) => {
  await world.project.acs('note', world.tasks.get('renamed')!, 'after the rename');
});

Then('the task shows the workflow {string}', async ({ world }, name: string) => {
  const id = world.tasks.get('renamed')!;
  const shown = JSON.parse((await world.project.acs('show', id, '-o', 'json')).stdout);
  expect(shown.workflow).toBe(name);
});

Then('the output names the task, {string} and the profile', async ({ world }, name: string) => {
  const out = outcomes.get(world)!;
  const text = out.stdout + out.stderr;
  expect(text).toContain(world.tasks.get('renamed')!);
  expect(text).toContain(`workflow "${name}"`);
  expect(text).toContain('which profile');
});

Then('the output names {string} as both live and former', async ({ world }, name: string) => {
  const out = outcomes.get(world)!;
  const text = out.stdout + out.stderr;
  expect(text).toContain(`was "${name}", which is also the name of a live workflow`);
});

Then('the log\'s newest event on the task carries the workflow {string}', async ({ world }, name: string) => {
  const id = world.tasks.get('renamed')!;
  const history = (await world.project.show(id)).history as { sequence: number }[];
  const newest = history[history.length - 1].sequence;
  const { stdout } = await world.project.acs('check', '--event', String(newest));
  const event = JSON.parse(stdout.slice(stdout.indexOf('\n{') + 1));
  expect(event.subject).toBe(id);
  expect(event.workflow).toBe(name);
});
