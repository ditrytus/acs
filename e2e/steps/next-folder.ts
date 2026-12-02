import { rm } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { plainClone } from './repos.ts';

const folderNoted = 'the working folder';
const sequenceNoted = 'the last sequence before the folder was opened';

// startedWithFolder makes a task of the worktrees workflow and starts it, so
// that it has a working folder.
async function startedWithFolder(world: World, title: string): Promise<string> {
  await plainClone(world);
  const id = await world.project.createTask(title, { type: 'worktree' });
  await world.project.acs('move', id, 'in-development');
  world.remember(title, id);
  const { workdir } = await world.project.show(id);
  expect(workdir).toBeTruthy();
  world.noted.set(folderNoted, workdir!);
  return workdir!;
}

Given('a task {string} in development with a working folder', async ({ world }, title: string) => {
  await startedWithFolder(world, title);
});

Given('a task {string} in development with a working folder, on a project that runs on a fake cmux', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await startedWithFolder(world, title);
});

Given('a task {string} in development whose working folder was removed', async ({ world }, title: string) => {
  await rm(await startedWithFolder(world, title), { recursive: true, force: true });
});

When('the human chooses {string} beside the working folder', async ({ world }, label: string) => {
  world.noted.set(sequenceNoted, String(await world.project.lastSequence()));
  await world.nextDetail.chooseFolderAction(label);
});

When('the human chooses {string} from the menu of the row of {string}', async ({ world }, label: string, title: string) => {
  await world.next.openMenu(world.tasks.get(title)!);
  await world.next.chooseMenuFolderAction(label);
});

Then("the server opened that folder with the system's opener", async ({ world }) => {
  await expect.poll(() => world.project.opened(), { timeout: 5000 }).toEqual([world.noted.get(folderNoted)!]);
});

Then('the backend opened a terminal at that folder', async ({ world }) => {
  const folder = world.noted.get(folderNoted)!;
  await expect
    .poll(async () => (await world.project.cmuxCalls()).filter(([command]) => command === 'new-workspace').map((args) => args[args.indexOf('--cwd') + 1]), { timeout: 5000 })
    .toEqual([folder]);
  const calls = (await world.project.cmuxCalls()).filter(([command]) => command === 'new-workspace');
  expect(calls[0]).toContain(`${world.current} folder`);
  expect(calls[0]).not.toContain('--command');
});

Then('the board has no new event and no new session', async ({ world }) => {
  expect(await world.project.lastSequence()).toBe(Number(world.noted.get(sequenceNoted)));
});

Then('the detail shows no action to open a folder', async ({ world }) => {
  await world.nextDetail.expectNoFolderAction();
});

Then('the page says that the folder does not exist, with its path', async ({ world }) => {
  await world.next.expectNotice(`the folder does not exist: ${world.noted.get(folderNoted)!}`);
});
