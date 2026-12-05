import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

export async function developerInTurn(world: World, title: string, at?: string): Promise<void> {
  const clock: Record<string, string> = at ? { ACS_FIXTURE_NOW: at } : {};
  const id = await world.project.createTask(title, { at });
  world.remember(title, id);
  await world.project.moveToStatus(id, 'in-development', { at });
  const pid = world.project.runProcess();
  world.noted.set('developer pid', String(pid));
  await world.project.recordSessionStart('developer', id, pid, clock);
  await world.project.recordTurnStart('developer', id, 'go', clock, 'first-turn');
}

async function history(world: World): Promise<string> {
  return (await world.project.summaries(world.current)).join('\n');
}

const queuedLine = (world: World, text: string) => `a prompt was queued for developer on **${world.current}**: ${text}`;

Given('a task {string} in in-development with a developer session that has started a turn and not stopped', async ({ world }, title: string) => {
  await developerInTurn(world, title);
});

Given("a task {string} in in-development with a developer session that waits for the human's permission", async ({ world }, title: string) => {
  await developerInTurn(world, title);
  await world.project.recordWaiting('developer', world.current);
});

Given('a task {string} in in-development with a developer session that stopped', async ({ world }, title: string) => {
  await developerInTurn(world, title);
  await world.project.recordTurnStop('developer', world.current);
});

Given('a reviewer session of {string} that has started a turn and not stopped', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  const pid = world.project.runProcess();
  await world.project.recordSessionStart('reviewer', id, pid);
  await world.project.recordTurnStart('reviewer', id, 'go', {}, 'review-turn');
});

Given("the developer's session then used a tool", async ({ world }) => {
  await world.project.recordToolUse('developer', world.current, 'Read');
});

Given('a project session of the coordinator', async ({ world }) => {
  await world.project.recordSessionStart('coordinator', '', world.project.runProcess());
});

When('a prompt hook arrives from that session after a stop', async ({ world }) => {
  await world.project.recordTurnStart('coordinator', '', 'go');
  // The coordinator watches, so its first stop with no live wait is refused.
  await world.project.recordTurnStop('coordinator', '');
  await world.project.recordTurnStop('coordinator', '');
  await world.project.recordTurnStart('coordinator', '', 'read the board');
});

Then('the log says the coordinator {string}', async ({ world }, words: string) => {
  const { stdout } = await world.project.acs('log');
  expect(stdout).toContain(`coordinator ${words}: read the board`);
});

Then('no line says {string}', async ({ world }, words: string) => {
  const { stdout } = await world.project.acs('log');
  expect(stdout).not.toContain(words);
});

When("the developer's session reports a prompt {string}", async ({ world }, prompt: string) => {
  world.noted.set('prompt', prompt);
  await world.project.recordTurnStart('developer', world.current, prompt);
});

When("the coordinator sends the task back and the developer's session queues the pointer", async ({ world }) => {
  let finished = false;
  const pending = world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development').finally(() => (finished = true));
  await Promise.all([pending, world.project.confirmWake('developer', world.current, () => finished)]);
});

Then("the task's history says that a prompt was queued for the developer, with that text", async ({ world }) => {
  expect(await history(world)).toContain(queuedLine(world, world.noted.get('prompt')!));
});

Then("the task's history does not say that a prompt was queued for the developer", async ({ world }) => {
  expect(await history(world)).not.toContain(queuedLine(world, world.noted.get('prompt')!));
});

Then("the task's history does not say that the developer started a turn with that text", async ({ world }) => {
  expect(await history(world)).not.toContain(`started a turn on **${world.current}**: ${world.noted.get('prompt')}`);
});

Then("the task's history says that the developer started a turn with that text", async ({ world }) => {
  expect(await history(world)).toContain(`developer started a turn on **${world.current}**: ${world.noted.get('prompt')}`);
});

Then("the developer's session still shows its turn as running", async ({ world }) => {
  const session = (await world.project.show(world.current)).sessions!.find((s) => s.agent === 'developer')!;
  expect(session).toMatchObject({ state: 'started', message: 'go' });
});

Then("the developer's session still shows that it waits for the human", async ({ world }) => {
  const session = (await world.project.show(world.current)).sessions!.find((s) => s.agent === 'developer')!;
  expect(session).toMatchObject({ state: 'waiting' });
});

Then('the action says found and woken', async ({ world }) => {
  expect(await history(world)).toContain('found and woken');
});

Then("the task's history says that the pointer was queued for the developer", async ({ world }) => {
  expect(await history(world)).toContain(queuedLine(world, `${world.current} is now in-development: read acs show ${world.current}`));
});

When("the developer's session reports a permission request for the tool {string}", async ({ world }, tool: string) => {
  await world.project.recordPermissionRequest('developer', world.current, tool);
});

When("the developer's session reports that it waits for a permission", async ({ world }) => {
  await world.project.recordWaiting('developer', world.current);
});

Then("the task's history says that the developer waits for a permission to use {word}", async ({ world }, tool: string) => {
  expect(await history(world)).toContain(`developer waits for a permission to use ${tool} on **${world.current}**`);
});

Then("the task's history says that the developer waits for the approval of its plan", async ({ world }) => {
  expect(await history(world)).toContain(`developer waits for the approval of its plan on **${world.current}**`);
});

Then("the task's history says that the developer waits for an answer to its question", async ({ world }) => {
  expect(await history(world)).toContain(`developer waits for an answer to its question on **${world.current}**`);
});

Then("the task's history holds one waiting line for the developer", async ({ world }) => {
  const lines = (await world.project.summaries(world.current)).filter((line) => line.includes('developer waits'));
  expect(lines).toEqual([expect.stringContaining('waits for a permission to use Bash')]);
});

Given('a project session of the coordinator that has started a turn and not stopped', async ({ world }) => {
  await world.project.recordSessionStart('coordinator', '', world.project.runProcess());
  await world.project.recordTurnStart('coordinator', '', 'go');
});

When('that session reports a permission request for the tool {string}', async ({ world }, tool: string) => {
  await world.project.recordPermissionRequest('coordinator', '', tool);
});

When('that session reports that it waits for a permission', async ({ world }) => {
  await world.project.recordWaiting('coordinator', '');
});

Then("the project's log holds one waiting line for the coordinator", async ({ world }) => {
  const { stdout } = await world.project.acs('log');
  const lines = stdout.split('\n').filter((line) => line.includes('coordinator waits'));
  expect(lines).toEqual([expect.stringContaining('waits for a permission to use Bash')]);
});

Given('a task {string} in in-development with a developer session that is in the tool {string}', async ({ world }, title: string, tool: string) => {
  await developerInTurn(world, title);
  await world.project.recordToolStart('developer', world.current, tool);
});

Given('a task {string} in in-development with a developer session that waits for a permission', async ({ world }, title: string) => {
  await developerInTurn(world, title);
  await world.project.recordPermissionRequest('developer', world.current, 'Bash');
});

When("the developer's session reports that the tool {string} starts", async ({ world }, tool: string) => {
  await world.project.recordToolStart('developer', world.current, tool);
});

When("the developer's session reports that it used the tool {string}", async ({ world }, tool: string) => {
  await world.project.recordToolUse('developer', world.current, tool);
});

When("the developer's session reports that the tool {string} failed", async ({ world }, tool: string) => {
  await world.project.recordToolFailure('developer', world.current, tool);
});

Then("the task's session line says that the developer is in {word}", async ({ world }, tool: string) => {
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toMatch(new RegExp(`session developer: .*, in ${tool} for \\d+s`));
});

Given('a task {string} in in-development with a developer session whose turn failed', async ({ world }, title: string) => {
  await developerInTurn(world, title);
  await world.project.recordTurnFailure('developer', world.current);
});

When("the developer's session reports that its turn failed", async ({ world }) => {
  await world.project.recordTurnFailure('developer', world.current);
});

When("the developer's session reports a prompt {string} as a new turn", async ({ world }, prompt: string) => {
  world.noted.set('prompt', prompt);
  await world.project.recordTurnStart('developer', world.current, prompt, {}, 'second-turn');
});

When("the developer's session reports a prompt {string} in the running turn", async ({ world }, prompt: string) => {
  world.noted.set('prompt', prompt);
  await world.project.recordTurnStart('developer', world.current, prompt, {}, 'first-turn');
});

Then("the task's history says that the developer's turn ended with an error", async ({ world }) => {
  expect(await history(world)).toContain(`developer's turn ended with an error on **${world.current}**: API Error: 400 refused`);
});

Then("the task's history says that the developer's turn was interrupted", async ({ world }) => {
  expect(await history(world)).toContain(`developer's turn was interrupted on **${world.current}**`);
});

Then("the developer's session does not show a turn as running", async ({ world }) => {
  const session = (await world.project.show(world.current)).sessions!.find((s) => s.agent === 'developer')!;
  expect(session).toMatchObject({ state: 'stopped' });
});

export const backgroundCommand = { id: 'c1', type: 'shell', status: 'running', description: 'build', command: 'make build' };
export const backgroundMonitor = { id: 'm1', type: 'monitor', status: 'running', description: 'ticks', command: 'tail -f build.log' };

export async function sessionEndsTurn(world: World, title: string, input: object): Promise<void> {
  await developerInTurn(world, title);
  world.current = world.tasks.get(title)!;
  await world.project.recordTurnStop('developer', world.current, input);
}

// show keeps what `acs show` says about the current task, as text and as JSON.
async function show(world: World): Promise<void> {
  const { stdout } = await world.project.acs('show', world.current);
  world.noted.set('shown text', stdout);
  world.noted.set('shown json', JSON.stringify(await world.project.show(world.current)));
}

function developerBackground(world: World) {
  const shown: Awaited<ReturnType<World['project']['show']>> = JSON.parse(world.noted.get('shown json')!);
  return shown.sessions!.find((s) => s.agent === 'developer')!.background;
}

const shownText = (world: World) => world.noted.get('shown text')!;

Given('a session of {string} whose turn ends with a background command and a monitor running', async ({ world }, title: string) => {
  await sessionEndsTurn(world, title, { background_tasks: [backgroundCommand, backgroundMonitor], session_crons: [] });
});

Given('a session of {string} whose turn ended with a background command running', async ({ world }, title: string) => {
  await sessionEndsTurn(world, title, { background_tasks: [backgroundCommand], session_crons: [] });
});

Given('a session of {string} whose harness reports no background work at the end of a turn', async ({ world }, title: string) => {
  await sessionEndsTurn(world, title, {});
});

When('its next turn ends with nothing running', async ({ world }) => {
  await world.project.recordTurnStart('developer', world.current, 'next', {}, 'second-turn');
  await world.project.recordTurnStop('developer', world.current, { background_tasks: [], session_crons: [] });
  await show(world);
});

When('the human shows {string}', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  await show(world);
});

Then('its session has a background command and a monitor', async ({ world }) => {
  expect(developerBackground(world)).toEqual({
    known: true,
    work: [
      { kind: 'command', id: 'c1', text: 'make build' },
      { kind: 'monitor', id: 'm1', text: 'tail -f build.log' },
    ],
  });
  expect(shownText(world)).toContain('  background: command "make build", monitor "tail -f build.log"');
});

Then('its session has no background work', async ({ world }) => {
  expect(developerBackground(world)).toEqual({ known: true });
  expect(shownText(world)).toContain('  background: none');
});

Then('the background work of its session is not known', async ({ world }) => {
  expect(developerBackground(world)).toEqual({ known: false });
  expect(shownText(world)).toContain('  background: not known');
});

async function developerTurnOrigin(world: World): Promise<string | undefined> {
  const shown = await world.project.show(world.current);
  return shown.sessions!.find((s) => s.agent === 'developer')!.turn_origin;
}

Given('a session of {string} whose background command ended', async ({ world }, title: string) => {
  await sessionEndsTurn(world, title, { background_tasks: [backgroundCommand], session_crons: [] });
});

When('the harness gives the session the report of that command as a prompt', async ({ world }) => {
  const report = `<task-notification>\n<task-id>${backgroundCommand.id}</task-id>\n<status>completed</status>\n</task-notification>`;
  await world.project.recordTurnStart('developer', world.current, report, {}, 'report-turn');
});

When('a prompt with no mark of the harness starts a turn', async ({ world }) => {
  await world.project.recordTurnStart('developer', world.current, 'read the board', {}, 'plain-turn');
});

Then('the turn of the session was started by its background work', async ({ world }) => {
  expect(await developerTurnOrigin(world)).toBe('background');
});

Then('the turn of the session was not started by its background work', async ({ world }) => {
  expect(await history(world)).toContain('read the board');
  expect(['human', 'unknown']).toContain(await developerTurnOrigin(world));
});

const subagent = { id: 'a1', type: 'subagent', status: 'running', agent_type: 'general-purpose' };

const turnEndsWithSubagent = (world: World, title: string) =>
  sessionEndsTurn(world, title, { background_tasks: [subagent], session_crons: [] });

async function developerSession(world: World) {
  return (await world.project.show(world.current)).sessions!.find((s) => s.agent === 'developer')!;
}

Given('a session of {string} whose turn ended with a background subagent running', async ({ world }, title: string) => {
  await turnEndsWithSubagent(world, title);
});

When('the subagent uses a tool', async ({ world }) => {
  await world.project.recordToolStart('developer', world.current, 'Bash', {}, 'sub-call', subagent.id);
});

Then('the turn of the session is still ended, and the session shows that a subagent uses a tool', async ({ world }) => {
  const session = await developerSession(world);
  expect(session).toMatchObject({ state: 'stopped', subagent: { in_tool: 'Bash', in_tool_since: expect.any(String) } });
  expect(session.in_tool).toBeUndefined();
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toMatch(/session developer: .*, a subagent in Bash for \d+s/);
});

Given('a session of {string} whose background subagent used a tool after the turn ended', async ({ world }, title: string) => {
  await turnEndsWithSubagent(world, title);
  await world.project.recordToolStart('developer', world.current, 'Bash', {}, 'sub-call', subagent.id);
  await world.project.recordToolUse('developer', world.current, 'Bash', {}, 'sub-call', subagent.id);
});

When("the harness gives the session the subagent's result as a prompt", async ({ world }) => {
  const report = `<agent-message from="${subagent.id}">\n[Subagent hand-back] done\n</agent-message>`;
  await world.project.recordTurnStart('developer', world.current, report, {}, 'hand-back-turn');
});

Then('a turn of the session starts, and no prompt is queued', async ({ world }) => {
  const log = await history(world);
  expect(log).toContain(`developer started a turn on **${world.current}**: <agent-message from="${subagent.id}">`);
  expect(log).not.toContain('a prompt was queued');
});

Given('the session then waits for a permission', async ({ world }) => {
  await world.project.recordWaiting('developer', world.current);
});

Given('its next turn runs', async ({ world }) => {
  await world.project.recordTurnStart('developer', world.current, 'next', {}, 'second-turn');
  await show(world);
  world.noted.set('background of the next turn', JSON.stringify(developerBackground(world)));
});

// The tool call is the sign of life after which the prompt of a stopped
// session is recorded as queued, not as the start of a turn.
When('a prompt is queued for the session', async ({ world }) => {
  await world.project.recordToolUse('developer', world.current, 'Read');
  await world.project.recordTurnStart('developer', world.current, 'one more thing');
  expect(await history(world)).toContain(queuedLine(world, 'one more thing'));
  await show(world);
});

Then('the background work of its session is marked as from before a turn', async ({ world }) => {
  expect(developerBackground(world)).toEqual({ known: true, before_turn: true, work: [{ kind: 'command', id: 'c1', text: 'make build' }] });
});

Then('the background work of its session is as the next turn left it', async ({ world }) => {
  expect(developerBackground(world)).toEqual(JSON.parse(world.noted.get('background of the next turn')!));
});
