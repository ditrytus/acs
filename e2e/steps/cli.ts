import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, statusOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { appendEvents, created } from './log.ts';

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

Then('the refusal names the open question {string}', async ({ world }, question: string) => {
  const { stderr } = JSON.parse(world.noted.get('outcome')!);
  expect(stderr).toMatch(new RegExp(`held by the open item question #\\d+: ${escaped(question)}`));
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
  const first = (await world.project.history(id)).find((event) => event.type.endsWith('item.opened'))!;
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
  const shown = await world.project.show(world.tasks.get(title)!);
  expect(shown.status).toBe('in-development');
  expect(shown.waits).toHaveLength(1);
});

async function waitsOf(world: World, id: string) {
  return (await world.project.show(id)).waits ?? [];
}

Then('acs show says that the task waits for an answer', async ({ world }) => {
  await expect.poll(() => waitsOf(world, world.current)).toHaveLength(1);
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toContain('waits for an answer');
});

Then('acs show says that the task does not wait', async ({ world }) => {
  await expect.poll(() => waitsOf(world, world.current)).toHaveLength(0);
});

Then('{string} does not wait', async ({ world }, title: string) => {
  expect(await waitsOf(world, world.tasks.get(title)!)).toHaveLength(0);
});

Then('acs list shows the task as waiting for an answer', async ({ world }) => {
  const { stdout } = await world.project.acs('list');
  const row = stdout.split('\n').find((line) => line.startsWith(world.current));
  expect(row).toContain('waits for an answer');
});

Given('a board whose log holds a question in the old format, asked from in-development and not answered', async ({ world }) => {
  await world.project.addToProfile('legacy:\n  question: question\n');
  await appendEvents(world, [
    created('E-1', 'Old'),
    { type: 'task.moved', subject: 'E-1', actor: 'human', data: { from: 'new', to: 'in-development', transition: 'start' } },
    {
      type: 'task.asked', subject: 'E-1', actor: 'developer',
      data: { kind: 'decision', from: 'in-development', to: 'awaiting-decision', question: 'Which colour?' },
    },
  ]);
  world.remember('Old', 'E-1');
  world.noted.set('log', await world.project.boardLog());
});

Then('the log file is not changed', async ({ world }) => {
  expect(await world.project.boardLog()).toBe(world.noted.get('log'));
});

When('the human drops the task', async ({ world }) => {
  await world.project.acs('move', world.current, 'dropped');
});

Then('the task is dropped', async ({ world }) => {
  expect((await world.project.show(world.current)).status).toBe('dropped');
});

Then('the question is closed as withdrawn', async ({ world }) => {
  const closed = (await world.project.events()).filter((e) => e.type.endsWith('.item.closed'));
  expect(closed.map((e) => e.data!.outcome)).toEqual(['withdraw']);
});

When('the developer withdraws the question with the note {string}', async ({ world }, note: string) => {
  const [item] = await waitsOf(world, world.current);
  await world.project.acsAs('developer', world.current, 'withdraw', world.current, String(item.item), note);
});
