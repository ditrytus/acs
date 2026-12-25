import { readdir } from 'node:fs/promises';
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

// appendEvents adds lines to the board's log as a writer of an earlier version
// does: with the next sequence numbers, and the source of the first event. It
// returns the lines.
export async function appendEvents(world: World, events: { type: string; subject: string; actor: string; session?: string; data: object }[]): Promise<string[]> {
  const written = (await world.project.boardLog()).trimEnd().split('\n');
  const { source } = JSON.parse(written[0]) as { source: string };
  const lines = events.map((event, index) => {
    const sequence = String(written.length + index + 1).padStart(10, '0');
    return JSON.stringify({
      specversion: '1.0',
      id: sequence.padStart(32, '0'),
      source,
      type: `io.github.ditrytus.acs.${event.type}`,
      subject: event.subject,
      time: new Date(Date.UTC(2020, 0, 2, 9, 0, index)).toISOString().replace('.000Z', 'Z'),
      datacontenttype: 'application/json',
      sequence,
      actor: event.actor,
      actorsession: event.session,
      data: event.data,
    });
  });
  await world.project.appendToLog(`${lines.join('\n')}\n`);
  return lines;
}

export function created(id: string, title: string) {
  return { type: 'task.created', subject: id, actor: 'human', data: { id, title, type: 'feature', workflow: 'delivery', status: 'new' } };
}

Given('a board whose log an earlier version of acs wrote', async ({ world }) => {
  await world.project.addToProfile('legacy:\n  assumption: assumption\n');
  await appendEvents(world, [
    created('E-1', 'an old task'),
    created('E-2', 'a second old task'),
    { type: 'task.noted', subject: 'E-1', actor: 'human', data: { text: 'priority: 3' } },
    { type: 'task.moved', subject: 'E-1', actor: 'human', data: { from: 'new', to: 'in-development', transition: 'start', note: 'go on' } },
    { type: 'session.started', subject: 'E-1', actor: 'developer', session: 's1', data: { session_id: 's1' } },
    { type: 'session.stopped', subject: 'E-1', actor: 'developer', session: 's1', data: { session_id: 's1', message_tail: 'the old tail' } },
    { type: 'task.assumed', subject: 'E-1', actor: 'developer', data: { text: 'an old assumption' } },
  ]);
});

When('the human lists the tasks and shows one of them', async ({ world }) => {
  world.noted.set('list', (await world.project.acs('list')).stdout);
  world.noted.set('show', (await world.project.acs('show', 'E-1')).stdout);
});

Then('the list and the task are what the earlier version showed', async ({ world }) => {
  const list = world.noted.get('list')!.split('\n');
  expect(list.find((line) => line.includes('E-1'))).toMatch(/in-development.*an old task/);
  expect(list.find((line) => line.includes('E-2'))).toMatch(/new.*a second old task/);
  const task = world.noted.get('show')!;
  for (const text of ['E-1  an old task', 'status in-development', 'priority 3', 'go on', 'the old tail', 'an old assumption']) {
    expect(task).toContain(text);
  }
});

const unknownEvent = new WeakMap<World, string>();

Given('a board whose log holds an event of a type that this version does not know', async ({ world }) => {
  const [, line] = await appendEvents(world, [
    created('E-1', 'a task'),
    { type: 'task.teleported', subject: 'E-1', actor: 'human', data: { to: 'elsewhere', hops: [1, 2] } },
  ]);
  unknownEvent.set(world, line);
});

Then('the list is printed, and the unknown event is in the log as it was', async ({ world }) => {
  expect(world.noted.get('list')!.split('\n').find((line) => line.includes('E-1'))).toContain('a task');
  expect((await world.project.boardLog()).split('\n')).toContain(unknownEvent.get(world));
});

Then('the project folder holds no saved state', async ({ world }) => {
  const names = await readdir(world.project.dir);
  expect(names.filter((name) => name === 'BOARD.state' || name.includes('BOARD.state.tmp-'))).toEqual([]);
});

When('an agent writes {int} notes on {string}', async ({ world }, count: number, title: string) => {
  await world.project.writeNotes(world.tasks.get(title)!, count);
});

Then('the history of {string} has the {int} notes in order', async ({ world }, title: string, count: number) => {
  const history = await world.project.summaries(world.tasks.get(title)!);
  const notes = history.filter((line) => /note \d+/.test(line)).map((line) => /note (\d+)/.exec(line)![1]);
  expect(notes).toEqual(Array.from({ length: count }, (_, index) => String(index + 1)));
});
