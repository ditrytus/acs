import type { ChildProcess } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { lastPass } from './poll.ts';

// The least interval that acs relay accepts.
const interval = '30s';

interface Relay {
  outcome: Promise<CliOutcome>;
  kill: () => void;
}

const relays = new WeakMap<World, Relay>();
// A running wait: its outcome, and what it wrote to standard error so far.
interface RelayWait {
  outcome: Promise<CliOutcome>;
  stderr: () => string;
}

const waits = new WeakMap<World, RelayWait>();
const refusals = new WeakMap<World, CliOutcome>();

const relayRecord = async (world: World): Promise<{ pid: number }> =>
  JSON.parse(await readFile(join(world.project.dir, 'prompts', 'relay', 'relay.json'), 'utf8'));

// setRelayInterval writes the least interval, so that a second pass comes soon.
async function setRelayInterval(world: World): Promise<void> {
  const config = join(world.project.dir, 'acs.yaml');
  const text = await readFile(config, 'utf8');
  if (!text.includes('\nrelay:')) await writeFile(config, `${text}relay:\n  interval: ${interval}\n`);
}

function launch(world: World): Relay {
  const { running, kill } = world.project.start(['relay']);
  const relay: Relay = { outcome: outcomeOf(running), kill };
  relays.set(world, relay);
  return relay;
}

// startRelay starts a relay and returns when its first pass has ended.
export async function startRelay(world: World): Promise<Relay> {
  await setRelayInterval(world);
  const relay = launch(world);
  await expect.poll(() => lastPass(world), { timeout: 20_000 }).toMatch(/^last pass: acs relay, .*, ended /);
  return relay;
}

Given('no coordinator session', async ({ world }) => {
  const spawned = (await world.project.events()).filter((e) => e.type.endsWith('.session.spawned'));
  expect(spawned.filter((e) => e.data!.agent === 'coordinator')).toEqual([]);
});

When('the relay runs one pass', async ({ world }) => {
  const relay = await startRelay(world);
  relay.kill();
  await relay.outcome;
});

Given('a relay that is alive on the board', async ({ world }) => {
  await startRelay(world);
});

Given('a relay that was stopped', async ({ world }) => {
  const relay = await startRelay(world);
  relay.kill();
  await relay.outcome;
});

async function startPollingWait(world: World): Promise<void> {
  const after = String(await world.project.lastSequence());
  // The wait adds a line to the trace after the pass of its first turn.
  const trace = join(world.project.dir, 'wait-trace');
  const running = world.project.startAsWithEnv({ ACS_FIXTURE_WAIT_TRACE: trace }, 'coordinator', '', 'wait', '--after', after, '--poll', interval, '--settle', '0', '--timeout', '2m');
  let stderr = '';
  (running as unknown as { child: ChildProcess }).child.stderr!.on('data', (chunk) => (stderr += chunk));
  waits.set(world, { outcome: outcomeOf(running), stderr: () => stderr });
  await expect.poll(() => readFile(trace, 'utf8').catch(() => ''), { timeout: 20_000 }).toContain('\n');
}

Given('a task {string} in human-review whose probe fails', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await writeFile(join(world.project.dir, `probe-fails-${world.current}`), '');
});

When('the coordinator waits with a poll', async ({ world }) => {
  await startPollingWait(world);
});

When('the coordinator waits with a poll through three passes of the relay', async ({ world }) => {
  await startPollingWait(world);
  // Each pass of the relay adds one line, and the wait runs no probe.
  const probed = join(world.project.dir, `probed-${world.current}`);
  await expect
    .poll(async () => (await readFile(probed, 'utf8').catch(() => '')).split('\n').length - 1, { timeout: 120_000 })
    .toBeGreaterThanOrEqual(3);
  await expect.poll(() => lastPass(world), { timeout: 20_000 }).toMatch(/^last pass: acs relay, .*, ended /);
  // A wait reads at most every 2 seconds, so it has read the third pass.
  await new Promise((resolve) => setTimeout(resolve, 5000));
});

const probeError = (world: World, title: string) => `${world.tasks.get(title)!}: trigger pr-conflict:`;

Then('the wait reports the error of the probe of {string}', async ({ world }, title: string) => {
  // The relay's next pass comes 30 seconds after its first one.
  await expect.poll(() => waits.get(world)!.stderr(), { timeout: 60_000 }).toContain(probeError(world, title));
});

Then('the wait reports the error of the probe of {string} once', async ({ world }, title: string) => {
  expect(waits.get(world)!.stderr().split(probeError(world, title))).toHaveLength(2);
});

When('the trigger starts to fire', async ({ world }) => {
  await writeFile(join(world.project.dir, `conflict-${world.current}`), '');
});

Then('the pass that moves {string} is the relay\'s', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await expect.poll(() => lastPass(world), { timeout: 45_000 }).toMatch(new RegExp(`^${id}: human-review -> in-development`, 'm'));
  expect(await lastPass(world)).toMatch(/^last pass: acs relay, /);
  // A wait that ran a pass prints the summary of its last one.
  const wait = await waits.get(world)!.outcome;
  expect(wait.stdout).toContain(id);
  expect(wait.stdout).not.toMatch(/^poll: /m);
});

When('the human starts a second relay', async ({ world }) => {
  refusals.set(world, await world.project.acsOutcome('relay'));
});

Then('the command is refused and names the first relay', async ({ world }) => {
  const refused = refusals.get(world)!;
  expect(refused.code).not.toBe(0);
  expect(refused.stderr).toContain(`a relay already runs for this board (pid ${(await relayRecord(world)).pid},`);
});

const relayTabs = async (world: World) =>
  (await world.project.fakeCmux()).workspaces.flatMap((w) => w.surfaces).filter((s) => s.title === 'relay');

Then('the fake cmux has a tab for the relay', async ({ world }) => {
  expect(await relayTabs(world)).not.toHaveLength(0);
});

When('the human brings the project up again', async ({ world }) => {
  const { stdout } = await world.project.acs('up', '--no-dashboard', '--no-otel');
  world.noted.set('up', stdout);
});

Then('the fake cmux has one tab for the relay', async ({ world }) => {
  expect(await relayTabs(world)).toHaveLength(1);
});

When('the relay stops', async ({ world }) => {
  const relay = relays.get(world)!;
  relay.kill();
  await relay.outcome;
});

When('the relay is stopped after it moved {string}', async ({ world }, title: string) => {
  const relay = launch(world);
  await expect
    .poll(async () => (await world.project.show(world.tasks.get(title)!)).status, { timeout: 20_000 })
    .toBe('in-development');
  relay.kill();
  await relay.outcome;
});

Then('the board file shows {string} in in-development', async ({ world }, title: string) => {
  const board = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  const row = board.split('\n').find((line) => line.startsWith(`| ${world.tasks.get(title)} |`));
  expect(row).toContain('in-development');
});

When('the relay of that tab runs', async ({ world }) => {
  await startRelay(world);
});

Then('acs up says that the relay is alive', async ({ world }) => {
  expect(world.noted.get('up')).toContain('relay: alive');
});

When('the human brings the project up without the relay', async ({ world }) => {
  await world.project.acs('up', '--no-dashboard', '--no-otel', '--no-relay');
});

Then('the fake cmux has no tab for the relay', async ({ world }) => {
  expect(await relayTabs(world)).toHaveLength(0);
});

Then('the output names the relay that would start', async ({ world }) => {
  expect(world.noted.get('up')).toContain('relay: would start');
});
