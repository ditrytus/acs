import { mkdir, readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { supportDir } from '../support/paths.ts';
import { outcomeOf } from '../support/project.ts';

// emptyDir is the directory that the scenario made for its init.
function emptyDir(world: World): string {
  return world.noted.get('init-dir')!;
}

// init runs acs init with a library profile in the scenario's empty directory,
// in the shell of the human with the variables of exported added.
async function init(world: World, exported: Record<string, string> = {}): Promise<void> {
  const outcome = await outcomeOf(world.project.acsWithEnvIn(emptyDir(world), exported,
    'init', '--name', 'fresh', '--prefix', 'F', '--profile', join(supportDir, 'profile.yaml'), '--checkpoint', 'off'));
  world.noted.set('outcome', JSON.stringify(outcome));
}

Given('an empty directory', async ({ world }) => {
  const dir = join(world.project.dir, 'empty');
  await mkdir(dir);
  world.noted.set('init-dir', dir);
});

When('a harness session with no agent runs init with a library profile there', async ({ world }) => {
  await init(world, { CLAUDECODE: '1', CLAUDE_CODE_SESSION_ID: 'a-session-with-no-agent' });
});

When('the human runs init with a library profile there', async ({ world }) => {
  await init(world);
});

Then('the directory is still empty', async ({ world }) => {
  expect(await readdir(emptyDir(world))).toEqual([]);
});

Then("the directory has a project, its profile and the coordinator's prose", async ({ world }) => {
  const { code, stderr } = JSON.parse(world.noted.get('outcome')!);
  expect(code, stderr).toBe(0);
  const dir = emptyDir(world);
  expect(await readFile(join(dir, 'acs.yaml'), 'utf8')).toContain('name: fresh');
  expect(await readFile(join(dir, 'profile.yaml'), 'utf8')).toContain('extends:');
  expect(await readFile(join(dir, 'agents', 'coordinator.md'), 'utf8')).toContain('## Project facts');
});
