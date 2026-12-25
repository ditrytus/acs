import { expect } from '@playwright/test';
import { Given, Then, When } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { addArchitect } from './assumptions.ts';
import { checkOutcome, writeProse } from './check.ts';
import { liveSession, startTask } from './cmux.ts';
import { noteItem } from './items.ts';
import { confirmingPointers, sentPointers } from './pointers.ts';

const say = 'The human rejected this default. Read the note.';

const id = (world: World, title: string) => world.tasks.get(title)!;

async function assume(world: World, title: string): Promise<void> {
  await world.project.acsAs('developer', id(world, title), 'assume', id(world, title), 'the default port is kept');
  await noteItem(world, id(world, title));
}

Given('a coordinator session that is alive', async ({ world }) => {
  await world.project.acs('start', 'coordinator');
  await world.project.recordSessionStart('coordinator', '', world.project.runProcess());
});

Given('the developer recorded an assumption on {string}', async ({ world }, title: string) => {
  await assume(world, title);
});

Given('a task {string} in human-review with an assumption by a developer whose session is closed', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await addArchitect(world);
  await writeProse(world, 'agents/architect.md', 'You are the architect.');
  await world.project.addHumanReviewStatus();
  await world.project.replaceInProfile('present:    {from: in-development, to: human-review, restrict: human}', 'present:    {from: in-development, to: human-review, restrict: human, actions: [agents.close]}');
  await world.project.acs('start', 'architect');
  await world.project.recordSessionStart('architect', '', world.project.runProcess());
  await startTask(world, title, [], 'feature');
  await liveSession(world, 'developer');
  await assume(world, title);
  await world.project.acs('move', id(world, title), 'human-review');
});

When('the human rejects that assumption with the note {string}', async ({ world }, note: string) => {
  await confirmingPointers(world, () => world.project.acs('reject', world.current, world.noted.get('item')!, note));
});

Then("the developer's session is sent a pointer that names {string}, the item and the outcome", async ({ world }, title: string) => {
  const pointers = await sentPointers(world);
  expect(pointers).toContainEqual({
    agent: 'developer',
    text: `${id(world, title)}: assumption #${world.noted.get('item')} rejected: ${say} Read acs show ${id(world, title)}`,
  });
});

Then("the coordinator's session is sent nothing", async ({ world }) => {
  expect((await sentPointers(world)).filter((p) => p.agent !== 'developer')).toEqual([]);
});

for (const [agent, name] of [
  ['architect', "the architect's session is sent the pointer"],
  ['developer', "the developer's session is sent the pointer"],
]) {
  Then(name, async ({ world }) => {
    const item = world.noted.get('item')!;
    const mine = (await sentPointers(world)).filter((p) => p.agent === agent && p.text.includes(`#${item} rejected`));
    expect(mine.length).toBeGreaterThan(0);
    const delivered = (await world.project.events()).filter((e) => e.type.endsWith('.item.delivered'));
    expect(delivered.at(-1)!.data).toMatchObject({ item: Number(item), role: agent, result: 'delivered' });
  });
}

Then('acs show of {string} lists the pointer as not delivered', async ({ world }, title: string) => {
  const shown = (await world.project.acs('show', id(world, title))).stdout;
  expect(shown).toContain(`not delivered: assumption #${world.noted.get('item')} rejected`);
});

Then('acs show of {string} lists nothing as not delivered', async ({ world }, title: string) => {
  expect((await world.project.acs('show', id(world, title))).stdout).not.toContain('not delivered:');
});

Given('a fixture profile with an outcome that routes to the role {string}, which the profile does not have', async ({ world }, role: string) => {
  await world.project.addToProfile(`items:
  assumption:
    outcomes:
      reject:
        route: [{to: ${role}}]
`);
});

Then('the check fails and names the outcome and the role', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain('items.assumption.outcomes.reject.route');
  expect(outcome.stdout + outcome.stderr).toContain('"auditor"');
});

Given('a fixture profile with an outcome whose say has two lines', async ({ world }) => {
  await world.project.addToProfile(`items:
  assumption:
    outcomes:
      reject:
        route:
          - to: opener
            say: |-
              The human rejected this default.
              Read the note.
`);
});

Then('the check fails and names the outcome and the say', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain('items.assumption.outcomes.reject.route: say');
});
