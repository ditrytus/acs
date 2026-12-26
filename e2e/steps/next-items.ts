import { expect } from '@playwright/test';
import { Given, Then, When, developing, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { addArchitect } from './assumptions.ts';
import { writeProse } from './check.ts';
import { noteItem } from './items.ts';
import { confirmingPointers, sentPointers } from './pointers.ts';

const foundType = `items:
  found:
    description: Work that the opener found outside this task.
    args:
      text: {kind: text, required: true, help: "What, where, and why it is outside the task."}
    open:
      command: found
      restrict: any
      when: You see work that your task does not need. Record it and go on.
    response: choice
    show: {card: true}
    outcomes:
      not-at-all: {restrict: human}
      in-scope:
        restrict: human
        route:
          - {to: opener}
          - {to: architect, say: "Edit the task's body for this."}
      new-task:
        restrict: human
        route: [{to: architect, say: "Shape a task for this and release it."}]
      withdraw: {command: withdraw, restrict: [opener, human], note: required, when: "It is a duplicate, or it is done.", done: withdrawn}
`;

const pickType = `items:
  pick:
    description: A choice that the opener offers.
    args:
      text: {kind: text, required: true, help: "What to choose."}
      colors: {kind: options, required: true, help: "The colors, with a comma between them."}
    open: {restrict: any}
    response: choice
    show: {card: true}
    outcomes:
      picked: {restrict: human}
      withdraw: {restrict: [opener, human], note: required, done: withdrawn}
`;

const foundText = 'the script has no test';

// declareFound adds the architect and the type found to the profile, once.
async function declareFound(world: World): Promise<void> {
  if (world.noted.has('found type')) return;
  world.noted.set('found type', 'added');
  await addArchitect(world);
  await world.project.addToProfile(foundType);
}

async function openFound(world: World, title: string, text: string): Promise<void> {
  await declareFound(world);
  const id = idOf(world, title);
  await world.project.acsAs('developer', id, 'found', id, text);
  await noteItem(world, id);
}

Given('a task {string} in development with an open found item {string}', async ({ world }, title: string, text: string) => {
  await declareFound(world);
  await developing(world, title);
  await openFound(world, title, text);
});

Given('a task {string} in development with an open found item and an open assumption, both by the developer', async ({ world }, title: string) => {
  await declareFound(world);
  const id = await developing(world, title);
  await openFound(world, title, foundText);
  world.noted.set('found', world.noted.get('item')!);
  await world.project.acsAs('developer', id, 'assume', id, 'the default port is kept');
  await noteItem(world, id);
  world.noted.set('assumption', world.noted.get('item')!);
});

for (const what of ['found item', 'assumption']) {
  When(`the developer withdraws the ${what}`, async ({ world }) => {
    const item = world.noted.get(what === 'assumption' ? 'assumption' : 'found')!;
    const { stdout } = await world.project.acsAs('developer', world.current, 'withdraw', world.current, item, 'it is done');
    expect(stdout).toContain(`${what === 'assumption' ? 'assumption' : 'found'} #${item} withdrawn by developer`);
  });
}

Then('the task has no open item', async ({ world }) => {
  expect((await world.project.acs('item', 'list', world.current)).stdout).toBe('');
});

Given('an architect session that is alive, with the type "found"', async ({ world }) => {
  await declareFound(world);
  await writeProse(world, 'agents/architect.md', 'You are the architect.');
  await world.project.acs('start', 'architect');
  await world.project.recordSessionStart('architect', '', world.project.runProcess());
});

Given('the developer recorded found work {string} on {string}', async ({ world }, text: string, title: string) => {
  await openFound(world, title, text);
});

Then('the card of the found item has the buttons {string}, {string} and {string}', async ({ world }, a: string, b: string, c: string) => {
  await world.nextCards.expectButtons('found', [a, b, c]);
});

When('the human presses {string} on the card of the found item', async ({ world }, button: string) => {
  await confirmingPointers(world, async () => {
    await world.nextCards.press('found', button);
    await world.nextCards.expectCards('found', 0);
  });
});

When('the human chooses {string} for that item', async ({ world }, outcome: string) => {
  await confirmingPointers(world, () => world.project.acs('item', 'close', world.current, world.noted.get('item')!, outcome));
});

Then('the detail has no card for the found item', async ({ world }) => {
  await world.nextCards.expectCards('found', 0);
});

const pointersTo = async (world: World, agent: string) =>
  (await sentPointers(world)).filter((p) => p.agent === agent && p.text.includes(`#${world.noted.get('item')} `)).map((p) => p.text);

Then("the architect's session is sent a pointer that says {string}", async ({ world }, say: string) => {
  await expect.poll(() => pointersTo(world, 'architect')).toContainEqual(expect.stringContaining(say));
});

Then("the developer's session is sent a pointer", async ({ world }) => {
  await expect.poll(() => pointersTo(world, 'developer')).not.toEqual([]);
});

Then("the coordinator's session is sent no pointer", async ({ world }) => {
  expect(await pointersTo(world, 'coordinator')).toEqual([]);
});

Given('a fixture profile with an item type whose options the opener gives', async ({ world }) => {
  await world.project.addToProfile(pickType);
});

Given('a task {string} in development with an open item of that type with the options {string} and {string}', async ({ world }, title: string, first: string, second: string) => {
  const id = await developing(world, title);
  await world.project.acsAs('developer', id, 'item', 'open', id, 'pick', 'which color', '--arg', `colors=${first},${second}`);
});

Then('the card of the item has the buttons {string} and {string}', async ({ world }, first: string, second: string) => {
  await world.nextCards.expectButtons('pick', [first, second]);
});
