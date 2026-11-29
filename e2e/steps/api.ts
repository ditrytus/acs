import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

interface Answer {
  full: boolean;
  tasks: { title: string }[];
}

// read fetches path from the dashboard's API, as a script would.
async function read(world: World, path: string): Promise<Response> {
  const response = await fetch(new URL(path, await world.dashboardUrl()));
  expect(response.status, path).toBe(200);
  return response;
}

function answer(world: World): Answer {
  return JSON.parse(world.noted.get('answer')!) as Answer;
}

const titles = (world: World) => answer(world).tasks.map((task) => task.title).sort();

Given("a reader of the dashboard's API has the whole list of tasks", async ({ world }) => {
  const response = await read(world, '/api/tasks');
  world.noted.set('since', response.headers.get('x-acs-sequence')!);
});

When('a client reads the list of tasks', async ({ world }) => {
  const response = await read(world, '/api/tasks');
  world.noted.set('list', await response.text());
});

interface Listed {
  title: string;
  open_question?: string;
  return_deferred?: string;
}

function listed(world: World, title: string): Listed {
  return (JSON.parse(world.noted.get('list')!) as Listed[]).find((task) => task.title === title)!;
}

Then('{string} has no open question', async ({ world }, title: string) => {
  expect(listed(world, title).open_question).toBeUndefined();
});

Then('{string} carries the reason its return waits', async ({ world }, title: string) => {
  expect(listed(world, title).return_deferred).toBe('returns to in-development when the limit in-flight frees');
});

When('a note is added to {string}', async ({ world }, title: string) => {
  await world.project.acs('note', world.tasks.get(title)!, 'One more fact.');
});

When("the developer's session of {string} reports that it used a tool", async ({ world }, title: string) => {
  await world.project.recordToolUse('developer', world.tasks.get(title)!, 'Read');
});

When("the developer's process dies", async ({ world }) => {
  await world.project.killProcess(Number(world.noted.get('developer pid')));
});

Then('what changed since its list soon holds {string} with its process gone', async ({ world }, title: string) => {
  await expect
    .poll(async () => {
      const response = await read(world, `/api/tasks?since=${world.noted.get('since')}`);
      return ((await response.json()) as Answer).tasks;
    })
    .toEqual([expect.objectContaining({ title, sessions: [expect.objectContaining({ process_gone: true })] })]);
});

When('the dashboard restarts', async ({ world }) => {
  await world.restartDashboard();
});

When('the reader asks for what changed since its list', async ({ world }) => {
  const response = await read(world, `/api/tasks?since=${world.noted.get('since')}`);
  world.noted.set('answer', await response.text());
});

Then('the answer holds {string} and no other task', async ({ world }, title: string) => {
  expect(answer(world).full).toBe(false);
  expect(titles(world)).toEqual([title]);
});

Then('the answer is marked as the whole list, and holds {string} and {string}', async ({ world }, first: string, second: string) => {
  expect(answer(world).full).toBe(true);
  expect(titles(world)).toEqual([first, second].sort());
});
