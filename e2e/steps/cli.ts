import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, statusOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

When('the human creates a task {string}', async ({ world }, title: string) => {
  world.remember(title, await world.project.createTask(title));
});

When('the human creates a task {string} of type {word}', async ({ world }, title: string, type: string) => {
  world.remember(title, await world.project.createTask(title, { type }));
});

When('the human creates a task {string} in {word}', async ({ world }, title: string, status: string) => {
  await createTaskIn(world, title, status);
});

When('the human moves {string} to {word}', async ({ world }, title: string, word: string) => {
  world.current = world.tasks.get(title)!;
  await world.project.acs('move', world.current, statusOf(word));
});

When('the human releases the task to new with the CLI', async ({ world }) => {
  await world.project.acs('move', world.current, 'new');
});

When('the developer asks/asked {string} on the task', async ({ world }, question: string) => {
  await world.project.acsAs('developer', world.current, 'ask', world.current, question);
});

Then('acs list shows {string} in {word}', async ({ world }, title: string, status: string) => {
  const { stdout } = await world.project.acs('list', '-o', 'json');
  const tasks: { id: string; status: string }[] = JSON.parse(stdout);
  expect(tasks.find((task) => task.id === world.tasks.get(title))?.status).toBe(status);
});

Then('acs show says the task is in {word}', async ({ world }, status: string) => {
  await expect.poll(async () => (await world.project.show(world.current)).status).toBe(status);
});

When('the human moves the task to {word}', async ({ world }, status: string) => {
  world.noted.set('outcome', JSON.stringify(await world.project.acsOutcome('move', world.current, status)));
});

Then('the move is refused', async ({ world }) => {
  expect(JSON.parse(world.noted.get('outcome')!).code).not.toBe(0);
});

Then('the refusal says to answer first with acs answer and names {word} as where the task returns', async ({ world }, status: string) => {
  const { stderr } = JSON.parse(world.noted.get('outcome')!);
  expect(stderr).toContain('waiting on a decision');
  expect(stderr).toContain(`answer it first with acs answer ${world.current}`);
  expect(stderr).toContain(`returns the task to ${status}`);
});

Then('the refusal does not list possible transitions', async ({ world }) => {
  expect(JSON.parse(world.noted.get('outcome')!).stderr).not.toContain('possible:');
});

Then('acs show for the human says to answer first in place of the transitions', async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current);
  const section = stdout.slice(stdout.indexOf('transitions for human:'));
  expect(section).toContain(`answer it first with acs answer ${world.current}`);
  expect(section).not.toContain('->');
});

Given('a task {string} whose first question was answered and that asks a second question', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.acsAs('developer', id, 'ask', id, 'Which colour?');
  await world.project.acs('answer', id, 'green');
  await world.project.acsAs('developer', id, 'ask', id, 'Which size?');
  world.remember(title, id);
});

When('the human answers {string} naming the first question', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  const first = (await world.project.history(id)).find((event) => event.type.endsWith('task.asked'))!;
  world.noted.set('outcome', JSON.stringify(await world.project.acsOutcome('answer', id, '--question', first.sequence, 'blue')));
});

Then('the command is refused and says that the question was already answered', async ({ world }) => {
  const { code, stderr } = JSON.parse(world.noted.get('outcome')!);
  expect(code).not.toBe(0);
  expect(stderr).toContain('that question was already answered; the task now asks another');
});

When('the human adds a note {string} to {string}', async ({ world }, text: string, title: string) => {
  await world.project.acs('note', world.tasks.get(title)!, text);
});

Then('the board file names {string} with its note {string}', async ({ world }, title: string, text: string) => {
  const board = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  const row = board.split('\n').find((line) => line.startsWith(`| ${world.tasks.get(title)} |`));
  expect(row).toContain(title);
  expect(row).toContain(text);
});

// summariesOf are the history lines of the task that "the task" names.
const summariesOf = (world: World) => world.project.summaries(world.current);

async function expectSummary(world: World, pattern: RegExp): Promise<void> {
  await expect
    .poll(async () => (await summariesOf(world)).filter((line) => pattern.test(line)).length, { timeout: 5000 })
    .toBeGreaterThan(0);
}

// expectStatus waits for the board to say the task is in status: a write
// from the page lands a moment after its click.
async function expectStatus(world: World, status: string): Promise<void> {
  await expect.poll(async () => (await world.project.show(world.current)).status, { timeout: 5000 }).toBe(status);
}

const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

async function expectMovedWithNote(world: World, status: string, note: string): Promise<void> {
  await expectSummary(world, new RegExp(`human moved \\*\\*${world.current}\\*\\* \\S+ → ${status} .*: ${escaped(note)}$`));
  await expectStatus(world, status);
}

Then('acs show says the task is in {word} with the note {string}', async ({ world }, status: string, note: string) => {
  await expectMovedWithNote(world, status, note);
});

Then('acs show says the task is in {word}, moved by human with force', async ({ world }, status: string) => {
  await expectSummary(world, new RegExp(`human moved \\*\\*${world.current}\\*\\* \\S+ → ${status} .*\\(forced\\)`));
  await expectStatus(world, status);
});

Then('{string} still waits for its answer', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect((await world.project.show(id)).status).toBe('awaiting-decision');
  const types = (await world.project.history(id)).map((event) => event.type);
  const sinceAsk = types.slice(types.findLastIndex((type) => type.endsWith('task.asked')));
  expect(sinceAsk.filter((type) => type.endsWith('task.answered'))).toHaveLength(0);
});
