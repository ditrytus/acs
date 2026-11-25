import { appendFile, chmod, mkdir, readFile, writeFile } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { checkOutcome } from './check.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

async function writeScript(world: World, path: string, text: string): Promise<void> {
  const file = join(world.project.dir, path);
  await mkdir(join(file, '..'), { recursive: true });
  await writeFile(file, text);
  await chmod(file, 0o755);
}

Given('the library profile declares the setting {string} as {string}', async ({ world }, name: string, description: string) => {
  await appendFile(join(world.project.dir, 'profile.yaml'), `settings:\n  ${name}: ${JSON.stringify(description)}\n`);
});

Given('the project supplies no settings', async () => {});

Given('no profile declares one', async () => {});

Given('no profile declares it', async () => {});

Given('the project supplies the setting {string} with the value {string}', async ({ world }, name: string, value: string) => {
  await world.project.appendConfig(`settings:\n  ${name}: ${JSON.stringify(value)}\n`);
});

Given('the hand-over transition has a check, an action and a trigger probe that each record their environment', async ({ world }) => {
  await writeScript(world, 'checks/rec-check.sh', 'env > "$ACS_BOARD/env-check.txt"\n');
  await writeScript(world, 'actions/rec-action.sh', 'env > "$ACS_BOARD/env-action.txt"\n');
  await writeScript(world, 'triggers/rec-probe.sh', 'env > "$ACS_BOARD/env-probe.txt"\nexit 1\n');
  await world.project.replaceInProfile(
    'hand-over:  {from: in-development, to: review, restrict: [developer, human]}',
    'hand-over:  {from: in-development, to: review, restrict: [developer, human], validate: [{check: checks/rec-check.sh}], actions: [rec-action]}',
  );
  await world.project.replaceInProfile('pr-merged: {probe: triggers/never.sh}', 'pr-merged: {probe: triggers/rec-probe.sh}');
  await appendFile(join(world.project.dir, 'profile.yaml'), 'actions:\n  rec-action: {run: actions/rec-action.sh}\n');
});

Given('the hand-over transition has a check that records its environment', async ({ world }) => {
  await writeScript(world, 'checks/rec-check.sh', 'env > "$ACS_BOARD/env-check.txt"\n');
  await world.project.replaceInProfile(
    'hand-over:  {from: in-development, to: review, restrict: [developer, human]}',
    'hand-over:  {from: in-development, to: review, restrict: [developer, human], validate: [{check: checks/rec-check.sh}]}',
  );
});

Given("the reviewer's note for in-review says {string}", async ({ world }, text: string) => {
  await writeScript(world, 'notes/in-review/reviewer.md', `${text}\n`);
});

Given("the reviewer's agent file says {string}", async ({ world }, text: string) => {
  await writeScript(world, 'agents/reviewer.md', `${text}\n`);
});

When('the developer hands over the task', async ({ world }) => {
  const id = await world.project.createTask('Settings');
  world.remember('Settings', id);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.acsAs('developer', id, 'move', id, 'review');
  await world.project.acs('poll');
});

When("the reviewer's prompt is composed", async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('prompt', '--role', 'reviewer')));
});

Then('each of the three recorded ACS_SETTING_REVIEW_TEAM as {string}', async ({ world }, value: string) => {
  for (const name of ['check', 'action', 'probe']) {
    const text = await readFile(join(world.project.dir, `env-${name}.txt`), 'utf8');
    expect(text, name).toContain(`ACS_SETTING_REVIEW_TEAM=${value}\n`);
  }
});

Then('the output names the setting, the library profile file and the project file', async ({ world }) => {
  const outcome = checkOutcome(world);
  const out = outcome.stdout + outcome.stderr;
  expect(out).toContain('"review_team"');
  expect(out).toContain(join(world.project.dir, 'profile.yaml'));
  expect(out).toContain(join(world.project.dir, 'acs.yaml'));
});

Then('the output warns that the setting has no declaration', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.stderr).toContain('setting "review_team" has no declaration');
});

Then('the output has no line about settings', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect((outcome.stdout + outcome.stderr).toLowerCase()).not.toContain('setting');
});

Then('it says {string}', async ({ world }, text: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).toBe(0);
  expect(outcome.stdout).toContain(text);
});

Then('it says {string} followed by the home directory and {string}', async ({ world }, head: string, tail: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).toBe(0);
  expect(outcome.stdout).toContain(head + homedir() + tail);
});

Then('the check saw ACS_SETTING_WIKI as the home directory followed by {string}', async ({ world }, tail: string) => {
  const text = await readFile(join(world.project.dir, 'env-check.txt'), 'utf8');
  expect(text).toContain(`ACS_SETTING_WIKI=${homedir()}${tail}\n`);
});

Then('it fails', async ({ world }) => {
  expect(outcomes.get(world)!.code).not.toBe(0);
});

Then('the output names the agent file and the setting', async ({ world }) => {
  const out = outcomes.get(world)!;
  const text = out.stdout + out.stderr;
  expect(text).toContain(join(world.project.dir, 'agents', 'reviewer.md'));
  expect(text).toContain('review_team');
});
