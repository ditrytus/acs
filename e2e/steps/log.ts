import { appendFile, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// seedEvents appends count task.noted events to the log, one minute apart,
// from midnight UTC of day. The log's own clock is the wall clock, so the
// fixture writes the events itself. The first call moves the events that the
// fixture's own commands made to a day before every day a scenario names.
async function seedEvents(world: World, count: number, day: string): Promise<void> {
  const log = join(world.project.dir, 'BOARD.log');
  if (!world.tasks.has('log')) {
    world.remember('log', await world.project.createTask('log'));
    const text = await readFile(log, 'utf8');
    await writeFile(log, text.replace(/"time":"[^"]*"/g, '"time":"2020-01-01T00:00:00Z"'));
  }
  const taskId = world.tasks.get('log')!;
  const existing = (await readFile(log, 'utf8')).trim().split('\n').length;
  let lines = '';
  for (let i = 0; i < count; i++) {
    const time = new Date(Date.parse(`${day}T00:00:00Z`) + i * 60_000).toISOString();
    lines += JSON.stringify({
      specversion: '1.0',
      id: `seed${existing + i}`,
      source: '/acs/e2e',
      type: 'io.github.ditrytus.acs.task.noted',
      subject: taskId,
      time,
      datacontenttype: 'application/json',
      sequence: String(existing + i + 1).padStart(10, '0'),
      actor: 'human',
      data: { text: `seed ${day} ${i}` },
    }) + '\n';
  }
  await appendFile(log, lines);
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
