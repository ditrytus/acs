import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { minutesAgo } from './next.ts';

// The roles beside the coordinator of a project with nine of them, in the order
// of the header.
const others = ['architect', 'auditor', 'gardener', 'librarian', 'planner', 'releaser', 'scribe', 'watcher'];

async function declare(world: World, roles: string[]): Promise<void> {
  const lines = roles.map((role) => `  ${role}: {model: opus, scope: project}\n`).join('');
  await world.project.replaceInProfile('task_types:', `${lines}task_types:`);
}

// start records a session of a project role that started a turn, whose last
// sign of life is ago minutes old.
async function start(world: World, role: string, ago = 0): Promise<void> {
  const clock: Record<string, string> = ago ? { ACS_FIXTURE_NOW: minutesAgo(ago) } : {};
  await world.project.recordSessionStart(role, '', world.project.runProcess(), clock);
  await world.project.recordTurnStart(role, '', 'go', clock, 'turn-1');
}

// declareNineRoles gives the project nine roles with project scope.
export async function declareNineRoles(world: World): Promise<void> {
  await declare(world, others);
}

async function openAndWait(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
}

// How many minutes ago all the events of the resumed coordinator session happened.
const RESUMED_AGO = 3;

Given('a project whose coordinator session was started and then resumed by acs', async ({ world }) => {
  await world.project.useFakeCmux();
  const time = minutesAgo(RESUMED_AGO);
  const start = () => world.project.acsAt(time, 'start', 'coordinator');
  await world.project.resumeByAcs('coordinator', '', start, start, { ACS_FIXTURE_NOW: time });
});

Given('the coordinator works on a turn', async ({ world }) => {
  await world.project.recordTurnStart('coordinator', '', 'go', {}, 'turn-1');
});

Given("the coordinator's session reported activity a minute ago", async ({ world }) => {
  await world.project.recordToolUse('coordinator', '', 'Bash', { ACS_FIXTURE_NOW: minutesAgo(1) });
});

Then('the header shows the coordinator as working, not as starting', async ({ world }) => {
  await world.next.expectRoleMark('coordinator', 'working');
});

Then("the coordinator's sign of life is a minute old", async ({ world }) => {
  await world.next.expectRoleSignAge('coordinator', '1m');
});

Given('a project with a coordinator session and an architect session', async ({ world }) => {
  await declare(world, ['architect']);
  await start(world, 'coordinator');
  await start(world, 'architect');
});

Given('a project with a coordinator session whose last tool use is a few seconds old', async ({ world }) => {
  await start(world, 'coordinator');
  await world.project.recordToolUse('coordinator', '', 'Bash');
});

Given('a project with a coordinator session in a turn, whose last sign of life is ten minutes old', async ({ world }) => {
  await start(world, 'coordinator', 10);
});

Given('a project with a coordinator session that waits for a permission', async ({ world }) => {
  await start(world, 'coordinator');
  await world.project.recordWaiting('coordinator', '');
});

Given('a project with a coordinator session and a role librarian with no session', async ({ world }) => {
  await declare(world, ['librarian']);
  await start(world, 'coordinator');
});

Given('a project with nine roles', async ({ world }) => {
  await declareNineRoles(world);
});

Given('a project with nine roles, where the last one waits for a permission', async ({ world }) => {
  await declareNineRoles(world);
  await start(world, 'watcher');
  await world.project.recordWaiting('watcher', '');
});

Given('a project with a coordinator session that can be put in front', async ({ world }) => {
  await start(world, 'coordinator');
  await world.next.serveFocusableRoles();
});

Given('a project with a coordinator session, and the new dashboard is open', async ({ world }) => {
  await start(world, 'coordinator');
  await openAndWait(world);
  await world.next.expectRoleMark('coordinator', 'working');
});

Given('the new dashboard is open in a narrow window', async ({ world }) => {
  await world.next.resizeTo(600);
  await openAndWait(world);
});

Given('the new dashboard is open in a window {int} pixels wide', async ({ world }, width: number) => {
  await world.next.resizeTo(width);
  await openAndWait(world);
});

Given('the new dashboard is open in a very narrow window', async ({ world }) => {
  await world.next.resizeTo(360);
  await openAndWait(world);
});

Then('the item {string} of the roles shows whole', async ({ world }, label: string) => {
  await world.next.expectMoreWhole(label);
});

When('the human presses the item {string} of the roles', async ({ world }, label: string) => {
  await world.next.pressMoreRoles(label);
});

When('the human presses the role coordinator', async ({ world }) => {
  await world.next.pressRole('coordinator');
});

When('the coordinator session waits for a permission', async ({ world }) => {
  await world.project.recordWaiting('coordinator', '');
});

Then('the header has the role coordinator and the role architect, each with a mark', async ({ world }) => {
  for (const role of ['coordinator', 'architect']) await world.next.expectRoleHasMark(role);
});

Then('the role {word} has the mark of a session that works', async ({ world }, role: string) => {
  await world.next.expectRoleMark(role, 'working');
});

Then('the role {word} has the mark of a session with no sign', async ({ world }, role: string) => {
  await world.next.expectRoleMark(role, 'unknown');
});

Then('the role {word} has the mark of a session that waits in its window', async ({ world }, role: string) => {
  await world.next.expectRoleMark(role, 'waiting');
});

Then('the role {word} has the mark of no session', async ({ world }, role: string) => {
  await world.next.expectRoleMark(role, 'none');
});

Then('the role {word} has the mark {string}', async ({ world }, role: string, said: string) => {
  await world.next.expectRoleMarkRead(role, said);
});

Then('the header shows four roles and {string}', async ({ world }, label: string) => {
  await world.next.expectFolded(4, label);
});

Then('the item {string} of the roles has the mark of a session that waits in its window', async ({ world }, label: string) => {
  await world.next.expectMoreMark(label, 'waiting');
});

Then('the list of hidden roles shows {int} roles', async ({ world }, count: number) => {
  await world.next.expectHiddenRoles(count);
});

Then("the board is asked to put the coordinator's window in front", async ({ world }) => {
  await world.next.expectFocusAsked({ agent: 'coordinator' });
});

Then('the header is as high as with no role, and shows the state of the board', async ({ world }) => {
  await world.next.expectHeaderFits();
});
