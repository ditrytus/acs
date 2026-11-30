import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

When('the human opens the new dashboard', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
});

Given('the new dashboard is open', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.noteRows();
});

When('the dashboard stops', async ({ world }) => {
  await world.stopDashboard();
});

When('the dashboard starts again', async ({ world }) => {
  await world.startDashboardAgain();
});

Then('the new page says that its connection is lost', async ({ world }) => {
  await world.next.expectState('lost');
});

// The browser waits some seconds before it connects again.
Then('the new page says that it is live', async ({ world }) => {
  await world.next.expectLive(10_000);
});

When('the server starts to list the tasks newest first', async ({ world }) => {
  await world.next.serveNewestFirst();
});

When('the human renames {string} to {string}', async ({ world }, title: string, renamed: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acs('edit', id, '--title', renamed);
  world.remember(renamed, id);
});

Then('the list shows {string} and {string} with their ids', async ({ world }, first: string, second: string) => {
  for (const title of [first, second]) await world.next.expectRow(world.tasks.get(title)!, title);
});

Then('the list shows {string}', async ({ world }, title: string) => {
  await world.next.expectRow(world.tasks.get(title)!, title);
});

Then('the rows that were there are the same elements as before', async ({ world }) => {
  await world.next.expectSameRows();
});

Then('nothing was redrawn outside the row of {string}', async ({ world }, title: string) => {
  await world.next.expectRedrawnOnly(world.tasks.get(title)!);
});

// developerSession makes a task of the delivery workflow in development whose
// developer session started a turn. With ago, the whole of it happened that
// many minutes ago; else each part has its own time, so that the sign of life is
// that of the last one.
async function developerSession(world: World, title: string, ago = 0): Promise<void> {
  const time = ago ? new Date(Date.now() - ago * 60_000).toISOString() : undefined;
  const acs = (...args: string[]) => (time ? world.project.acsAt(time, ...args) : world.project.acs(...args));
  const { stdout } = await acs('create', '--title', title, '--type', 'feature');
  const id = stdout.split(/\s+/)[0];
  world.remember(title, id);
  for (const status of ['new', 'in-development']) await acs('move', id, status);
  const clock: Record<string, string> = time ? { ACS_FIXTURE_NOW: time } : {};
  await world.project.recordSessionStart('developer', id, world.project.runProcess(), clock);
  await world.project.recordTurnStart('developer', id, 'go', clock);
}

Given('a task {string} in development with an emoji and a note {string}', async ({ world }, title: string, note: string) => {
  const id = await world.project.createTask(title, { labels: ['emoji=🧪'] });
  world.remember(title, id);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.acs('note', id, `${note}\nthe second line`);
});

Given('a task {string} whose developer session is in a turn and gave a sign of life just now', async ({ world }, title: string) => {
  await developerSession(world, title);
});

Given('a task {string} whose developer session gave a sign of life just now', async ({ world }, title: string) => {
  await world.next.installClock();
  await developerSession(world, title);
});

Given('a task {string} whose developer session is in a turn and gave no sign of life for ten minutes', async ({ world }, title: string) => {
  await developerSession(world, title, 10);
});

Given('a task {string} whose developer session waits in its window', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.recordWaiting('developer', world.current);
});

Given('a task with a very long title and a very long note', async ({ world }) => {
  const title = 'A very long title '.repeat(30).trim();
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'new');
  await world.project.acs('note', id, 'A very long note '.repeat(100).trim());
});

When('the human writes the note {string} on {string}', async ({ world }, note: string, title: string) => {
  await world.project.acs('note', world.tasks.get(title)!, note);
});

When('a minute passes with no event', async ({ world }) => {
  await world.next.passMinute(world.current);
});

When('the human opens the new dashboard in a browser set to dark', async ({ world }) => {
  await world.next.openDark(await world.dashboardUrl());
});

Then('the row of {string} shows its emoji, its id, its title, its status and its owner', async ({ world }, title: string) => {
  await world.next.expectBasics(world.tasks.get(title)!, '🧪', title, 'in-development', 'developer');
});

Then('the row of {string} shows {string}', async ({ world }, title: string, note: string) => {
  await world.next.expectNote(title, world.tasks.get(title)!, note);
});

Then('the row of {string} marks its session as working, with the age of the sign', async ({ world }, title: string) => {
  await world.next.expectSession(world.tasks.get(title)!, 'working', /^\d+s ago$/);
});

Then('the row of {string} marks its session as not known, with {string}', async ({ world }, title: string, line: string) => {
  await world.next.expectSession(world.tasks.get(title)!, 'unknown', line);
});

Then('the row of {string} marks its session as waiting', async ({ world }, title: string) => {
  await world.next.expectSession(world.tasks.get(title)!, 'waiting', /^waits for you · \d+s$/);
});

Then('both rows have the same height', async ({ world }) => {
  await world.next.expectEqualHeights();
});

Then('nothing was redrawn outside the note of {string}', async ({ world }, title: string) => {
  await world.next.expectRedrawnOnlyCell(world.tasks.get(title)!, 'note');
});

Then('the page asked the server for the changes since its last answer, not for the whole list', async ({ world }) => {
  await world.next.expectAskedForChanges(world.current);
});

Then('the age on the row of {string} is a minute older', async ({ world }, title: string) => {
  await world.next.expectAgeMinuteOlder(world.tasks.get(title)!);
});

Then('nothing else on the page was redrawn', async ({ world }) => {
  await world.next.expectOnlyAgesRedrawn();
});

Then('the page is drawn in the dark colours of the design', async ({ world }) => {
  await world.next.expectDarkColours();
});
