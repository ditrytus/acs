import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { CheckQueue } from '../support/check-queue.ts';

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

async function pushEnds(queue: CheckQueue): Promise<number | null> {
  const push = queue.lastPush!;
  await expect.poll(() => push.child.exitCode, { ...within, message: 'the push ends' }).not.toBeNull();
  return push.ended;
}

Given('a commit in the worktree {string} that the linter refuses', async ({ checkQueue }, name: string) => {
  await checkQueue.commit(name, 'finding', 'main.go:3:2: declared and not used: x (typecheck)\n');
});

Given('a commit in the worktree {string} with a file that is not formatted', async ({ checkQueue }, name: string) => {
  await checkQueue.commit(name, 'unformatted', 'internal/board/ragged.go\n');
});

Given('a commit in the worktree {string} with a unit test that fails', async ({ checkQueue }, name: string) => {
  await checkQueue.commit(name, 'broken-test');
});

When('the developer pushes from the worktree {string}', async ({ checkQueue }, name: string) => {
  await checkQueue.push(name);
});

Then('the push ends while the check of {string} still runs', async ({ checkQueue }, name: string) => {
  expect(await pushEnds(checkQueue), checkQueue.lastPush!.output).toBe(0);
  expect(checkQueue.checks.get(name)!.child.exitCode).toBeNull();
});

Then('the push is accepted', async ({ checkQueue }) => {
  expect(await pushEnds(checkQueue), checkQueue.lastPush!.output).toBe(0);
});

Then("the push is refused and names the linter's finding", async ({ checkQueue }) => {
  expect(await pushEnds(checkQueue)).not.toBe(0);
  expect(checkQueue.lastPush!.output).toContain('declared and not used: x');
});

Then('the push is refused and names the file to format', async ({ checkQueue }) => {
  expect(await pushEnds(checkQueue)).not.toBe(0);
  expect(checkQueue.lastPush!.output).toContain('internal/board/ragged.go');
});

Then('a check of the worktree {string} is refused', async ({ checkQueue }, name: string) => {
  await checkQueue.release(name);
  const check = await checkQueue.start(name);
  expect(await check.ended, check.output).not.toBe(0);
});

Given("the queue's program is built", async ({ checkQueue }) => {
  await checkQueue.buildProgram('asking');
  await checkQueue.show('asking');
  expect(await checkQueue.builds()).toEqual([]);
});

When('a file of the wait-file package changes', async ({ checkQueue }) => {
  await checkQueue.change('asking', 'internal/checkwait/checkwait.go');
});

Then("the queue's program was built again", async ({ checkQueue }) => {
  expect(await checkQueue.builds()).toEqual(['asking']);
});
