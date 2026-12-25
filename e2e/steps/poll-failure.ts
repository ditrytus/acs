import { readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const id = (world: World, title: string) => world.tasks.get(title)!;

const failing = (world: World) => join(world.project.dir, `action-fails-${world.current}`);

// createFiringTask makes a task in status whose triggered move from it fires,
// and fails in its action with output.
async function createFiringTask(world: World, title: string, status: 'human-review' | 'in-development', output: string) {
  await world.project.addFailingMove(status);
  await createTaskIn(world, title, status);
  await writeFile(join(world.project.dir, `conflict-${world.current}`), '');
  await writeFile(failing(world), output);
}

Given(
  'a task {string} in human-review whose trigger fires and whose move has an action that fails with {string}',
  async ({ world }, title: string, output: string) => {
    await createFiringTask(world, title, 'human-review', output);
  },
);

Given(
  'a task {string} in development whose trigger fires and whose move has an action that fails with {string}',
  async ({ world }, title: string, output: string) => {
    await createFiringTask(world, title, 'in-development', output);
  },
);

When('the board is polled {int} times', async ({ world }, times: number) => {
  for (let i = 0; i < times; i++) await world.project.acsOutcome('poll');
});

When('the action starts to pass', async ({ world }) => {
  await rm(failing(world));
});

When('the action starts to fail with {string}', async ({ world }, output: string) => {
  await writeFile(failing(world), output);
});

const failedLines = async (world: World, title: string) =>
  (await world.project.summaries(id(world, title))).filter((line) => /`free-worktree` failed/.test(line));

Then('the history of {string} has one line for the failed action', async ({ world }, title: string) => {
  expect(await failedLines(world, title)).toHaveLength(1);
});

Then('the history of {string} has two lines for the failed action', async ({ world }, title: string) => {
  expect(await failedLines(world, title)).toHaveLength(2);
});

async function needsYou(world: World): Promise<string> {
  await world.project.acs('render');
  const board = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  const start = board.indexOf('## Needs you');
  const end = board.indexOf('\n## ', start + 1);
  return board.slice(start, end < 0 ? undefined : end);
}

Then('Needs you lists {string} with the move, the action and {string}', async ({ world }, title: string, output: string) => {
  const section = await needsYou(world);
  const block = section.slice(section.indexOf('### Failed moves'));
  expect(block).toContain(id(world, title));
  expect(block).toContain('human-review -> in-development');
  expect(block).toContain('`free-worktree`');
  expect(block).toContain(output);
});

Then('Needs you does not list {string}', async ({ world }, title: string) => {
  expect(await needsYou(world)).not.toContain('### Failed moves');
  expect(await needsYou(world)).not.toContain(`**${id(world, title)}**`);
});
