import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { checkOutcome } from './check.ts';
import { flat, promptOutcome } from './prompt.ts';
import { runInSession } from './prompt-stale.ts';

const usage = 'acs assume ID TEXT';
const when = 'You made a choice that the task does not state and that is cheap to change. Record it and go on.';
const withdrawWhen = 'The default no longer holds. Do not leave it for the human to clear.';
const description = 'A default that the opener took. Nothing waits for it.';
const testerSentence = 'Record the data that you made up for a test.';
const changedWhen = 'You picked a value that nobody gave you.';

const help = new WeakMap<World, string>();

const assumption = (keys: string) => `items:\n  assumption:\n    open:\n${keys}`;

function prompted(world: World): string {
  const outcome = promptOutcome(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  return flat(outcome.stdout);
}

const times = (text: string, part: string) => text.split(part).length - 1;

Then('it says the usage line of the assumption once', async ({ world }) => {
  expect(times(prompted(world), usage)).toBe(1);
});

Then('it says when to record an assumption once', async ({ world }) => {
  expect(times(prompted(world), when)).toBe(1);
});

Then('it says {string} once', async ({ world }, text: string) => {
  expect(times(prompted(world), text)).toBe(1);
});

Then('it says when to withdraw an assumption once', async ({ world }) => {
  const prompt = prompted(world);
  expect(times(prompt, withdrawWhen)).toBe(1);
  expect(times(prompt, 'no longer holds')).toBe(1);
});

Given('a fixture profile whose assumption has a sentence for the tester', async ({ world }) => {
  await world.project.replaceInProfile('agents:\n', 'agents:\n  tester:      {model: sonnet}\n');
  await world.project.addToProfile(assumption(`      roles:\n        tester: ${testerSentence}\n`));
});

Then('it says that sentence', async ({ world }) => {
  expect(prompted(world)).toContain(testerSentence);
});

Then('it does not say that sentence', async ({ world }) => {
  expect(prompted(world)).not.toContain(testerSentence);
});

When('the developer reads the help of the assumption', async ({ world }) => {
  help.set(world, (await world.project.acs('item', 'help', 'assumption')).stdout);
});

Then("the help holds the lines that the developer's prompt has for the assumption", async ({ world }) => {
  const { stdout } = await world.project.acs('prompt', '--role', 'developer');
  const start = stdout.indexOf(usage);
  expect(start, stdout).toBeGreaterThanOrEqual(0);
  const lines = stdout.slice(start, stdout.indexOf('```', start)).trimEnd().split('\n');
  expect(lines.length).toBeGreaterThan(3);
  for (const line of lines) expect(help.get(world)).toContain(line);
});

Then('the help holds the description of the assumption', async ({ world }) => {
  expect(help.get(world)).toContain(description);
});

Given('a fixture profile whose assumption has a when of {int} words', async ({ world }, words: number) => {
  await world.project.addToProfile(assumption(`      when: ${Array(words).fill('word').join(' ')}\n`));
});

Then('the check fails and names the type {string} and the limit of {int} words', async ({ world }, type: string, limit: number) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain(`items.${type}.open.when`);
  expect(outcome.stdout + outcome.stderr).toContain(`the limit is ${limit} words`);
});

Then('the human can still list the tasks', async ({ world }) => {
  await world.project.acs('list');
});

When('the profile changes the when of the assumption', async ({ world }) => {
  await world.project.addToProfile(assumption(`      when: ${changedWhen}\n`));
});

Then("the diff of the developer's prompt shows the changed line", async ({ world }) => {
  const { stdout } = await runInSession(world, 'developer', 'prompt', '--diff');
  expect(stdout).toContain(`+  ${changedWhen}`);
  expect(stdout).toContain(`-  ${when}`);
});
