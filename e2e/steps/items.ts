import { expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { createTaskIn, Given, Then, When } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf } from '../support/project.ts';
import { addArchitect, firstText } from './assumptions.ts';
import { checkOutcome } from './check.ts';
import { commandHelp } from './text.ts';
import { appendEvents, created } from './log.ts';

const openText = 'the old default holds';
const ackedText = 'the old default was fine';
const logBefore = new WeakMap<World, string>();
const needs = new WeakMap<World, string>();

const remarkType = (type = 'remark', outcome = 'seen') => `items:
  ${type}:
    description: A remark on the task.
    args:
      text: {kind: text, required: true, help: "What you noticed."}
    open: {restrict: any}
    response: none
    show: {card: true}
    outcomes:
      ${outcome}: {restrict: human}
`;

// heldType is a type of items with a hold. It has the outcome of remarkType,
// and a withdrawal.
const heldType = (type: string, holds: string, open = '{restrict: any}') => `items:
  ${type}:
    description: A thing that holds the task.
    args:
      text: {kind: text, required: true, help: "What holds it."}
    open: ${open}
    holds: [${holds}]
    show: {card: true}
    outcomes:
      seen: {restrict: human}
      withdraw: {restrict: [opener, human], note: required, done: withdrawn}
`;

// The types of items of the scenarios, by name.
const itemTypes: Record<string, string> = {
  stop: heldType('stop', '{leave: current}'),
  gate: heldType('gate', '{enter: {category: active}}'),
  memo: heldType('memo', '{leave: current}', '{restrict: any, hold: opener}'),
};

// declareType adds the type of items name to the profile, unless the profile
// has it.
async function declareType(world: World, name: string): Promise<void> {
  const profile = await readFile(join(world.project.dir, 'profile.yaml'), 'utf8');
  if (profile.includes(`\n  ${name}:\n    description:`)) return;
  await world.project.addToProfile(itemTypes[name] ?? remarkType(name));
}

const id = (world: World, title: string) => world.tasks.get(title)!;

async function needsYou(world: World): Promise<string> {
  await world.project.acs('render');
  const board = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  const start = board.indexOf('## Needs you');
  const end = board.indexOf('\n## ', start + 1);
  return start < 0 ? '' : board.slice(start, end < 0 ? undefined : end);
}

// noteItem notes the sequence of the item that the latest open made.
async function noteItem(world: World, task: string): Promise<void> {
  const opened = (await world.project.history(task)).filter((e) => e.type.endsWith('item.opened'));
  world.noted.set('item', opened.at(-1)!.sequence);
}

When('the architect records an assumption on {string}', async ({ world }, title: string) => {
  await addArchitect(world);
  await world.project.acsAs('architect', id(world, title), 'assume', id(world, title), firstText);
});

Then('the log has an item opened on {string} of the type {string}', async ({ world }, title: string, type: string) => {
  const events = (await world.project.boardLog()).trimEnd().split('\n').map((line) => JSON.parse(line));
  const opened = events.filter((e) => e.type.endsWith('.item.opened') && e.subject === id(world, title));
  expect(opened.map((e) => e.data.type)).toEqual([type]);
  expect(events.filter((e) => e.type.includes('task.assum'))).toEqual([]);
});

Then('the task shows the assumption as open', async ({ world }) => {
  const shown = (await world.project.acs('show', world.current, '--history-full')).stdout;
  expect(shown.split('\n').find((line) => line.includes(firstText))).toContain('(open)');
});

async function oldAssumptions(world: World, ...texts: string[]): Promise<void> {
  const lines = await appendEvents(world, [
    created('E-1', 'First'),
    ...texts.map((text) => ({ type: 'task.assumed', subject: 'E-1', actor: 'developer', data: { text } })),
  ]);
  world.remember('First', 'E-1');
  world.noted.set('old', String(Number(JSON.parse(lines[1]).sequence)));
  world.noted.set('second', String(Number(JSON.parse(lines.at(-1)!).sequence)));
}

Given('a board whose log holds an open assumption and an acknowledged assumption in the old format', async ({ world }) => {
  await world.project.addToProfile('legacy:\n  assumption: assumption\n');
  await oldAssumptions(world, openText, ackedText);
  await appendEvents(world, [{ type: 'task.assumption-acked', subject: 'E-1', actor: 'human', data: { sequences: [Number(world.noted.get('second'))] } }]);
  logBefore.set(world, await world.project.boardLog());
});

When('the human lists what needs them', async ({ world }) => {
  await world.project.acs('show', 'E-1');
  needs.set(world, await needsYou(world));
});

Then('Needs you lists the open assumption and not the acknowledged one', async ({ world }) => {
  expect(needs.get(world)).toContain(`### Assumptions`);
  expect(needs.get(world)).toContain(`**E-1** ${openText} — assumed by developer — \`acs ack E-1 ${world.noted.get('old')}\``);
  expect(needs.get(world)).not.toContain(ackedText);
});

Then('the log file is not changed', async ({ world }) => {
  expect(await world.project.boardLog()).toBe(logBefore.get(world));
});

Given('a fixture profile with an item type {string} that any actor opens and the human closes with {string}', async ({ world }, type: string, outcome: string) => {
  await world.project.addToProfile(remarkType(type, outcome));
});

When('the developer opens an item of the type {string} on {string} with the text {string}', async ({ world }, type: string, title: string, text: string) => {
  await world.project.acsAs('developer', id(world, title), 'item', 'open', id(world, title), type, text);
  await noteItem(world, id(world, title));
});

Then('Needs you lists {string} with {string}', async ({ world }, title: string, text: string) => {
  expect(await needsYou(world)).toContain(`**${id(world, title)}** ${text}`);
});

When('the human closes that item with the outcome {string}', async ({ world }, outcome: string) => {
  await world.project.acs('item', 'close', world.current, world.noted.get('item')!, outcome);
});

Given('a board whose log holds an assumption in the old format', async ({ world }) => {
  await oldAssumptions(world, openText);
});

Given('a profile that names no type for old assumptions', async ({ world }) => {
  expect(await readFile(join(world.project.dir, 'profile.yaml'), 'utf8')).not.toContain('legacy:');
});

Then('the check fails and names the old assumptions', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain('old assumption events');
  expect(outcome.stdout + outcome.stderr).toContain('legacy:');
});

Given('a task {string} in {word} with an open item of the type {string}', async ({ world }, title: string, status: string, type: string) => {
  await declareType(world, type);
  await createTaskIn(world, title, status);
  await world.project.acsAs('developer', world.current, 'item', 'open', world.current, type, 'the port is fixed');
  await noteItem(world, world.current);
});

Given('a task {string} in rollout with an open assumption', async ({ world }, title: string) => {
  const task = await world.project.createTask(title, { type: 'ops' });
  world.remember(title, task);
  await world.project.acsAs('coordinator', task, 'move', task, 'rollout');
  await world.project.acs('assume', task, firstText);
  await noteItem(world, task);
});

Then('{string} is done', async ({ world }, title: string) => {
  expect((await world.project.show(id(world, title))).status).toBe('done');
});

Then('the item is open', async ({ world }) => {
  const listed = (await world.project.acs('item', 'list', world.current)).stdout;
  expect(listed).toContain(`#${world.noted.get('item')}`);
});

Then('the human can reject the assumption', async ({ world }) => {
  await world.project.acs('reject', world.current, world.noted.get('item')!, 'it is not');
  const shown = (await world.project.acs('show', world.current, '--history-full')).stdout;
  expect(shown.split('\n').find((line) => line.includes(firstText))).toContain('(rejected)');
  expect(await needsYou(world)).not.toContain(firstText);
});

Given('the profile no longer declares {string}', async ({ world }, type: string) => {
  await world.project.replaceInProfile(remarkType(type), '');
});

Then('the output names {string} and the item', async ({ world }, title: string) => {
  const outcome = checkOutcome(world);
  expect(outcome.stdout + outcome.stderr).toContain(`${id(world, title)} #${world.noted.get('item')}`);
});

Then('the developer cannot close the item', async ({ world }) => {
  const outcome = await outcomeOf(world.project.acsAs('developer', world.current, 'item', 'close', world.current, world.noted.get('item')!, 'seen'));
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('only a human');
});

Then('the human can close the item', async ({ world }) => {
  await world.project.acs('item', 'close', world.current, world.noted.get('item')!, 'seen');
  expect((await world.project.acs('item', 'list', world.current)).stdout).not.toContain(`#${world.noted.get('item')}`);
});

Given('a fixture profile with an item type {string} that holds the task in its current status', async ({ world }, type: string) => {
  await declareType(world, type);
});

Given('a fixture profile with an item type {string} that holds the entry into the active statuses', async ({ world }, type: string) => {
  await declareType(world, type);
});

Given('a fixture profile with an item type {string} whose opener chooses the hold', async ({ world }, type: string) => {
  await declareType(world, type);
});

Given("the profile's drop ignores holds", async ({ world }) => {
  await world.project.replaceInProfile(
    'drop-dev:   {from: in-development, to: dropped, restrict: human}',
    'drop-dev:   {from: in-development, to: dropped, restrict: human, ignores_holds: true}',
  );
});

Given('an open item of the type {string} on {string}', async ({ world }, type: string, title: string) => {
  await declareType(world, type);
  await world.project.acs('item', 'open', id(world, title), type, 'the port is fixed');
  await noteItem(world, id(world, title));
});

When('the human moves {string} to {word} with force', async ({ world }, title: string, status: string) => {
  await world.project.acs('move', id(world, title), status, '--force');
});

When('the human drops {string}', async ({ world }, title: string) => {
  await world.project.acs('move', id(world, title), 'dropped');
});

Then('{string} is dropped', async ({ world }, title: string) => {
  expect((await world.project.show(id(world, title))).status).toBe('dropped');
});

Then('the item is closed as withdrawn', async ({ world }) => {
  const item = world.noted.get('item')!;
  expect((await world.project.acs('item', 'list', world.current)).stdout).not.toContain(`#${item}`);
  const shown = (await world.project.acs('show', world.current, '--history-full')).stdout;
  expect(shown.split('\n').find((line) => line.includes('the port is fixed'))).toContain('(withdrawn)');
});

Then('the move is refused and names the item', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain(`#${world.noted.get('item')}`);
});

When('the developer opens an item of the type {string} on {string} without the hold', async ({ world }, type: string, title: string) => {
  await world.project.acsAs('developer', id(world, title), 'item', 'open', id(world, title), type, 'the port is fixed');
  await noteItem(world, id(world, title));
});

When('the developer opens an item of the type {string} on {string} with the hold', async ({ world }, type: string, title: string) => {
  await world.project.acsAs('developer', id(world, title), 'item', 'open', id(world, title), type, '--hold', 'the port is fixed');
  await noteItem(world, id(world, title));
});

Then('the developer can hand the task over', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'move', world.current, 'review');
});

When('the developer shows {string}', async ({ world }, title: string) => {
  world.noted.set('shown', (await world.project.acsAs('developer', id(world, title), 'show', id(world, title))).stdout);
});

Then('acs show says under the hand-over that the item holds it', async ({ world }) => {
  const shown = world.noted.get('shown')!;
  const handOver = shown.slice(shown.indexOf('  hand-over:'), shown.indexOf('  block:'));
  expect(handOver).toContain(`#${world.noted.get('item')}`);
});

Given('a fixture profile whose assumption is acknowledged with the command {string}', async ({ world }, command: string) => {
  await world.project.addToProfile(`items:\n  assumption:\n    outcomes:\n      acknowledge: {command: ${command}}\n`);
});

When('the human runs the command {string} on {string}', async ({ world }, command: string, title: string) => {
  await world.project.acs(command, id(world, title));
});

Then('{string} is not a command', async ({ world }, command: string) => {
  const outcome = await world.project.acsOutcome(command, world.current);
  expect(outcome.code).toBe(2);
  expect(outcome.stderr).toContain(`the command "${command}" is not known`);
});

Given('a fixture profile with an item type whose command is {string}', async ({ world }, command: string) => {
  await world.project.addToProfile(remarkType().replace('open: {restrict: any}', `open: {restrict: any, command: ${command}}`));
});

Then('the check fails and names the type and the command {string}', async ({ world }, command: string) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain(`items.remark.open.command: "${command}" is a command of the engine`);
});

Then('the list names {string}, {string}, {string} and {string} as commands of the profile', async ({ world }, first: string, second: string, third: string, fourth: string) => {
  const [engine, profile] = commandHelp.get(world)!.split('Commands of the profile:');
  for (const name of [first, second, third, fourth]) {
    expect(profile).toContain(`acs ${name} ID`);
    expect(engine).not.toContain(`acs ${name} ID`);
  }
});
