import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { projectName } from '../support/project.ts';
import { currentBranch, plainClone } from './repos.ts';

// The start of a delivery task makes its branch and worktree before it starts
// the developer's session.
async function startMakesBranches(world: World): Promise<void> {
  await plainClone(world);
  await world.project.replaceInProfile(
    'validate: [{blockers: done}], actions: [agent.spawn]',
    'validate: [{blockers: done}], actions: [branch.create, worktree.create, agent.spawn]',
  );
}

async function start(world: World): Promise<void> {
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development');
}

async function expectBase(world: World, title: string): Promise<void> {
  expect(await launcherScript(world)).toContain(`\nexport ACS_STACKED_ON='${world.tasks.get(title)}'\n`);
}

async function expectBaseBranch(world: World, title: string): Promise<void> {
  const dir = join(world.noted.get('worktrees')!, world.tasks.get(title)!);
  const branch = await currentBranch(dir);
  expect(await launcherScript(world)).toContain(`\nexport ACS_STACKED_ON_BRANCH='${branch}'\n`);
}

async function launcherScript(world: World): Promise<string> {
  return readFile(join(world.project.dir, 'prompts', `acs-${projectName}-${world.current}-developer.sh`), 'utf8');
}

Given('a task stacked on a base task that has a branch', async ({ world }) => {
  await startMakesBranches(world);
  const base = await world.project.createTask('base');
  await world.project.moveToStatus(base, 'new');
  world.remember('base', base);
  await start(world);
  const stacked = await world.project.createTask('stacked', { stackedOn: base });
  await world.project.moveToStatus(stacked, 'new');
  world.remember('stacked', stacked);
});

async function startedBase(world: World, title: string): Promise<string> {
  const base = await world.project.createTask(title);
  await world.project.moveToStatus(base, 'new');
  world.remember(title, base);
  await start(world);
  return base;
}

Given('a task stacked on a base task A that has a branch', async ({ world }) => {
  await startMakesBranches(world);
  await world.project.replaceInProfile(
    '      hand-over:  {from: in-development, to: review, restrict: [developer, human]}',
    '      hand-over:  {from: in-development, to: review, restrict: [developer, human]}\n      requeue:    {from: in-development, to: new, restrict: human, actions: [agents.close]}',
  );
  const base = await startedBase(world, 'A');
  const stacked = await world.project.createTask('stacked', { stackedOn: base });
  await world.project.moveToStatus(stacked, 'new');
  world.remember('stacked', stacked);
});

// The task starts once on A, so that its branch has a recorded start, and goes
// back to new, which closes its session, before the restack.
Given('the task is restacked on a base task B that has a branch', async ({ world }) => {
  const stacked = world.tasks.get('stacked')!;
  await start(world);
  await world.project.acs('move', stacked, 'new');
  const base = await startedBase(world, 'B');
  await world.project.acs('edit', stacked, '--stacked-on', base);
  world.remember('stacked', stacked);
});

Given('a task that is not stacked', async ({ world }) => {
  const id = await world.project.createTask('alone');
  await world.project.moveToStatus(id, 'new');
  world.remember('alone', id);
});

When(/^the coordinator starts (?:the stacked task|it)$/, async ({ world }) => {
  await start(world);
});

Then("the session's environment carries ACS_STACKED_ON as the base's id", async ({ world }) => {
  await expectBase(world, 'base');
});

Then("ACS_STACKED_ON_BRANCH as the base's branch", async ({ world }) => {
  await expectBaseBranch(world, 'base');
});

Then("the session's environment carries ACS_STACKED_ON as B's id", async ({ world }) => {
  await expectBase(world, 'B');
});

Then("ACS_STACKED_ON_BRANCH as B's branch", async ({ world }) => {
  await expectBaseBranch(world, 'B');
});

Then("the session's environment carries no ACS_STACKED_ON variable", async ({ world }) => {
  const script = await launcherScript(world);
  expect(script).toContain('export ACS_TASK=');
  expect(script).not.toContain('ACS_STACKED_ON');
});
