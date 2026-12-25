import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import type { CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

export const firstText = 'the port is free';
const secondText = 'the schema is unchanged';

// addArchitect adds the architect, which the e2e profile does not have.
export async function addArchitect(world: World): Promise<void> {
  await world.project.replaceInProfile('agents:\n', 'agents:\n  architect:   {model: sonnet, scope: project}\n');
}

// assumeAsArchitect adds the architect and records one assumption of its own
// for each text.
async function assumeAsArchitect(world: World, title: string, ...texts: string[]): Promise<string[]> {
  await addArchitect(world);
  const id = await world.project.createTask(title);
  world.remember(title, id);
  for (const text of texts) await world.project.acsAs('architect', id, 'assume', id, text);
  const sequences = (await world.project.history(id))
    .filter((event) => event.type.endsWith('item.opened'))
    .map((event) => event.sequence);
  world.noted.set('assumption', sequences[0]);
  return sequences;
}

Given('a task {string} in draft with an assumption by the architect', async ({ world }, title: string) => {
  await assumeAsArchitect(world, title, firstText);
});

Given('a task {string} in draft with an assumption by the architect that the human acknowledged', async ({ world }, title: string) => {
  await assumeAsArchitect(world, title, firstText);
  await world.project.acs('ack', world.current);
});

Given('a task {string} in draft with two assumptions by the architect, the first withdrawn', async ({ world }, title: string) => {
  const [first, second] = await assumeAsArchitect(world, title, firstText, secondText);
  await world.project.acsAs('architect', world.current, 'withdraw', world.current, first, 'out of date');
  world.noted.set('second', second);
});

const withdrawal = (world: World, ...note: string[]) => ['withdraw', world.current, world.noted.get('assumption')!, ...note];

When('the architect withdraws that assumption with the note {string}', async ({ world }, note: string) => {
  outcomes.set(world, await world.project.acsAsOutcome('architect', world.current, ...withdrawal(world, note)));
});

When('the developer withdraws that assumption with the note {string}', async ({ world }, note: string) => {
  outcomes.set(world, await world.project.acsAsOutcome('developer', world.current, ...withdrawal(world, note)));
});

When('the human withdraws that assumption with the note {string}', async ({ world }, note: string) => {
  outcomes.set(world, await world.project.acsOutcome(...withdrawal(world, note)));
});

When('the architect withdraws that assumption with no note', async ({ world }) => {
  outcomes.set(world, await world.project.acsAsOutcome('architect', world.current, ...withdrawal(world)));
});

When("the human acknowledges the task's assumptions", async ({ world }) => {
  outcomes.set(world, await world.project.acsOutcome('ack', world.current));
});

const shown = async (world: World) => (await world.project.acs('show', world.current, '--history-full')).stdout;

// assumptionLine is the history line of `acs show` that records the
// assumption with the given text.
const assumptionLine = async (world: World, text: string) =>
  (await shown(world)).split('\n').find((line) => line.includes('opened assumption on') && line.includes(text))!;

Then('the task shows the assumption as withdrawn, with {string}', async ({ world }, reason: string) => {
  expect(outcomes.get(world)!.stderr).toBe('');
  expect(await assumptionLine(world, firstText)).toContain('(withdrawn)');
  expect(await shown(world)).toMatch(new RegExp(`\\(withdrawn\\)\\n +withdrawn by \\w+: ${reason}`));
});

Then('the task has no open assumption', async ({ world }) => {
  expect(await shown(world)).not.toContain('(open)');
  const boardFile = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  expect(boardFile).not.toContain(`acs ack ${world.current}`);
});

const expectRefusal = (world: World, text: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain(text);
};

Then('the command is refused and names the architect', async ({ world }) => {
  expectRefusal(world, 'only an architect session');
});

Then('the command is refused and says that the assumption was acknowledged', async ({ world }) => {
  expectRefusal(world, 'it was acknowledged');
});

Then('the command is refused and asks for the reason', async ({ world }) => {
  expectRefusal(world, 'acs withdraw ID SEQ [--file F] NOTE');
  outcomes.set(world, await world.project.acsAsOutcome('architect', world.current, ...withdrawal(world, ' ')));
  expectRefusal(world, 'the outcome "withdraw" needs a note that says why');
});

Then('the assumption is still open', async ({ world }) => {
  expect(await assumptionLine(world, firstText)).toContain('(open)');
});

Then('the second is acknowledged and the first is still withdrawn', async ({ world }) => {
  expect(outcomes.get(world)!.code).toBe(0);
  expect(await assumptionLine(world, firstText)).toContain('(withdrawn)');
  expect(await assumptionLine(world, secondText)).toContain('(acked)');
});
