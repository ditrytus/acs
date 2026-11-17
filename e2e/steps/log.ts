import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { fixtureEpoch, outcomeOf, type CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// seedEvents writes count notes on a task, one minute apart, from midnight
// UTC of day. The fixture's clock sets the time of each event.
async function seedEvents(world: World, count: number, day: string): Promise<void> {
  if (!world.tasks.has('log')) {
    const { stdout } = await world.project.acsAt(fixtureEpoch, 'create', '--title', 'log', '--type', 'feature');
    world.remember('log', stdout.split(/\s+/)[0]);
  }
  const taskId = world.tasks.get('log')!;
  for (let i = 0; i < count; i++) {
    const time = new Date(Date.parse(`${day}T00:00:00Z`) + i * 60_000).toISOString();
    await world.project.acsAt(time, 'note', taskId, `seed ${day} ${i}`);
  }
}

Given('a board whose log holds {int} events on {word} and {int} events on {word}', async ({ world }, a: number, dayA: string, b: number, dayB: string) => {
  await seedEvents(world, a, dayA);
  await seedEvents(world, b, dayB);
});

Given('a board whose log holds events on {word}, {word} and {word}', async ({ world }, a: string, b: string, c: string) => {
  for (const day of [a, b, c]) await seedEvents(world, 3, day);
});

Given('a board whose log holds {int} events on {word}', async ({ world }, n: number, day: string) => {
  await seedEvents(world, n, day);
});

When(/^the human runs acs log(.*)$/, async ({ world }, args: string) => {
  outcomes.set(world, await outcomeOf(world.project.acs('log', ...args.trim().split(/\s+/).filter(Boolean))));
});

function lines(world: World): string[] {
  return outcomes.get(world)!.stdout.trim().split('\n').filter(Boolean);
}

Then('it prints {int} lines, the events of 2026-11-16 in order', async ({ world }, n: number) => {
  const got = lines(world);
  expect(got).toHaveLength(n);
  got.forEach((line, i) => expect(line).toContain(`seed 2026-11-16 ${i}`));
});

Then('it prints only the events of 2026-11-16', async ({ world }) => {
  const got = lines(world);
  expect(got).toHaveLength(3);
  for (const line of got) expect(line).toContain('seed 2026-11-16');
});

Then('it prints the {int} most recent events of that day', async ({ world }, n: number) => {
  const got = lines(world);
  expect(got).toHaveLength(n);
  got.forEach((line, i) => expect(line).toContain(`seed 2026-11-16 ${20 + i}`));
});

Then('it prints only the events at or after noon UTC', async ({ world }) => {
  const got = lines(world);
  expect(got).toHaveLength(3);
  for (const line of got) expect(line).toContain('seed 2026-11-17');
});

Then('it prints {int} lines', async ({ world }, n: number) => {
  expect(lines(world)).toHaveLength(n);
});

Then('it fails and the message shows the date form and the RFC 3339 form', async ({ world }) => {
  const out = outcomes.get(world)!;
  expect(out.code).not.toBe(0);
  expect(out.stderr).toContain('2026-11-16');
  expect(out.stderr).toContain('RFC 3339');
  expect(out.stderr).toContain('2026-11-16T12:00:00Z');
});

Then('it fails and the message says until must be after since', async ({ world }) => {
  const out = outcomes.get(world)!;
  expect(out.code).not.toBe(0);
  expect(out.stderr).toContain('--until must be after --since');
});
