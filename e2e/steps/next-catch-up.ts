import { expect } from '@playwright/test';
import { When, Then } from '../support/fixtures.ts';

interface Listed {
  id: string;
  status: string;
  title: string;
}

const brief = (tasks: Listed[]) => tasks.map(({ id, status, title }) => ({ id, status, title }));

When('twenty tasks are created, moved and noted one after another', async ({ world }) => {
  for (let i = 1; i <= 20; i++) {
    const id = await world.project.createTask(`Task ${i}`);
    await world.project.moveToStatus(id, 'new');
    await world.project.acs('note', id, `note ${i}`);
  }
});

Then(
  'the list of tasks that the dashboard serves is the list that the command line prints, in ids, statuses and titles',
  async ({ world }) => {
    const served = await fetch(new URL('/api/tasks', await world.dashboardUrl()));
    expect(served.status).toBe(200);
    const printed = JSON.parse((await world.project.acs('list', '-o', 'json')).stdout) as Listed[];
    expect(printed.length).toBe(20);
    expect(brief((await served.json()) as Listed[])).toEqual(brief(printed));
  },
);

When('a partial line is written at the end of the log, and the log is repaired', async ({ world }) => {
  await world.project.appendToLog('{"specversion":"1.0","id":"cut');
  await world.project.acs('repair');
});

When('a note {string} is added to {string}', async ({ world }, note: string, title: string) => {
  await world.project.acs('note', world.tasks.get(title)!, note);
});
