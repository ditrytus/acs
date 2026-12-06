import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { developerSession } from './next.ts';
import { backgroundCommand, backgroundMonitor, sessionEndsTurn } from './turns.ts';

const subagent = { id: 'a1', type: 'subagent', status: 'running', agent_type: 'general-purpose' };
const cron = { id: 's1', schedule: '25 18 4 12 *', recurring: false, prompt: 'read the board' };

const stop = (background_tasks: object[], session_crons: object[] = []) => ({ background_tasks, session_crons });

// What the harness tells at the end of a turn, by the words of the scenarios.
const left: Record<string, object> = {
  'a background command running': stop([backgroundCommand]),
  'a monitor running': stop([backgroundMonitor]),
  'a background subagent running': stop([subagent]),
  'a prompt scheduled': stop([], [cron]),
  'nothing running': stop([]),
  'nothing told by the harness': {},
  'a command, a monitor and a prompt scheduled': stop([backgroundCommand, backgroundMonitor], [cron]),
};

Given(/^a task "([^"]*)" whose developer ended its turn with (a background command running|a monitor running|a background subagent running|a prompt scheduled|nothing running|nothing told by the harness|a command, a monitor and a prompt scheduled)$/, async ({ world }, title: string, work: string) => {
  await sessionEndsTurn(world, title, left[work]);
});

Given('a task {string} whose developer ended its turn with a prompt scheduled in twelve minutes', async ({ world }, title: string) => {
  const at = new Date(Date.now() + 12 * 60_000);
  const schedule = `${at.getMinutes()} ${at.getHours()} ${at.getDate()} ${at.getMonth() + 1} *`;
  await sessionEndsTurn(world, title, stop([], [{ ...cron, schedule }]));
});

Given('the subagent of {string} uses the tool {string} now', async ({ world }, title: string, tool: string) => {
  await world.project.recordToolStart('developer', world.tasks.get(title)!, tool, {}, 'sub-call', subagent.id);
});

Given('a task {string} whose developer is in a turn that its background work started', async ({ world }, title: string) => {
  await sessionEndsTurn(world, title, stop([backgroundCommand]));
  const report = `<task-notification>\n<task-id>${backgroundCommand.id}</task-id>\n<status>completed</status>\n</task-notification>`;
  await world.project.recordTurnStart('developer', world.tasks.get(title)!, report, {}, 'report-turn');
});

Given('a project with a coordinator session that ended its turn with a background command running', async ({ world }) => {
  await world.project.recordSessionStart('coordinator', '', world.project.runProcess());
  await world.project.recordTurnStart('coordinator', '', 'go', {}, 'turn-1');
  // A coordinator's first stop without a live wait is refused, so the stop is
  // recorded twice.
  await world.project.recordTurnStop('coordinator', '', stop([backgroundCommand]));
  await world.project.recordTurnStop('coordinator', '', stop([backgroundCommand]));
});

When('the human filters the sessions by background work', async ({ world }) => {
  await world.next.open(await world.dashboardUrl());
  await world.next.chooseOnly('session', 'background');
});

const line = (text: string) => new RegExp(`^${text.replace(/[+]/g, '\\+')}( |$)`);

Then(/^the session of "([^"]*)" reads (.*)$/, async ({ world }, title: string, text: string) => {
  await world.next.expectSessionLine(world.tasks.get(title)!, line(text));
});

Then(/^the detail of "([^"]*)" says that its session reads (.*)$/, async ({ world }, title: string, text: string) => {
  await world.nextDetail.open(world.tasks.get(title)!);
  await world.nextDetail.expectSessionLines(line(text));
});

Then('the session of {string} says that it wakes itself in about twelve minutes', async ({ world }, title: string) => {
  await world.next.expectSessionLine(world.tasks.get(title)!, /^wakes itself · next in 1[012]m$/);
});

Then('the tooltip of the session of {string} lists the command, the monitor and the scheduled prompt', async ({ world }, title: string) => {
  const tooltip = await world.next.sessionTooltip(world.tasks.get(title)!);
  expect(tooltip.split('\n')).toEqual([`command: ${backgroundCommand.command}`, `monitor: ${backgroundMonitor.command}`, `scheduled: ${cron.prompt}`]);
});

Then('the tooltip of the session of {string} says that its own background work started it', async ({ world }, title: string) => {
  await expect.poll(() => world.next.sessionTooltip(world.tasks.get(title)!)).toBe('started by its own background work');
});

Then('the role coordinator says that it waits for a command', async ({ world }) => {
  await world.next.expectRoleTooltip('coordinator', /\nwaits for a command · \d+s\n/);
});

Then('the card of {string} on its map has the mark {string}', async ({ world }, title: string, said: string) => {
  const id = world.tasks.get(title)!;
  await world.nextDetail.open(id);
  await world.notesHistory.openTab('Map');
  await world.nextMap.expectMarkRead(id, said);
});

Given('a task {string} with a developer session that ended and a deployer session that runs', async ({ world }, title: string) => {
  await developerSession(world, title);
  await world.project.recordSessionEnd('developer', world.current, 'other');
  await world.project.recordSessionStart('deployer', world.current, world.project.runProcess());
  await world.project.recordTurnStart('deployer', world.current, 'go');
});

Then('the detail lists the session of the developer that ended and the session of the deployer that runs, in the order of the board', async ({ world }) => {
  await world.nextDetail.expectSessionRows([/^developer.*ended/, /^deployer/]);
});

Given('a task {string} with {int} developer sessions that ended and one that runs', async ({ world }, title: string, count: number) => {
  await developerSession(world, title);
  await world.project.recordSessionEnd('developer', world.current, 'other');
  for (let round = 1; round < count; round++) {
    await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
    await world.project.recordSessionEnd('developer', world.current, 'other');
  }
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
  await world.project.recordTurnStart('developer', world.current, 'again');
});

Then('the detail lists {int} sessions of the developer that ended and one that runs', async ({ world }, ended: number) => {
  await world.nextDetail.expectEndedSessionRows(ended);
});
