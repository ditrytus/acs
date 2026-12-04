import { existsSync } from 'node:fs';
import { readdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { psTable } from '../support/processes.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { writeScript } from '../support/scripts.ts';
import { repoRoot } from '../support/paths.ts';
import { file } from './poll.ts';

// The delay between the request to stop and the kill, with a margin for a
// loaded machine.
const killDelay = 5_000;
const margin = 5_000;

// The longest time that a stopped command can take to end.
const ending = killDelay + 15_000;

interface Interrupted {
  leftAtEnd: string[];
  outcome: CliOutcome;
  endedBy: NodeJS.Signals | null;
  tookMs: number;
  lastSequence: number;
}

const interrupted = new WeakMap<World, Interrupted>();
const waits = new WeakMap<World, number>();

// groups are the process groups of the checks, scripts and probes that a
// scenario started. Each of them writes its own to a file.
async function groups(world: World): Promise<number[]> {
  const path = file(world, 'stoppable-groups');
  if (!existsSync(path)) return [];
  return (await readFile(path, 'utf8')).split('\n').filter((line) => line.trim() !== '').map(Number);
}

async function running(world: World): Promise<string[]> {
  const wanted = new Set(await groups(world));
  expect(wanted.size).toBeGreaterThan(0);
  const table = await psTable('pgid=,command=');
  return table.split('\n').filter((line) => wanted.has(Number(line.trim().split(/\s+/)[0])));
}

async function writeSlowScript(world: World, path: string, ignoresStop: boolean): Promise<void> {
  const ignore = ignoresStop ? "trap '' INT TERM HUP\n" : '';
  await writeScript(world.project.dir, path, `#!/bin/sh\n${ignore}ps -o pgid= -p $$ >>"$ACS_BOARD/stoppable-groups"\nsleep 60\n`);
}

async function developmentTask(world: World, title: string): Promise<void> {
  await createTaskIn(world, title, 'in-development');
}

async function slowCheck(world: World, title: string, ignoresStop: boolean): Promise<void> {
  await writeSlowScript(world, 'checks/slow.sh', ignoresStop);
  await world.project.validateHandOver('{check: checks/slow.sh}');
  await developmentTask(world, title);
}

Given('a task {string} whose hand-over runs a check that takes a minute', async ({ world }, title: string) => {
  await slowCheck(world, title, false);
});

Given('a task {string} whose hand-over runs a check that ignores a request to stop', async ({ world }, title: string) => {
  await slowCheck(world, title, true);
});

Given("a task {string} whose hand-over runs an action's script that takes a minute", async ({ world }, title: string) => {
  await writeSlowScript(world, 'actions/slow.sh', false);
  await world.project.replaceInProfile(
    'hand-over:  {from: in-development, to: review, restrict: [developer, human]}',
    'hand-over:  {from: in-development, to: review, restrict: [developer, human], actions: [slow]}',
  );
  await world.project.replaceInProfile('workflows:\n', 'actions:\n  slow: {run: actions/slow.sh}\nworkflows:\n');
  await developmentTask(world, title);
});

Given('a task {string} with a move whose check starts a helper that ignores a request to stop', async ({ world }, title: string) => {
  const reaper = join(repoRoot, 'internal', 'board', 'testdata', 'interrupt', 'late-reaper.pl');
  await writeScript(
    world.project.dir,
    'checks/slow.sh',
    `#!/bin/sh
perl '${reaper}' "$ACS_BOARD/helper-parent" 2 >/dev/null 2>&1 &
while [ ! -s "$ACS_BOARD/helper-parent" ]; do sleep 0.05; done
ps -o pgid= -p $$ >>"$ACS_BOARD/stoppable-groups"
sleep 60
`,
  );
  await world.project.validateHandOver('{check: checks/slow.sh}');
  await developmentTask(world, title);
});

async function handOverAndSignal(world: World, title: string, signal: NodeJS.Signals, agent: 'developer' | 'human' = 'developer'): Promise<void> {
  const task = world.tasks.get(title)!;
  const lastSequence = await world.project.lastSequence();
  const actor = agent === 'developer' ? { agent, task } : undefined;
  const command = world.project.start(['move', task, 'review'], actor);
  const endedBy = command.running.then(() => null, (error: { signal: NodeJS.Signals | null }) => error.signal);
  const outcome = outcomeOf(command.running);
  await expect.poll(() => groups(world), { timeout: 20_000 }).toHaveLength(1);
  const sent = Date.now();
  command.kill(signal);
  const ended = await outcome;
  const tookMs = Date.now() - sent;
  const leftAtEnd = await running(world);
  interrupted.set(world, { outcome: ended, endedBy: await endedBy, tookMs, leftAtEnd, lastSequence });
  expect(interrupted.get(world)!.tookMs).toBeLessThan(ending);
}

When(/^the developer hands "([^"]*)" over and interrupts the command during the (?:check|script)$/, async ({ world }, title: string) => {
  await handOverAndSignal(world, title, 'SIGINT');
});

When('the developer hands {string} over and terminates the command during the check', async ({ world }, title: string) => {
  await handOverAndSignal(world, title, 'SIGTERM');
});

When('the developer hands {string} over and the command loses its terminal during the check', async ({ world }, title: string) => {
  await handOverAndSignal(world, title, 'SIGHUP');
});

When(/^the human hands "([^"]*)" over on the dashboard and the dashboard is (terminated|interrupted) during the check$/, async ({ world }, title: string, how: string) => {
  const url = await world.project.startDashboard();
  const lastSequence = await world.project.lastSequence();
  const move = fetch(new URL(`/api/tasks/${world.tasks.get(title)}/move`, url), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ to: 'review' }),
  }).then((response) => response.text(), () => '');
  await expect.poll(() => groups(world), { timeout: 20_000 }).toHaveLength(1);
  const sent = Date.now();
  const { code, signal } = await world.project.stopDashboard(how === 'terminated' ? 'SIGTERM' : 'SIGINT');
  const tookMs = Date.now() - sent;
  expect(tookMs).toBeLessThan(ending);
  interrupted.set(world, { outcome: { code: code ?? 0, stdout: await move, stderr: '' }, endedBy: signal, tookMs, leftAtEnd: [], lastSequence });
});

When('the human interrupts the move', async ({ world }) => {
  await handOverAndSignal(world, 'First', 'SIGINT', 'human');
});

Then('acs ends only after the check and its helper are gone', async ({ world }) => {
  expect(interrupted.get(world)!.tookMs).toBeGreaterThanOrEqual(killDelay - 500);
  expect(interrupted.get(world)!.leftAtEnd).toEqual([]);
});

Then('the dashboard ends by the interrupt', async ({ world }) => {
  expect(interrupted.get(world)!.endedBy).toBe('SIGINT');
});

Then('the command ends by the interrupt', async ({ world }) => {
  expect(interrupted.get(world)!.endedBy).toBe('SIGINT');
});

Then(/^no (?:process of the (?:check|script)|probe) is left$/, async ({ world }) => {
  expect(await running(world)).toEqual([]);
});

Then('no process of the check is left after the kill delay', async ({ world }) => {
  expect(interrupted.get(world)!.tookMs).toBeGreaterThanOrEqual(killDelay - 500);
  await expect.poll(() => running(world), { timeout: margin }).toEqual([]);
});

Then('the command says that it was interrupted', async ({ world }) => {
  const { code, stdout, stderr } = interrupted.get(world)!.outcome;
  expect(code).not.toBe(0);
  expect(stdout + stderr).toContain('interrupted');
  expect(stdout + stderr).not.toContain('failed');
});

Then('{string} is still in in-development, and the board has no new event', async ({ world }, title: string) => {
  expect((await world.project.show(world.tasks.get(title)!)).status).toBe('in-development');
  expect(await world.project.lastSequence()).toBe(interrupted.get(world)!.lastSequence);
});

Given(/^(\d+) tasks in human-review whose probes each take a minute$/, async ({ world }, count: string) => {
  for (let i = 1; i <= Number(count); i++) {
    await createTaskIn(world, `Task ${i}`, 'human-review');
    await writeFile(file(world, `delay-${world.current}`), '60');
  }
  waits.set(world, Number(count));
});

async function signalDuringProbes(
  world: World,
  command: { running: Promise<unknown>; kill: (signal: NodeJS.Signals) => void },
): Promise<void> {
  const ended = command.running.then(() => undefined, () => undefined);
  await expect.poll(() => groups(world), { timeout: 20_000 }).toHaveLength(waits.get(world)!);
  const sent = Date.now();
  command.kill('SIGINT');
  await ended;
  expect(Date.now() - sent).toBeLessThan(ending);
}

When('the board is polled and the poll is interrupted', async ({ world }) => {
  await signalDuringProbes(world, world.project.start(['poll']));
});

When('the coordinator waits and polls, and the wait is interrupted during the pass', async ({ world }) => {
  const actor = { agent: 'coordinator', task: '', session: true };
  await signalDuringProbes(world, world.project.start(['wait', '--poll', '30s', '--timeout', '2m'], actor));
});

Then('the wait left no record', async ({ world }) => {
  const dir = file(world, join('prompts', 'waits'));
  expect(existsSync(dir) ? await readdir(dir) : []).toEqual([]);
});

Then('the last pass says that it did not end', async ({ world }) => {
  const { stdout } = await world.project.acsOutcome('poll', '--last');
  expect(stdout).toContain('did not end');
});
