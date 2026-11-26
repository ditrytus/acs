import { mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();
const said = new WeakMap<World, string>();

// The prose wraps its lines, so a sentence is matched with each run of
// white space read as one space.
function flat(text: string): string {
  return text.replace(/\s+/g, ' ');
}

export function promptOutcome(world: World): CliOutcome {
  return outcomes.get(world)!;
}

Given('the profile declares the agent type architect', async ({ world }) => {
  await world.project.replaceInProfile('agents:\n', 'agents:\n  architect:   {model: opus, scope: project}\n');
  await mkdir(join(world.project.dir, 'agents'), { recursive: true });
  await writeFile(join(world.project.dir, 'agents', 'architect.md'), 'You shape each task of this project.\n');
});

Given('the profile declares no agent type architect', async ({ world }) => {
  expect(await readFile(join(world.project.dir, 'profile.yaml'), 'utf8')).not.toContain('architect');
});

When("the {word}'s prompt is composed", async ({ world }, role: string) => {
  outcomes.set(world, await outcomeOf(world.project.acs('prompt', '--role', role)));
});

Then('it says {string}', async ({ world }, text: string) => {
  const outcome = promptOutcome(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(flat(outcome.stdout)).toContain(text);
  said.set(world, text);
});

Then('it does not say {string}', async ({ world }, text: string) => {
  const outcome = promptOutcome(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(flat(outcome.stdout)).not.toContain(text);
});

// The root prose on a stack is the one section "A stack ends"; it ends at the
// next heading of the same level.
Then('the root section does not say {string}', async ({ world }, text: string) => {
  const outcome = promptOutcome(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  const section = outcome.stdout.split(/^## /m).find((part) => part.startsWith('A stack ends\n'));
  expect(section, outcome.stdout).toBeDefined();
  expect(flat(section!)).not.toContain(text);
});

Then('it does not say {string} before that sentence', async ({ world }, text: string) => {
  const out = flat(promptOutcome(world).stdout);
  expect(out.slice(0, out.indexOf(said.get(world)!))).not.toContain(text);
});

Then('it fails', async ({ world }) => {
  expect(promptOutcome(world).code).not.toBe(0);
});
