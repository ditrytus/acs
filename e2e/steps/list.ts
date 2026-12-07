import { readFile } from 'node:fs/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const created = '2026-03-02T10:00:00Z';
const moved = '2026-03-02T10:05:00Z';

// taskWithHistory makes a task with a note before and after each of its moves,
// all at fixed times, so that the list of it is the same in each run.
async function taskWithHistory(world: World, title: string, moves: string[]): Promise<void> {
  const { stdout } = await world.project.acsAt(created, 'create', '--title', title, '--type', 'feature', '--body', `The body of ${title}.`);
  const id = stdout.split(/\s+/)[0];
  await world.project.acsAt(created, 'note', id, `${title} is written down`);
  for (const status of moves) {
    await world.project.acsAt(moved, 'move', id, status);
    await world.project.acsAt(moved, 'note', id, `${title} is in ${status}`);
  }
  world.remember(title, id);
}

Given('a board with three tasks that each have a history of moves and notes', async ({ world }) => {
  await taskWithHistory(world, 'First', ['new']);
  await taskWithHistory(world, 'Second', ['new', 'in-development']);
  await taskWithHistory(world, 'Third', ['parked']);
});

Given('a board with a task {string} that has a history', async ({ world }, title: string) => {
  await taskWithHistory(world, title, ['new']);
});

When('the human lists the tasks', async ({ world }) => {
  world.noted.set('list', (await world.project.acs('list')).stdout);
});

When('the human lists the tasks as JSON', async ({ world }) => {
  world.noted.set('list', (await world.project.acs('list', '-o', 'json')).stdout);
});

Then('the list names the three tasks with their status, as before', async ({ world }) => {
  expect(world.noted.get('list')).toBe(
    [
      'E-2  none  in-development  Second',
      'E-1  none  new             First',
      'E-3  none  parked          Third',
      '',
    ].join('\n'),
  );
});

Then('each field that the list gave before is there with the same value', async ({ world }) => {
  expect(JSON.parse(world.noted.get('list')!)).toEqual([
    {
      id: world.tasks.get('First'),
      title: 'First',
      type: 'feature',
      workflow: 'delivery',
      status: 'new',
      category: 'todo',
      owner: 'coordinator',
      since: moved,
      last_note: 'First is in new',
      emoji: '🐌',
      transitions: [
        {
          name: 'start',
          to: 'in-development',
          restrict: ['coordinator', 'human'],
          info: ['actions: agent.spawn run at the time of the move'],
        },
        { name: 'drop-new', to: 'dropped', restrict: ['human'] },
      ],
    },
  ]);
});

Then('{string} has one developer session whose turn ended', async ({ world }, title: string) => {
  const task = (JSON.parse(world.noted.get('list')!) as { id: string; sessions?: { agent: string; state: string }[] }[]).find(
    (t) => t.id === world.tasks.get(title),
  );
  const developers = (task?.sessions ?? []).filter((s) => s.agent === 'developer');
  expect(developers.map((s) => s.state)).toEqual(['stopped']);
});

Then('the list read no raw event', async ({ world }) => {
  const lines = (await readFile(world.project.eventAsksFile, 'utf8')).trim().split('\n');
  expect(lines.at(-1), 'the raw events that the last command asked for').toBe('0');
});
