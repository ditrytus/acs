import { access, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// The marker is the file that the passing action leaves in the project root.
const marker = 'action-ran';

// sendBackWith gives the send-back of the delivery workflow the action
// "notify", which runs script, and the validators of validate.
async function sendBackWith(world: World, script: string, validate = ''): Promise<void> {
  const dir = join(world.project.dir, 'actions');
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, 'notify.sh'), script);
  await world.project.replaceInProfile(
    'send-back:  {from: review, to: in-development, restrict: human}',
    `send-back:  {from: review, to: in-development, restrict: human, ${validate}actions: [notify]}`,
  );
  await world.project.replaceInProfile('\nworkflows:\n', '\nactions:\n  notify: {run: actions/notify.sh}\nworkflows:\n');
}

Given('a workflow whose move "send-back" has a check that fails and an action', async ({ world }) => {
  await sendBackWith(world, `touch "$ACS_BOARD/${marker}"\n`, 'validate: [{check: checks/fail.sh}], ');
});

Given('a workflow whose move "send-back" has an action that fails', async ({ world }) => {
  await sendBackWith(world, 'echo "the action says no"\nexit 1\n');
});

Given('a task {string} in new that is blocked by a task that is not done', async ({ world }, title: string) => {
  const blocker = await world.project.createTask('Blocker');
  const id = await world.project.createTask(title, { blockedBy: [blocker] });
  await world.project.moveToStatus(id, 'new');
  world.remember(title, id);
});

When('the human forces {string} to development', async ({ world }, title: string) => {
  outcomes.set(world, await outcomeOf(world.project.acs('move', world.tasks.get(title)!, 'in-development', '--force')));
});

Then('{string} is in development, moved by the human with force', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect((await world.project.show(id)).status).toBe('in-development');
  const moves = (await world.project.summaries(id)).filter((line) => line.includes('→ in-development'));
  expect(moves.at(-1)).toMatch(/ human moved .*\(forced\)/);
});

Then('{string} is in development', async ({ world }, title: string) => {
  expect(outcomes.get(world)!.code).toBe(0);
  expect((await world.project.show(world.tasks.get(title)!)).status).toBe('in-development');
});

Then('{string} is in review', async ({ world }, title: string) => {
  expect((await world.project.show(world.tasks.get(title)!)).status).toBe('review');
});

Then('the action of "send-back" ran', async ({ world }) => {
  await access(join(world.project.dir, marker));
  expect(await world.project.summaries(world.current)).toContainEqual(expect.stringContaining('`notify` passed'));
});

Then('the check of "send-back" did not run', async ({ world }) => {
  expect(await world.project.summaries(world.current)).not.toContainEqual(expect.stringContaining('checks/fail.sh'));
});

Then('the move is refused with the failure of the action', async ({ world }) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('action "notify" failed');
  expect(outcome.stderr).toContain('the action says no');
  expect(await world.project.summaries(world.current)).toContainEqual(expect.stringContaining('`notify` failed'));
});
