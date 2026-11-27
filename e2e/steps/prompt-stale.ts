import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { launcherExports } from './otel.ts';

interface ShownSession {
  agent: string;
  prompt?: string;
}

// deployerPrompt is how the latest "the human shows the task" marked the
// prompt of the deployer's session.
function deployerPrompt(world: World): string | undefined {
  const sessions = JSON.parse(world.noted.get('shown sessions')!) as ShownSession[];
  return sessions.find((s) => s.agent === 'deployer')?.prompt;
}

Given('the profile has a second workflow whose rollout is also owned by the deployer', async ({ world }) => {
  const profile = await readFile(join(world.project.dir, 'profile.yaml'), 'utf8');
  const shared = profile.match(/rollout: +\{category: active, owner: deployer\b/g) ?? [];
  expect(shared.length).toBeGreaterThanOrEqual(2);
});

When("the deployer's note for rollout changes", async ({ world }) => {
  const dir = join(world.project.dir, 'notes', 'rollout');
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, 'deployer.md'), 'Check the version after the install.\n');
});

When('the human shows the task', async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current, '-o', 'json');
  world.noted.set('shown sessions', JSON.stringify(JSON.parse(stdout).sessions));
});

Then("the deployer session's prompt reads {word}", async ({ world }, state: string) => {
  expect(deployerPrompt(world)).toBe(state);
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toMatch(new RegExp(`^session deployer: .*, prompt: ${state}\\b`, 'm'));
});

// With no difference, the command prints one line that says so, and no diff.
Then('acs prompt --diff in that session prints nothing', async ({ world }) => {
  const exported = await launcherExports(world, 'deployer');
  const { stdout, stderr } = await world.project.acsWithEnv(Object.fromEntries(exported), 'prompt', '--diff');
  expect(stdout).toBe('your prompt has not changed.\n');
  expect(stderr).not.toContain('your prompt changed');
});
