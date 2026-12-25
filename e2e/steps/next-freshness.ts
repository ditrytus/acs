import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { developerSession } from './next.ts';
import { startRelay } from './relay.ts';

async function openWithSession(world: World): Promise<void> {
  await developerSession(world, 'Fresh');
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
  await world.next.noteRows();
}

Given('a task {string} in development with a session in a turn', async ({ world }, title: string) => {
  await developerSession(world, title);
});

Given('the new dashboard is open and the dashboard has stopped answering', async ({ world }) => {
  await openWithSession(world);
  await world.stopDashboard();
  await world.next.expectNoAnswer();
});

Given('the new dashboard is open on a board where nothing has changed for a long time', async ({ world }) => {
  await openWithSession(world);
  await world.next.passQuietTime();
});

Given("the new dashboard is open and the width of the header's state is noted", async ({ world }) => {
  await openWithSession(world);
  await world.next.noteStateWidth();
});

When('the dashboard stops answering', async ({ world }) => {
  await world.stopDashboard();
});

When('the dashboard answers again', async ({ world }) => {
  await world.startDashboardAgain();
});

When('the task {string} moves to review in the meantime', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'review', '--force');
});

When('the dashboard keeps its stream open and sends nothing', async ({ world }) => {
  await world.hangDashboard();
});

When('the dashboard sends again', async ({ world }) => {
  await world.resumeDashboard();
});

When('the stream sends a sign of life', async ({ world }) => {
  await world.next.awaitSignOfLife();
});

Then('the header says {string} and a number of seconds under {int}', async ({ world }, text: string, limit: number) => {
  await world.next.expectFirstSecondsUnder(text, limit);
});

Then('no row of the list is written', async ({ world }) => {
  await world.next.expectNoRowWritten();
});

Then('the page has opened its stream again', async ({ world }) => {
  await world.next.expectReads('/api/stream', 1);
});

Then('the page does not read the tasks', async ({ world }) => {
  await world.next.expectNoMoreReads('/api/tasks', 0);
});

Then('the detail says neither that {string} has a session nor that it has none', async ({ world }, title: string) => {
  await world.nextDetail.expectNoSessionClaim(world.tasks.get(title)!);
});

When('a few seconds pass', async ({ world }) => {
  await world.next.letSecondsPass();
});

When('the board fails to list its tasks', async ({ world }) => {
  await world.next.failTaskReads();
  await world.project.createTask('made while the reads fail');
});

When('the board lists its tasks again', async ({ world }) => {
  await world.next.answerTaskReads();
});

Then('the header says {string}', async ({ world }, text: string) => {
  await world.next.expectHeaderState(text);
});

Then('the header says {string} and a number of seconds', async ({ world }, text: string) => {
  await world.next.expectHeaderState(new RegExp(`^${text} \\d+s$`));
});

Then('the page has no banner', async ({ world }) => {
  await world.next.expectNoBanner();
});

Then('a banner says from when the picture is', async ({ world }) => {
  await world.next.expectBanner();
});

Then('the mark of the session of {string} reads {string}', async ({ world }, title: string, said: string) => {
  await world.next.expectRowMarksRead(world.tasks.get(title)!, said);
});

Then('each session mark of the detail reads {string}', async ({ world }, said: string) => {
  await world.nextDetail.expectMarksRead(said);
});

Then('the row of {string} still shows its status', async ({ world }, title: string) => {
  await world.next.expectStatus(world.tasks.get(title)!, 'in-development');
});

Then("the header's number of seconds is larger", async ({ world }) => {
  await world.next.expectMoreSeconds();
});

Then('the row of {string} shows review, without a reload by the human', async ({ world }, title: string) => {
  await world.next.expectStatus(world.tasks.get(title)!, 'review');
  await world.next.expectSameRows();
});

Then('neither the row of {string} nor its detail says that a session waits', async ({ world }, title: string) => {
  await world.next.expectRowNoWait(world.tasks.get(title)!);
  await world.nextDetail.expectNoWait();
});

Then('the row of {string} and its detail say that its session waits', async ({ world }, title: string) => {
  await world.next.expectRowWait(world.tasks.get(title)!);
  await world.nextDetail.expectWait();
});

Then("the header's state is as wide as before", async ({ world }) => {
  await world.next.expectSameStateWidth();
});

When('two minutes pass on the page', async ({ world }) => {
  await world.next.passOutage('02:00');
});

When('the human opens the new dashboard and the server refuses its stream once', async ({ world }) => {
  await world.next.refuseStreamOnce();
  await world.next.open(await world.dashboardUrl());
});

Then('the server has refused the stream once', async ({ world }) => {
  world.next.expectStreamRefusals(1);
});

// The session's own sign of life is old, so that the new one shows on the row.
Given('a task {string} with a developer session', async ({ world }, title: string) => {
  await developerSession(world, title, 10);
});

When('the session of {string} uses a tool right after the page opened', async ({ world }, title: string) => {
  await world.project.recordToolUse('developer', world.tasks.get(title)!, 'Read');
});

Then('the row of {string} shows the new sign of life without a reload', async ({ world }, title: string) => {
  await world.next.expectSessionLine(world.tasks.get(title)!, /^\d+s ago$/);
});

Given('a board with no relay', async () => {});

Given('a relay that is alive on the board and made a pass 2 minutes ago', async ({ world }) => {
  await startRelay(world);
  // The record of that pass, moved back in time. The relay writes the next
  // one only after its interval.
  const record = join(world.project.dir, 'prompts', 'poll', 'last.json');
  const pass = JSON.parse(await readFile(record, 'utf8'));
  const at = new Date(Date.now() - 2 * 60_000).toISOString();
  await writeFile(record, JSON.stringify({ ...pass, started: at, ended: at }));
});

Then('the page says that the relay does not run', async ({ world }) => {
  await world.next.expectRelay('The relay does not run');
});

Then('the page shows that the last pass was 2 minutes ago', async ({ world }) => {
  await world.next.expectRelay('Last pass 2m ago');
});
