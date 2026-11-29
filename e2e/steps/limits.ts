import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { supportDir } from '../support/paths.ts';
import type { CliOutcome } from '../support/project.ts';
import { flat, printPrompt, promptOutcome } from './prompt.ts';

const polls = new WeakMap<World, CliOutcome>();

const id = (world: World, title: string) => world.tasks.get(title)!;

const statusOf = async (world: World, title: string) => (await world.project.show(id(world, title))).status;

Given(/^a project whose profile limits the statuses in-development and in-review together to (\d+) tasks?$/, async ({ world }, max: string) => {
  const text = await readFile(join(supportDir, 'limits.yaml'), 'utf8');
  expect(text).toContain('    max: 1\n');
  await writeFile(join(world.project.dir, 'profile.yaml'), text.replace('    max: 1\n', `    max: ${max}\n`));
});

const heldReason = 'returns to in-development when the limit in-flight frees';

Given('a limit that is full', async ({ world }) => {
  await world.project.replaceInProfile(
    'triggers:\n',
    'limits:\n  in-flight:\n    max: 1\n    statuses:\n      delivery: [in-development]\ntriggers:\n',
  );
  await createTaskIn(world, 'Holder', 'in-development');
});

// askInsideLimit makes a task that asks from in-development, the status that
// the limit counts. The human moves it there, so the full limit lets it in.
async function askInsideLimit(world: World, title: string, question: string): Promise<void> {
  await createTaskIn(world, title, 'in-development');
  await world.project.acsAs('developer', world.current, 'ask', world.current, question);
}

async function answerAsCoordinator(world: World, title: string, text: string): Promise<void> {
  await world.project.acsAs('coordinator', id(world, title), 'answer', id(world, title), text);
}

Given('a task {string} that asked {string} from a status inside the limit', async ({ world }, title: string, question: string) => {
  await askInsideLimit(world, title, question);
});

Given('a task {string} whose question was answered and whose return waits', async ({ world }, title: string) => {
  await askInsideLimit(world, title, 'Which colour?');
  await answerAsCoordinator(world, title, 'Blue');
});

When('the coordinator answers {string} with {string}', async ({ world }, title: string, text: string) => {
  await answerAsCoordinator(world, title, text);
});

Then('{string} still waits for its return', async ({ world }, title: string) => {
  expect(await statusOf(world, title)).toBe('awaiting-decision');
  const { stdout } = await world.project.acs('show', id(world, title));
  expect(stdout).toContain(heldReason);
});

Then('Needs you does not list the question of {string}', async ({ world }, title: string) => {
  await world.dashboard.expectNoNeedsYouQuestion(id(world, title));
});

Then('the tab shows no answer box', async ({ world }) => {
  await world.taskTab.expectNoAnswerBox(world.current);
});

Then('the tab says that the return waits, with the reason', async ({ world }) => {
  await world.taskTab.expectReturnWaits(heldReason);
});

Given('a task {string} that asked a question from in-development', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'in-development');
  await world.project.acsAs('developer', world.current, 'ask', world.current, 'Which colour?');
});

Given('a task {string} in human-review whose trigger for a conflict fires', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await writeFile(join(world.project.dir, `conflict-${world.current}`), '');
});

When('the reviewer sends {string} back', async ({ world }, title: string) => {
  await world.project.acsAs('reviewer', id(world, title), 'move', id(world, title), 'in-development');
});

// The owner of the status that the task is in makes the move, so that the
// limit applies to it.
When('{string} moves to human-review', async ({ world }, title: string) => {
  const owner = (await statusOf(world, title)) === 'in-review' ? 'reviewer' : 'developer';
  await world.project.acsAs(owner, id(world, title), 'move', id(world, title), 'human-review');
});

When('the human starts {string}', async ({ world }, title: string) => {
  await world.project.acs('move', id(world, title), 'in-development');
});

When('the coordinator answers the question of {string}', async ({ world }, title: string) => {
  await world.project.acsAs('coordinator', id(world, title), 'answer', id(world, title), 'Blue.');
});

When('the board is polled', async ({ world }) => {
  polls.set(world, await world.project.acsOutcome('poll'));
});

Then('the move is refused and names the limit and {string}', async ({ world }, title: string) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain(`limit in-flight is full (1 of 1): ${id(world, title)}`);
});

Then(/^"([^"]*)" is (?:still )?in ([\w-]+)$/, async ({ world }, title: string, status: string) => {
  expect(await statusOf(world, title)).toBe(status);
});

Then('{string} still waits, and says that it returns when the limit frees', async ({ world }, title: string) => {
  expect(await statusOf(world, title)).toBe('awaiting-decision');
  const { stdout } = await world.project.acs('show', id(world, title));
  expect(stdout).toContain('returns to in-development when the limit in-flight frees');
});

Then('{string} is still in human-review, and the poll reports no error', async ({ world }, title: string) => {
  expect(await statusOf(world, title)).toBe('human-review');
  const outcome = polls.get(world)!;
  expect(outcome.code).toBe(0);
  expect(outcome.stderr).toBe('');
});

Then('acs show of {string} says under the conflict transition that the limit in-flight is full', async ({ world }, title: string) => {
  const { stdout } = await world.project.acs('show', id(world, title));
  const conflict = stdout.slice(stdout.indexOf('  conflict:'), stdout.indexOf('  accept:'));
  expect(conflict).toContain(`limit in-flight is full (1 of 1): ${id(world, 'Second')}`);
});

const merged = new WeakMap<World, string>();

Given('a library profile with the limits {string} and {string}', async ({ world }, first: string, second: string) => {
  const text = await readFile(join(supportDir, 'limits.yaml'), 'utf8');
  const added = `limits:\n  ${second}:\n    max: 1\n    statuses:\n      delivery: [in-review]\n`;
  expect(text).toContain(`  ${first}:\n`);
  await writeFile(join(world.project.dir, 'library.yaml'), text.replace('limits:\n', added));
});

Given('a project profile that sets only the max of {string}', async ({ world }, name: string) => {
  await writeFile(
    join(world.project.dir, 'profile.yaml'),
    `profile: child\nextends: ./library.yaml\nlimits:\n  ${name}:\n    max: 2\n`,
  );
});

When('the human prints the merged profile with origins', async ({ world }) => {
  merged.set(world, (await world.project.acs('profile', 'show', '--merged', '--origin')).stdout);
});

Then(/^"([^"]*)" is marked as from the (project|library) profile$/, async ({ world }, name: string, level: string) => {
  const file = level === 'project' ? 'profile.yaml' : 'library.yaml';
  expect(merged.get(world)).toMatch(new RegExp(`^ +${name}: # from .*/${file}$`, 'm'));
});

const asked = new WeakMap<World, { kind: string; name: string; max: number; count: number; tasks: string[] }[]>();

When('the human asks for the limits', async ({ world }) => {
  const { stdout } = await world.project.acs('limits', '-o', 'json');
  asked.set(world, JSON.parse(stdout));
  world.noted.set('limits', (await world.project.acs('limits')).stdout);
});

const expectLimit = (world: World, count: number, max: number, ids: string[]) => {
  expect(asked.get(world)).toContainEqual({ kind: 'limit', name: 'in-flight', max, count, tasks: ids });
  expect(world.noted.get('limits')).toMatch(new RegExp(`^in-flight +${count} of ${max}${ids.map((i) => ` +${i}`).join('')}$`, 'm'));
};

Then('the limit holds {int} of {int} tasks and names {string}', async ({ world }, count: number, max: number, title: string) => {
  expectLimit(world, count, max, [id(world, title)]);
});

Then('the limit holds {int} of {int} tasks', async ({ world }, count: number, max: number) => {
  expectLimit(world, count, max, []);
});

Then('the header says that the limit holds {int} of {int}', async ({ world }, count: number, max: number) => {
  await world.dashboard.expectLimit('in-flight', count, max, false);
});

Then('the header says that the limit holds {int} of {int}, and marks it as full', async ({ world }, count: number, max: number) => {
  await world.dashboard.expectLimit('in-flight', count, max, true);
});

Then('the header\'s limit lists {string}', async ({ world }, title: string) => {
  await world.dashboard.expectLimitTasks('in-flight', [id(world, title)]);
});

Then('the header\'s limit lists {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.dashboard.expectLimitTasks('in-flight', [id(world, first), id(world, second)]);
});

Given('a profile with a limit', async ({ world }) => {
  expect(await readFile(join(world.project.dir, 'profile.yaml'), 'utf8')).toMatch(/^limits:$/m);
});

When('the human prints the prompt of the coordinator', async ({ world }) => {
  await printPrompt(world, 'coordinator');
});

function expectPromptToSay(world: World, sentence: string): void {
  const outcome = promptOutcome(world);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(flat(outcome.stdout)).toContain(sentence);
}

Then('the prompt says to show the human the error of a refused move', async ({ world }) => {
  expectPromptToSay(world, 'If a move you tried is refused, show the human the exact error text.');
});

Then('the prompt excepts a move that a full limit refuses', async ({ world }) => {
  expectPromptToSay(world, 'The exception is a move that a full limit refuses: the task waits, and you move it when the limit has room.');
});
