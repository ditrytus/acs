import { chmod, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { developing, Given, When, Then } from '../support/fixtures.ts';
import type { CheckQueue } from '../support/check-queue.ts';
import type { World } from '../support/fixtures.ts';
import type { CliOutcome } from '../support/project.ts';

const within = { timeout: 20_000 };

async function says(queue: CheckQueue, name: string, text: string | RegExp): Promise<void> {
  await expect.poll(() => queue.checks.get(name)!.output, within).toMatch(text);
}

async function runsTests(queue: CheckQueue, name: string, timeout = within.timeout): Promise<void> {
  await expect.poll(() => queue.tests(), { timeout }).toContain(`${name} unit`);
}

Given('no check runs', async ({ checkQueue }) => {
  expect(await checkQueue.tests()).toEqual([]);
});

Given('a check runs in the worktree {string}', async ({ checkQueue }, name: string) => {
  await checkQueue.start(name);
  await runsTests(checkQueue, name);
});

Given('a check waits in the worktree {string}', async ({ checkQueue }, name: string) => {
  await checkQueue.start(name);
  await says(checkQueue, name, 'ahead');
});

When('a check starts in the worktree {string}', async ({ checkQueue }, name: string) => {
  await checkQueue.start(name);
});

When('the check of {string} ends', async ({ checkQueue }, name: string) => {
  await checkQueue.release(name);
  expect(await checkQueue.checks.get(name)!.ended).toBe(0);
});

When('the check of {string} is killed', async ({ checkQueue }, name: string) => {
  checkQueue.kill(name);
  await checkQueue.checks.get(name)!.ended;
});

When('a check with its unit tests and its scenarios runs in the worktree {string}', async ({ checkQueue }, name: string) => {
  await checkQueue.release(name);
  const check = await checkQueue.start(name);
  expect(await check.ended, check.output).toBe(0);
});

When('the developer asks for the queue', async ({ checkQueue }) => {
  checkQueue.answer = await checkQueue.show('asking');
});

Then(
  'the check of {string} says that {int} check is ahead, in the worktree {string}',
  async ({ checkQueue }, name: string, ahead: number, holder: string) => {
    await says(checkQueue, name, `${ahead} check ahead: ${join(checkQueue.root, holder)} (make check, running`);
  },
);

Then('the check of {string} runs no test while the check of {string} runs', async ({ checkQueue }, name: string, holder: string) => {
  // Several lines of the wait show that the waiter had its chances to start.
  await says(checkQueue, name, /(ahead[^]*){4}/);
  expect((await checkQueue.tests()).filter((line) => line.startsWith(`${name} `))).toEqual([]);
  expect(checkQueue.checks.get(holder)!.child.exitCode).toBeNull();
});

Then('the check of {string} says how long it waited, and runs', async ({ checkQueue }, name: string) => {
  await says(checkQueue, name, /make check runs now, after a wait of \d+/);
  await runsTests(checkQueue, name);
});

Then(
  'the check of {string} runs, and the check of {string} says that {int} check is ahead',
  async ({ checkQueue }, next: string, last: string, ahead: number) => {
    await runsTests(checkQueue, next);
    await says(checkQueue, last, `${ahead} check ahead: ${join(checkQueue.root, next)} (`);
    expect((await checkQueue.tests()).filter((line) => line.startsWith(`${last} `))).toEqual([]);
  },
);

Then('the queue holds {string} once, from its first tests to its last', async ({ checkQueue }, name: string) => {
  const stages = ['unit', 'scenarios', 'claude-code'];
  expect(await checkQueue.tests()).toEqual(stages.map((stage) => `${name} ${stage}`));
  const places: string[] = [];
  for (const stage of stages) {
    const seen = await checkQueue.seen(name, stage);
    expect(seen.match(/^(running|waiting) .*$/gm)).toEqual([expect.stringMatching(/^running \S+: make check in /)]);
    places.push(...seen.split('\n').filter((line) => line.startsWith('ticket-')));
  }
  expect(places).toHaveLength(stages.length);
  expect(new Set(places).size).toBe(1);
});

Then('the check of {string} runs within {int} seconds', async ({ checkQueue }, name: string, seconds: number) => {
  await runsTests(checkQueue, name, seconds * 1000);
});

Then('the answer names {string} as running and {string} as waiting', async ({ checkQueue }, running: string, waiting: string) => {
  const lines = checkQueue.answer.trim().split('\n');
  expect(lines).toHaveLength(2);
  expect(lines[0]).toMatch(new RegExp(`^running \\S+: make check in ${join(checkQueue.root, running)}$`));
  expect(lines[1]).toMatch(new RegExp(`^waiting \\S+: make check in ${join(checkQueue.root, waiting)}$`));
});

const moves = new WeakMap<World, CliOutcome>();

// waitingCheck makes the check of the human's accept the script, with a task
// in review for that move.
async function waitingCheck(world: World, script: string): Promise<void> {
  await developing(world, 'queued');
  await world.project.acs('move', world.current, 'review');
  const path = join(world.project.dir, 'checks', 'pass.sh');
  await writeFile(path, `#!/bin/sh\n${script}\n`);
  await chmod(path, 0o755);
}

Given('a check that waits for its turn longer than the time limit of a check', async ({ world }) => {
  await waitingCheck(world, 'echo 4 >"$ACS_CHECK_WAIT_FILE"\nsleep 4');
});

Given('a check that says it waited more than 2 hours for its turn', async ({ world }) => {
  await waitingCheck(world, 'echo 7201 >"$ACS_CHECK_WAIT_FILE"\nsleep 60');
});

When('the human makes the move that runs the check', async ({ world }) => {
  moves.set(world, await world.project.acsWithEnv({ ACS_FIXTURE_CHECK_LIMIT: '3s' }, 'move', world.current, 'done').then(
    (result) => ({ ...result, code: 0 }),
    (error) => error as CliOutcome,
  ));
});

Then('the move is made', async ({ world }) => {
  expect(moves.get(world)!.code, moves.get(world)!.stderr).toBe(0);
  expect((await world.project.show(world.current)).status).toBe('done');
});

Then('the move is refused because the check waited too long for its turn', async ({ world }) => {
  const outcome = moves.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('waited too long for its turn');
  expect(outcome.stderr).not.toContain('the time limit ended it');
  expect((await world.project.show(world.current)).status).toBe('review');
});
