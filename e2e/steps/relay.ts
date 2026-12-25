import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

// The least interval that acs relay accepts.
const interval = '30s';

interface Relay {
  outcome: Promise<CliOutcome>;
  kill: () => void;
}

const relays = new WeakMap<World, Relay>();
const waits = new WeakMap<World, Promise<CliOutcome>>();
const refusals = new WeakMap<World, CliOutcome>();

const lastPass = async (world: World) => (await world.project.acsOutcome('poll', '--last')).stdout;

const relayRecord = async (world: World): Promise<{ pid: number }> =>
  JSON.parse(await readFile(join(world.project.dir, 'prompts', 'relay', 'relay.json'), 'utf8'));

// setInterval writes the least interval, so that a second pass comes soon.
async function setRelayInterval(world: World): Promise<void> {
  const config = join(world.project.dir, 'acs.yaml');
  const text = await readFile(config, 'utf8');
  if (!text.includes('\nrelay:')) await writeFile(config, `${text}relay:\n  interval: ${interval}\n`);
}

// startRelay starts a relay and returns when its first pass has ended.
export async function startRelay(world: World, exported: Record<string, string> = {}): Promise<Relay> {
  await setRelayInterval(world);
  const { running, kill } = world.project.start(['relay'], undefined, exported);
  const relay: Relay = { outcome: outcomeOf(running), kill };
  relays.set(world, relay);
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

When('the coordinator waits with a poll', async ({ world }) => {
  const after = String(await world.project.lastSequence());
  // The wait adds a line to the trace after the pass of its first turn.
  const trace = join(world.project.dir, 'wait-trace');
  waits.set(
    world,
    outcomeOf(world.project.startAsWithEnv({ ACS_FIXTURE_WAIT_TRACE: trace }, 'coordinator', '', 'wait', '--after', after, '--poll', interval, '--settle', '0', '--timeout', '2m')),
  );
  await expect.poll(() => readFile(trace, 'utf8').catch(() => ''), { timeout: 20_000 }).toContain('\n');
});

When('the trigger starts to fire', async ({ world }) => {
  await writeFile(join(world.project.dir, `conflict-${world.current}`), '');
});

Then('the pass that moves {string} is the relay\'s', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await expect.poll(() => lastPass(world), { timeout: 45_000 }).toMatch(new RegExp(`^${id}: human-review -> in-development`, 'm'));
  expect(await lastPass(world)).toMatch(/^last pass: acs relay, /);
  // A wait that ran a pass prints the summary of its last one.
  const wait = await waits.get(world)!;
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
  await world.project.acs('up', '--no-dashboard', '--no-otel');
});

Then('the fake cmux has one tab for the relay', async ({ world }) => {
  expect(await relayTabs(world)).toHaveLength(1);
});
