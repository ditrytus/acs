import { cp, mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { createTaskIn, developing, Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { releaseFile, writeAcceptCheck } from '../support/accept-check.ts';
import { exists, supportDir } from '../support/paths.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { seenByCheck, writeScript } from './settings.ts';

export const outcomes = new WeakMap<World, CliOutcome>();

// checkOutcome is the outcome of the latest "When the human runs acs check" of a scenario.
export function checkOutcome(world: World): CliOutcome {
  return outcomes.get(world)!;
}

export async function writeProse(world: World, path: string, text: string): Promise<void> {
  const file = join(world.project.dir, path);
  await mkdir(join(file, '..'), { recursive: true });
  await writeFile(file, `${text}\n`);
}

Given("the developer's note for in-development says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'notes/in-development/developer.md', `Text.\n${text}`);
});

Given("the developer's agent file says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'agents/developer.md', text);
});

Given("the human's note for review says {string}", async ({ world }, text: string) => {
  await writeProse(world, 'notes/review/human.md', text);
});

Given("the project extends a library profile whose developer's agent file names a status no transition reaches", async ({ world }) => {
  const lib = join(world.project.dir, 'lib');
  await mkdir(lib, { recursive: true });
  await cp(join(supportDir, 'profile.yaml'), join(lib, 'profile.yaml'));
  for (const sub of ['checks', 'triggers']) await cp(join(supportDir, sub), join(lib, sub), { recursive: true });
  await mkdir(join(lib, 'agents'), { recursive: true });
  await writeFile(join(lib, 'agents', 'developer.md'), 'You are the developer.\nacs move $ACS_TASK nowhere\n');
  await writeFile(join(world.project.dir, 'profile.yaml'), 'profile: e2e-lib\nextends: lib/profile.yaml\n');
});

When('the human runs acs check', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('it refuses', async ({ world }) => {
  expect(outcomes.get(world)!.code).not.toBe(0);
});

Then('it passes', async ({ world }) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.stdout + outcome.stderr).not.toContain('acs move');
  expect(outcome.code).toBe(0);
});

Then('the output names the note file, its line, the developer, done and the statuses it may reach', async ({ world }) => {
  const out = outcomes.get(world)!.stdout;
  expect(out).toContain(`notes/in-development/developer.md:2:`);
  expect(out).toContain('the developer has no transition to done');
  expect(out).toContain('from in-development it may move to in-review, review');
});

Then('the output names the library file by its path', async ({ world }) => {
  const out = outcomes.get(world)!.stdout;
  expect(out).toContain('lib/agents/developer.md:2:');
  expect(out).toContain('nowhere');
});

Given('a project whose profile gives a transition a check script that is not there', async ({ world }) => {
  await world.project.replaceInProfile('checks/pass.sh', 'checks/gone.sh');
});

Given("a project that extends a library, and overrides one of its transitions with a check path that exists only in the library's folder", async ({ world }) => {
  const lib = join(world.project.dir, 'lib');
  await mkdir(lib, { recursive: true });
  await cp(join(supportDir, 'profile.yaml'), join(lib, 'profile.yaml'));
  for (const sub of ['checks', 'triggers', 'agents']) await cp(join(supportDir, sub), join(lib, sub), { recursive: true });
  await cp(join(supportDir, 'checks', 'pass.sh'), join(lib, 'checks', 'only-library.sh'));
  await writeFile(
    join(world.project.dir, 'profile.yaml'),
    `profile: e2e-lib
extends: lib/profile.yaml
workflows:
  delivery:
    transitions:
      accept: {validate: [{check: checks/only-library.sh}]}
`,
  );
});

Given('a project whose profile names a probe and an action script that are not there', async ({ world }) => {
  await world.project.replaceInProfile('triggers/never.sh', 'triggers/gone.sh');
  await world.project.replaceInProfile('triggers:\n', 'actions:\n  announce: {run: actions/gone.sh}\ntriggers:\n');
});

When('the human runs the check', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('the check fails and names the transition, the script and where it looked', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/transition accept of workflow delivery: check checks\/gone\.sh not found at \/\S+\/checks\/gone\.sh\n/);
});

Then('the check fails and names that transition', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/transition accept of workflow delivery: check checks\/only-library\.sh not found at \/\S+\/checks\/only-library\.sh\n/);
});

Then('the check names both', async ({ world }) => {
  const { code, stdout } = checkOutcome(world);
  expect(code).toBe(1);
  expect(stdout).toMatch(/trigger pr-merged: probe triggers\/gone\.sh not found at \/\S+\/triggers\/gone\.sh\n/);
  expect(stdout).toMatch(/action announce: script actions\/gone\.sh not found at \/\S+\/actions\/gone\.sh\n/);
});

Then('the check passes', async ({ world }) => {
  expect(checkOutcome(world).code).toBe(0);
});

const staleSessionRecord = 'prompts/sessions/session-developer-E-1.json';
const staleWaitRecord = 'prompts/waits/session-gone.json';

// leaveStaleRecords leaves the record of a session that already ended, and
// the record of a wait whose process is gone.
async function leaveStaleRecords(world: World): Promise<void> {
  await world.project.acs('create', '--title', 'stale', '--type', 'feature');
  await world.project.recordSessionStart('developer', 'E-1', 0);
  await world.project.recordSessionEnd('developer', 'E-1', 'other');
  await writeProse(world, staleSessionRecord, JSON.stringify({ agent: 'developer', board: world.project.dir, task: 'E-1', name: 'e2e' }));
  // A pid past the range of any process table.
  await writeProse(world, staleWaitRecord, JSON.stringify({
    project: 'e2e', agent: 'coordinator', session: 'session-gone', pid: 999999999, started: '2020-01-01T00:00:00Z',
  }));
}

Given('a fixture board with a stale session record and a stale wait record', async ({ world }) => {
  await leaveStaleRecords(world);
});

Given('a board that is not a fixture, with a stale session record and a stale wait record', async ({ world }) => {
  await leaveStaleRecords(world);
  await world.project.unmarkFixture();
});

When('a development build checks the board', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

function expectRecordWarnings(world: World, verdict: (kind: string) => string): void {
  const { code, stderr } = checkOutcome(world);
  expect(code).toBe(0);
  expect(stderr).toContain(`${staleSessionRecord}: ${verdict('session')}`);
  expect(stderr).toContain(`${staleWaitRecord}: ${verdict('wait')}`);
}

Then('the check names both records and says that it left them in place', async ({ world }) => {
  expectRecordWarnings(world, (kind) =>
    `stale ${kind} record left in place (a development build removes nothing from a board that is not a fixture)`);
});

Then('the check says that it removed both records', async ({ world }) => {
  expectRecordWarnings(world, (kind) => `stale ${kind} record removed`);
});

Then('both records are still there', async ({ world }) => {
  expect(await exists(join(world.project.dir, staleSessionRecord))).toBe(true);
  expect(await exists(join(world.project.dir, staleWaitRecord))).toBe(true);
});

Then('neither record is there', async ({ world }) => {
  expect(await exists(join(world.project.dir, staleSessionRecord))).toBe(false);
  expect(await exists(join(world.project.dir, staleWaitRecord))).toBe(false);
});

// leaveResumedSession records a session that ended and then started again
// under the same ID. The second start writes its record.
async function leaveResumedSession(world: World): Promise<void> {
  await world.project.acs('create', '--title', 'resumed', '--type', 'feature');
  await world.project.recordSessionStart('developer', 'E-1', 0);
  await world.project.recordSessionEnd('developer', 'E-1', 'other');
  await world.project.recordSessionResume('developer', 'E-1');
}

Given('a fixture board with the record of a session that ended and then started again under the same id', async ({ world }) => {
  await leaveResumedSession(world);
});

Given('a fixture board with the record of a session that ended, started again and ended again', async ({ world }) => {
  await leaveResumedSession(world);
  await world.project.recordSessionEnd('developer', 'E-1', 'other');
  // The end removes the record. Write it again, as a session that died before its end leaves it.
  await writeProse(world, staleSessionRecord, JSON.stringify({ agent: 'developer', board: world.project.dir, task: 'E-1', name: 'e2e' }));
});

When('acs check runs', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('the session record is still there', async ({ world }) => {
  expect(await exists(join(world.project.dir, staleSessionRecord))).toBe(true);
});

Then('the check names no stale session record', async ({ world }) => {
  const { code, stderr } = checkOutcome(world);
  expect(code).toBe(0);
  expect(stderr).not.toContain('stale session record');
});

Then('the session record is gone', async ({ world }) => {
  expect(await exists(join(world.project.dir, staleSessionRecord))).toBe(false);
});

Then('the check names it as stale', async ({ world }) => {
  const { code, stderr } = checkOutcome(world);
  expect(code).toBe(0);
  expect(stderr).toContain(`${staleSessionRecord}: stale session record removed`);
});

// waitingCheck makes script the check of the human's move accept, and puts a
// task in review for that move.
async function waitingCheck(world: World, script: string): Promise<void> {
  await developing(world, 'queued');
  await world.project.acs('move', world.current, 'review');
  await writeAcceptCheck(world.project.dir, script);
}

Given('a check that waits for its turn longer than the time limit of a check', async ({ world }) => {
  await waitingCheck(world, 'echo 4 >"$ACS_CHECK_WAIT_FILE"\nsleep 4');
});

Given('a check that says it waited more than 2 hours for its turn', async ({ world }) => {
  await waitingCheck(world, 'echo 7201 >"$ACS_CHECK_WAIT_FILE"\nsleep 60');
});

When('the human makes the move that runs the check', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acsWithEnv({ ACS_FIXTURE_CHECK_LIMIT: '3s' }, 'move', world.current, 'done')));
});

Then('the move is made', async ({ world }) => {
  expect(checkOutcome(world).code, checkOutcome(world).stderr).toBe(0);
  expect((await world.project.show(world.current)).status).toBe('done');
});

Then('the move is refused because the check waited too long for its turn', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain('waited too long for its turn');
  expect(outcome.stderr).not.toContain('the time limit ended it');
  expect((await world.project.show(world.current)).status).toBe('review');
});

const recordActorScript = '#!/bin/sh\nprintf %s "${ACS_ACTOR-}" > "$ACS_BOARD/check-actor.txt"\nprintf %s "${ACS_AGENT-}" > "$ACS_BOARD/check-agent.txt"\n';
const mergedMove = 'merged:     {from: human-review, to: done, on: pr-merged';

Given('the hand-over has a check that records the actor it sees', async ({ world }) => {
  await writeScript(world, 'checks/rec-actor.sh', recordActorScript);
  await world.project.validateHandOver('{check: checks/rec-actor.sh}');
});

Given('a task {string} in human-review with a move that fires when its PR is merged', async ({ world }, title: string) => {
  await createTaskIn(world, title, 'human-review');
  await writeScript(world, 'triggers/merged.sh', '#!/bin/sh\ntest -e "$ACS_BOARD/merged"\n');
  await world.project.replaceInProfile('pr-merged: {probe: triggers/never.sh}', 'pr-merged: {probe: triggers/merged.sh}');
  const block = 'block:      {from: in-development, to: blocked, restrict: [coordinator, human]}';
  await world.project.replaceInProfile(block, `${block}\n      ${mergedMove}}`);
});

Given('that move has a check that records the actor and the agent it sees', async ({ world }) => {
  await writeScript(world, 'checks/rec-actor.sh', recordActorScript);
  await world.project.replaceInProfile(mergedMove, `${mergedMove}, validate: [{check: checks/rec-actor.sh}]`);
});

When('the PR is merged and the coordinator polls', async ({ world }) => {
  await writeFile(join(world.project.dir, 'merged'), '');
  await world.project.acsAs('coordinator', '', 'poll');
  expect((await world.project.show(world.current)).status).toBe('done');
});

Then('the check saw the actor {string}', async ({ world }, actor: string) => {
  expect(await seenByCheck(world, 'actor')).toBe(actor);
});

Then('the check saw the actor of the human', async ({ world }) => {
  expect(await seenByCheck(world, 'actor')).toBe('human');
});

Then('the check saw the actor of the system', async ({ world }) => {
  expect(await seenByCheck(world, 'actor')).toBe('system');
});

// heldScript takes 2 seconds and then ends only after the note of the scenario
// is written. It gives up after 20 seconds, so a note that waits for the script
// is in the log after it and the move is refused. A check and an action run it.
const heldScript = `#!/bin/sh
: > "$ACS_BOARD/held-started"
sleep 2
i=0
while [ ! -e "${releaseFile('$ACS_BOARD')}" ]; do
  i=$((i + 1))
  [ "$i" -le 400 ] || exit 1
  sleep 0.05
done
`;

const pendingMoves = new WeakMap<World, Promise<CliOutcome>>();

// addHeldClose writes heldScript to path and adds the move close, from
// in-development to done, which runs it as guard says.
async function addHeldClose(world: World, path: string, guard: string): Promise<void> {
  await writeScript(world, path, heldScript);
  const block = 'block:      {from: in-development, to: blocked, restrict: [coordinator, human]}';
  await world.project.replaceInProfile(block, `${block}\n      close:      {from: in-development, to: done, restrict: [coordinator], ${guard}}`);
}

Given('a task {string} whose move to done runs a check that takes 2 seconds', async ({ world }, title: string) => {
  await addHeldClose(world, 'checks/held.sh', 'validate: [{check: checks/held.sh}]');
  await createTaskIn(world, title, 'in-development');
});

Given('a task {string} whose move to done runs an action that takes 2 seconds', async ({ world }, title: string) => {
  await addHeldClose(world, 'actions/held.sh', 'actions: [held]');
  await world.project.replaceInProfile('workflows:\n', 'actions:\n  held: {run: actions/held.sh}\nworkflows:\n');
  await createTaskIn(world, title, 'in-development');
});

When('the coordinator moves {string} to done', async ({ world }, title: string) => {
  pendingMoves.set(world, outcomeOf(world.project.acsAs('coordinator', '', 'move', world.tasks.get(title)!, 'done')));
});

When(/^the coordinator writes a note on "([^"]*)" while the (?:check|action) runs$/, async ({ world }, title: string) => {
  await expect.poll(() => exists(join(world.project.dir, 'held-started')), { timeout: 20_000 }).toBe(true);
  await world.project.acsAs('coordinator', '', 'note', world.tasks.get(title)!, 'written while the script ran');
  await writeFile(releaseFile(world.project.dir), '');
  const move = await pendingMoves.get(world)!;
  expect(move.code, move.stderr).toBe(0);
});

Then('the note is in the log before the move', async ({ world }) => {
  const events = await world.project.history(world.current);
  const note = events.findIndex((event) => event.type.endsWith('task.noted'));
  const move = events.findIndex((event) => event.type.endsWith('task.moved') && event.data?.to === 'done');
  expect(note).toBeGreaterThanOrEqual(0);
  expect(move).toBeGreaterThan(note);
});

Then('{string} is done', async ({ world }, title: string) => {
  expect((await world.project.show(world.tasks.get(title)!)).status).toBe('done');
});
