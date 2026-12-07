import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { openDetail } from './next-notes-history.ts';

async function openNewPage({ world }: { world: World }): Promise<void> {
  await world.next.open(await world.dashboardUrl());
}

When('the human opens the new dashboard', openNewPage);
When('the human opens the new page', openNewPage);

Given('the new dashboard is open', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.noteRows();
  await world.next.countReads();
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

export const minutesAgo = (minutes: number): string => new Date(Date.now() - minutes * 60_000).toISOString();

// developerSession makes a task of the delivery workflow in development whose
// developer session started a turn. With ago, the whole of it happened that
// many minutes ago; else each part has its own time, so that the sign of life is
// that of the last one. pid is the harness process of the session.
export async function developerSession(world: World, title: string, ago = 0, pid = world.project.runProcess()): Promise<void> {
  const time = ago ? minutesAgo(ago) : undefined;
  const acs = (...args: string[]) => (time ? world.project.acsAt(time, ...args) : world.project.acs(...args));
  const { stdout } = await acs('create', '--title', title, '--type', 'feature');
  const id = stdout.split(/\s+/)[0];
  world.remember(title, id);
  for (const status of ['new', 'in-development']) await acs('move', id, status);
  const clock: Record<string, string> = time ? { ACS_FIXTURE_NOW: time } : {};
  await world.project.recordSessionStart('developer', id, pid, clock);
  await world.project.recordTurnStart('developer', id, 'go', clock, 'turn-1');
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

Given('a task {string} whose developer session gave its last sign of life {int} days ago', async ({ world }, title: string, days: number) => {
  await developerSession(world, title, days * 24 * 60);
});

Given("a task {string} whose developer session's process is gone", async ({ world }, title: string) => {
  const pid = world.project.runProcess();
  await developerSession(world, title, 0, pid);
  await world.project.killProcess(pid);
});

Given('a task {string} that is done while its developer session still waits in its window', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.recordWaiting('developer', world.current);
  for (const status of ['review', 'done']) await world.project.acs('move', world.current, status, '--force');
});

Given('a task {string} in development with a live session of the developer', async ({ world }, title: string) => {
  await developerSession(world, title);
});

Given('a task {string} in review with a live session of the developer', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.acs('move', world.current, 'review', '--force');
});

Given('a task {string} in a status that the system owns', async ({ world }, title: string) => {
  const id = await world.project.createTask(title, { type: 'ops' });
  world.remember(title, id);
  await world.project.acs('move', id, 'settling');
});

Given('a task {string} in a status that the coordinator owns', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  world.remember(title, id);
  await world.project.moveToStatus(id, 'new');
});

Given('a task {string} that is done, with an ended session of the developer', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.recordSessionEnd('developer', world.current, 'other');
  for (const status of ['review', 'done']) await world.project.acs('move', world.current, status, '--force');
});

Then("the session cell of {string} shows the developer's session", async ({ world }, title: string) => {
  await world.next.expectSessionCellHas(world.tasks.get(title)!, 'developer', true);
});

Then('the session cell of {string} says {string}', async ({ world }, title: string, words: string) => {
  await world.next.expectSessionCell(world.tasks.get(title)!, words);
});

Then('the session cell of {string} shows no session of the developer', async ({ world }, title: string) => {
  await world.next.expectSessionCellHas(world.tasks.get(title)!, 'developer', false);
});

Then('the session cell of {string} is empty', async ({ world }, title: string) => {
  await world.next.expectSessionCellEmpty(world.tasks.get(title)!);
});

// runningTool makes the task of developerSession, whose session then starts
// tool, both ago minutes back.
async function runningTool(world: World, title: string, tool: string, ago = 0, callId?: string): Promise<void> {
  await developerSession(world, title, ago);
  const clock: Record<string, string> = ago ? { ACS_FIXTURE_NOW: minutesAgo(ago) } : {};
  await world.project.recordToolStart('developer', world.current, tool, clock, callId);
  world.noted.set('tool', tool);
}

// expectNamedTool checks that the row of the task titled title names tool.
async function expectNamedTool(world: World, title: string, tool: string): Promise<void> {
  await world.next.expectToolRunning(world.tasks.get(title)!, tool);
}

Given('a task {string} whose developer session started the tool {string} just now', async ({ world }, title: string, tool: string) => {
  await runningTool(world, title, tool);
});

Given('a task {string} whose developer session started the tool {string} ten minutes ago', async ({ world }, title: string, tool: string) => {
  await runningTool(world, title, tool, 10);
});

Given('a task {string} whose developer session runs the tool {string}', async ({ world }, title: string, tool: string) => {
  await runningTool(world, title, tool);
});

When('the tool of that session ends', async ({ world }) => {
  await world.project.recordToolUse('developer', world.current, world.noted.get('tool')!);
});

Given('a task {string} whose developer session runs the tools {string} and {string} at once', async ({ world }, title: string, first: string, second: string) => {
  await runningTool(world, title, first, 0, `toolu-${first}`);
  await world.project.recordToolStart('developer', world.current, second, {}, `toolu-${second}`);
});

When('the tool {string} of the developer session of {string} ends', async ({ world }, tool: string, title: string) => {
  await world.project.recordToolUse('developer', world.tasks.get(title)!, tool, {}, `toolu-${tool}`);
});

Given('the turn of the developer session of {string} is interrupted and a new prompt starts the next turn', async ({ world }, title: string) => {
  await world.project.recordTurnStart('developer', world.tasks.get(title)!, 'go on', {}, 'turn-2');
});

Given('the developer session of {string} gets a prompt that is queued', async ({ world }, title: string) => {
  await world.project.recordTurnStart('developer', world.tasks.get(title)!, 'and also this', {}, 'turn-1');
});

Then('the row of {string} names the tool {string}', async ({ world }, title: string, tool: string) => {
  await expectNamedTool(world, title, tool);
});

Then('the row of {string} marks its session as working', async ({ world }, title: string) => {
  await world.next.expectMark(world.tasks.get(title)!, 'working');
});

Then('the row of {string} names {string} with the time it has run', async ({ world }, title: string, tool: string) => {
  await expectNamedTool(world, title, tool);
});

Then('the row of {string} names {string} with {string}', async ({ world }, title: string, tool: string, age: string) => {
  await world.next.expectSessionLine(world.tasks.get(title)!, `${tool} · ${age}`);
});

Then('the row of {string} cuts the name of the tool and shows {string} whole', async ({ world }, title: string, age: string) => {
  await world.next.expectCutTool(world.tasks.get(title)!, age);
});

Then("the row of {string} shows the age of the session's last sign of life", async ({ world }, title: string) => {
  await world.next.expectSessionLine(world.tasks.get(title)!, /^\d+s ago$/);
});

Then('nothing was redrawn outside the session of {string}', async ({ world }, title: string) => {
  await world.next.expectRedrawnOnlySession(world.tasks.get(title)!);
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

Given('the human typed {string} in the box of the Status block', async ({ world }, text: string) => {
  await world.next.typeInFind('Status', text);
  await world.next.recordRedrawsFromNow();
});

When('a minute passes with no event', async ({ world }) => {
  await world.next.passMinute(world.current);
});

When('the human opens the new dashboard in a browser set to dark', async ({ world }) => {
  await world.next.openDark(await world.dashboardUrl());
});

Then('the row of {string} shows its emoji, its id, its title, its status and its type', async ({ world }, title: string) => {
  await world.next.expectBasics(world.tasks.get(title)!, '🧪', title, 'in-development', 'feature');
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

Then('the age on the row of {string} reads {string}', async ({ world }, title: string, age: string) => {
  await world.next.expectAge(world.tasks.get(title)!, age);
});

Then('the age is not wider than its box', async ({ world }) => {
  await world.next.expectAgeInsideBox(world.current);
});

Then('the row of {string} marks its session as gone', async ({ world }, title: string) => {
  await world.next.expectSession(world.tasks.get(title)!, 'gone', /^process gone · \d+s$/);
});

Given('a project with a task {string} whose last note is {string}', async ({ world }, title: string, note: string) => {
  const id = await world.project.createTask(title);
  world.remember(title, id);
  await world.project.acs('note', id, note);
});

When('the human opens the detail of {string} on its Notes tab', async ({ world }, title: string) => {
  await openDetail(world, title, 'Notes');
});

Then('the row of {string} shows nothing where its note would be', async ({ world }, title: string) => {
  await world.next.expectNoNoteBox(world.tasks.get(title)!);
});

Then('the row of {string} shows {string} with no frame around it', async ({ world }, title: string, note: string) => {
  await world.next.expectUnframedNote(world.tasks.get(title)!, note);
});

Then('the note {string} has a frame', async ({ world }, note: string) => {
  await world.notesHistory.expectFrame(note);
});

Then("no rule of the detail's stylesheets applies to a row or to the filter column", async ({ world }) => {
  await world.next.expectNoDetailRuleOutsideDetail();
});

When('the human opens the new dashboard twice, reading the emoji of {string} each time', async ({ world }, title: string) => {
  const emojis: string[] = [];
  for (let load = 0; load < 2; load++) {
    await world.next.open(await world.dashboardUrl());
    await world.next.waitForBoard();
    emojis.push(await world.next.emojiOf(world.tasks.get(title)!));
  }
  world.noted.set(`emojis of ${title}`, JSON.stringify(emojis));
});

Then('the emoji of {string} was the same both times', async ({ world }, title: string) => {
  const [first, second] = JSON.parse(world.noted.get(`emojis of ${title}`)!);
  expect(first).not.toBe('');
  expect(second).toBe(first);
});

Given('a task {string} whose developer session waits in its window and whose process is gone', async ({ world }, title: string) => {
  const pid = world.project.runProcess();
  await developerSession(world, title, 0, pid);
  await world.project.recordWaiting('developer', world.current);
  await world.project.killProcess(pid);
});

When('the developer session of {string} starts the tool {string}', async ({ world }, title: string, tool: string) => {
  await world.project.recordToolStart('developer', world.tasks.get(title)!, tool);
});

When('the tool {string} of the developer session of {string} fails', async ({ world }, tool: string, title: string) => {
  await world.project.recordToolFailure('developer', world.tasks.get(title)!, tool);
});
