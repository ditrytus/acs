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

Given('a task that is not stacked', async ({ world }) => {
  const id = await world.project.createTask('alone');
  await world.project.moveToStatus(id, 'new');
  world.remember('alone', id);
});

When(/^the coordinator starts (?:the stacked task|it)$/, async ({ world }) => {
  await start(world);
});

Then("the session's environment carries ACS_STACKED_ON as the base's id", async ({ world }) => {
  expect(await launcherScript(world)).toContain(`\nexport ACS_STACKED_ON='${world.tasks.get('base')}'\n`);
});

Then("ACS_STACKED_ON_BRANCH as the base's branch", async ({ world }) => {
  const dir = join(world.noted.get('worktrees')!, world.tasks.get('base')!);
  const branch = await currentBranch(dir);
  expect(await launcherScript(world)).toContain(`\nexport ACS_STACKED_ON_BRANCH='${branch}'\n`);
});

Then("the session's environment carries no ACS_STACKED_ON variable", async ({ world }) => {
  const script = await launcherScript(world);
  expect(script).toContain('export ACS_TASK=');
  expect(script).not.toContain('ACS_STACKED_ON');
});
