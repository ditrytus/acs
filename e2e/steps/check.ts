import { cp, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { supportDir } from '../support/paths.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

export const outcomes = new WeakMap<World, CliOutcome>();

// checkOutcome is the outcome of the latest "When the human runs acs check" of a scenario.
export function checkOutcome(world: World): CliOutcome {
  return outcomes.get(world)!;
}

export async function writeProse(world: World, path: string, text: string): Promise<void> {
  const file = join(world.project.dir, path);
  await mkdir(join(file, '..'), { recursive: true });
  await writeFile(file, `${text}\n`);
}

Given("the developer's note for in-development says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'notes/in-development/developer.md', `Text.\n${text}`);
});

Given("the developer's agent file says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'agents/developer.md', text);
});

Given("the human's note for review says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'notes/review/human.md', text);
});

Given("the project extends a library profile whose developer's agent file names a status no transition reaches", async ({ world }) => {
  const lib = join(world.project.dir, 'lib');
  await mkdir(lib, { recursive: true });
  await cp(join(supportDir, 'profile.yaml'), join(lib, 'profile.yaml'));
  for (const sub of ['checks', 'triggers']) await cp(join(supportDir, sub), join(lib, sub), { recursive: true });
  await mkdir(join(lib, 'agents'), { recursive: true });
  await writeFile(join(lib, 'agents', 'developer.md'), 'You are the developer.\nacs move $ACS_TASK nowhere\n');
  await writeFile(join(world.project.dir, 'profile.yaml'), 'profile: e2e-lib\nextends: lib/profile.yaml\n');
});

When('the human runs acs check', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('it refuses', async ({ world }) => {
  expect(outcomes.get(world)!.code).not.toBe(0);
});

Then('it passes', async ({ world }) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.stdout + outcome.stderr).not.toContain('acs move');
  expect(outcome.code).toBe(0);
});

Then('the output names the note file, its line, the developer, done and the statuses it may reach', async ({ world }) => {
  const out = outcomes.get(world)!.stdout;
  expect(out).toContain(`notes/in-development/developer.md:2:`);
  expect(out).toContain('the developer has no transition to done');
  expect(out).toContain('from in-development it may move to in-review, review');
});

Then('the output names the library file by its path', async ({ world }) => {
  const out = outcomes.get(world)!.stdout;
  expect(out).toContain('lib/agents/developer.md:2:');
  expect(out).toContain('nowhere');
});

Given('a project whose profile gives a transition a check script that is not there', async ({ world }) => {
  await world.project.replaceInProfile('checks/pass.sh', 'checks/gone.sh');
});

Given("a project that extends a library, and overrides one of its transitions with a check path that exists only in the library's folder", async ({ world }) => {
  const lib = join(world.project.dir, 'lib');
  await mkdir(lib, { recursive: true });
  await cp(join(supportDir, 'profile.yaml'), join(lib, 'profile.yaml'));
  for (const sub of ['checks', 'triggers', 'agents']) await cp(join(supportDir, sub), join(lib, sub), { recursive: true });
  await cp(join(supportDir, 'checks', 'pass.sh'), join(lib, 'checks', 'only-library.sh'));
  await writeFile(
    join(world.project.dir, 'profile.yaml'),
    `profile: e2e-lib
extends: lib/profile.yaml
workflows:
  delivery:
    transitions:
      accept: {validate: [{check: checks/only-library.sh}]}
`,
  );
});

Given('a project whose profile names a probe and an action script that are not there', async ({ world }) => {
  await world.project.replaceInProfile('triggers/never.sh', 'triggers/gone.sh');
  await world.project.replaceInProfile('triggers:\n', 'actions:\n  announce: {run: actions/gone.sh}\ntriggers:\n');
});

When('the human runs the check', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('the check fails and names the transition, the script and where it looked', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/transition accept of workflow delivery: check checks\/gone\.sh not found at \/\S+\/checks\/gone\.sh\n/);
});

Then('the check fails and names that transition', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/transition accept of workflow delivery: check checks\/only-library\.sh not found at \/\S+\/checks\/only-library\.sh\n/);
});

Then('the check names both', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/trigger pr-merged: probe triggers\/gone\.sh not found at \/\S+\/triggers\/gone\.sh\n/);
  expect(stdout).toMatch(/action announce: script actions\/gone\.sh not found at \/\S+\/actions\/gone\.sh\n/);
});

Then('the check passes', async ({ world }) => {
  expect(checkOutcome(world).code).toBe(0);
});
