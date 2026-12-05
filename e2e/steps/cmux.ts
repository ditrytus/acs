import { expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';
import { projectEmoji, projectName, type FakeWorkspace } from '../support/project.ts';

// fill puts the task's id and emoji and the project's name into the text of
// a step.
async function fill(world: World, text: string): Promise<string> {
  let out = text.replaceAll('<id>', world.current).replaceAll('<project name>', projectName);
  if (out.includes('<emoji>')) out = out.replaceAll('<emoji>', (await world.project.show(world.current)).emoji!);
  return out;
}

// taskWorkspaces are the workspaces of cmux that carry the task's id in
// their title, in the new shape or in the old one.
async function taskWorkspaces(world: World): Promise<FakeWorkspace[]> {
  const { workspaces } = await world.project.fakeCmux();
  return workspaces.filter((w) => w.title === world.current || w.title.endsWith(` ${world.current}`) || w.title.startsWith(`${world.current} `));
}

const tabNames = (workspace: FakeWorkspace) => workspace.surfaces.map((s) => s.title);

// workspaceTitled returns the workspace of cmux with a title, and remembers it
// as "that workspace".
async function workspaceTitled(world: World, title: string): Promise<FakeWorkspace | undefined> {
  const found = (await world.project.fakeCmux()).workspaces.find((w) => w.title === title);
  if (found) world.noted.set('workspace', found.ref);
  return found;
}

async function thatWorkspace(world: World): Promise<FakeWorkspace> {
  const ref = world.noted.get('workspace')!;
  const found = (await world.project.fakeCmux()).workspaces.find((w) => w.ref === ref);
  expect(found, `workspace ${ref}`).toBeDefined();
  return found!;
}

// rememberTabs notes the tabs of the task before a step closes some of them.
async function rememberTabs(world: World): Promise<void> {
  const tabs: Record<string, string[]> = {};
  for (const w of await taskWorkspaces(world)) for (const s of w.surfaces) (tabs[s.title] ??= []).push(s.ref);
  world.noted.set('tabs', JSON.stringify(tabs));
}

// startTask starts a task of the given type. A session task starts in new; a feature
// task, whose workflow has the interrupt statuses, is released to new first.
export async function startTask(world: World, title: string, labels: string[] = [], type: 'session' | 'feature' = 'session'): Promise<void> {
  const id = await world.project.createTask(title, { type, labels });
  world.remember(title, id);
  if (type === 'feature') await world.project.acs('move', id, 'new');
  await world.project.acsAs('coordinator', id, 'move', id, 'in-development');
}

// liveSession makes the session of agent on the task one that is alive.
export async function liveSession(world: World, agent: string): Promise<void> {
  const pid = world.project.runProcess();
  world.noted.set(`${agent} pid`, String(pid));
  await world.project.recordSessionStart(agent, world.current, pid);
  await world.project.recordTurnStart(agent, world.current, 'go');
}

// endSession makes the session of agent on the task one whose process is
// gone.
async function endSession(world: World, agent: string): Promise<void> {
  const pid = world.project.runProcess();
  await world.project.recordSessionStart(agent, world.current, pid);
  await world.project.killProcess(pid);
}

// reopenSession makes the session of agent on the task one whose process is
// gone, and spawns it again: acs closes the old one, and the new one runs
// the process pid.
async function reopenSession(world: World, agent: string, gone: number, pid: number): Promise<void> {
  await world.project.killProcess(gone);
  let finished = false;
  const before = await world.project.lastSequence();
  const pending = world.project.acsAs('coordinator', world.current, 'spawn', world.current).finally(() => (finished = true));
  await Promise.all([pending, world.project.confirmStart(agent, world.current, before, () => finished, pid)]);
}

Given('a fixture project with the e2e profile, backend cmux and a fake cmux', async ({ world }) => {
  await world.project.useFakeCmux();
});

Given("the project's emoji is {word}", async ({ world }, emoji: string) => {
  expect(emoji).toBe(projectEmoji);
});

Given('a task {string} in in-development with a developer session whose process is gone', async ({ world }, title: string) => {
  await startTask(world, title);
  await endSession(world, 'developer');
});

Given('a task {string} in in-development with a developer session that is alive', async ({ world }, title: string) => {
  await startTask(world, title);
  await liveSession(world, 'developer');
});

Given('a task {string} in in-development with a developer session that is alive and waits for a permission', async ({ world }, title: string) => {
  await startTask(world, title);
  await liveSession(world, 'developer');
  await world.project.recordPermissionRequest('developer', world.current, 'Bash');
});

When("the developer session's process is killed", async ({ world }) => {
  await world.dashboard.expectChipSessionText(world.current, /^developer · (running|waits)\b/);
  await world.project.killProcess(Number(world.noted.get('developer pid')));
});

Given('a task in awaiting-decision whose owner has a live session', async ({ world }) => {
  await world.project.useFakeCmux();
  await startTask(world, 'Waiting', [], 'feature');
  await liveSession(world, 'developer');
  await world.project.acsAs('developer', world.current, 'ask', world.current, 'Which colour?');
});

// The answer ends only when the woken session starts a turn, so the step
// starts that turn while acs answer runs.
When('the human answers the question', async ({ world }) => {
  const before = (await world.project.cmuxCalls()).filter(([command]) => command === 'send').length;
  let finished = false;
  const pending = world.project.acs('answer', world.current, 'Blue.').finally(() => (finished = true));
  await Promise.all([pending, world.project.confirmWake('developer', world.current, () => finished, before)]);
});

Given('the fake cmux will fail the next send', async ({ world }) => {
  await world.project.editFakeCmux((state) => {
    state.failNext = { command: 'send', message: 'Surface not found' };
  });
});

When('the coordinator answers the question', async ({ world }) => {
  const { stdout } = await world.project.acsAs('coordinator', world.current, 'answer', world.current, 'Blue.');
  world.noted.set('said', stdout);
});

When('the coordinator moves the task back to in-development', async ({ world }) => {
  const { stdout } = await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development');
  world.noted.set('said', stdout);
});

Then("the command says the wake of the developer's session failed", async ({ world }) => {
  expect(world.noted.get('said')).toMatch(
    new RegExp(`${world.current}: wake failed: .*Surface not found.*; send the developer's session \\(\\S+\\) a pointer`),
  );
});

Then("the owner's session is woken by the move", async ({ world }) => {
  const sends = (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
  expect(sends.map((call) => call.at(-1))).toContain(`${world.current} is now in-development: read acs show ${world.current}`);
  expect((await world.project.summaries(world.current)).join('\n')).toContain('found and woken');
});

Given('a reviewer session on the same task that is alive', async ({ world }) => {
  await world.project.acs('move', world.current, 'in-review');
  await liveSession(world, 'reviewer');
});

Given('a task {string} in in-review with a reviewer session that is alive', async ({ world }, title: string) => {
  await startTask(world, title);
  await world.project.acs('move', world.current, 'in-review');
  await liveSession(world, 'reviewer');
});

Given('a developer session on the same task that is alive', async ({ world }) => {
  await liveSession(world, 'developer');
});

Given("the send-back transition closes the task's sessions and spawns the developer", async ({ world }) => {
  await world.project.makeSendBackCloseSessions();
});

Given('a task {string} in rollout with a deployer session and a closed developer session', async ({ world }, title: string) => {
  await startTask(world, title);
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'rollout');
});

Given('cmux has a workspace titled {string} for it, in the old shape', async ({ world }, title: string) => {
  const oldTitle = await fill(world, title);
  const before = await taskWorkspaces(world);
  expect(before).toHaveLength(1);
  world.noted.set('old workspace', before[0].ref);
  await world.project.editFakeCmux((state) => {
    const w = state.workspaces.find((x) => x.ref === before[0].ref)!;
    w.title = oldTitle;
    w.description = '';
  });
});

Given("cmux has a second tab named {string} in the task's workspace", async ({ world }, name: string) => {
  const [workspace] = await taskWorkspaces(world);
  await world.project.editFakeCmux((state) => {
    state.workspaces.find((x) => x.ref === workspace.ref)!.surfaces.push({ ref: 'surface:9999', title: name, command: '', selected: false, screen: '' });
  });
});

When('the coordinator starts the task', async ({ world }) => {
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development');
});

Given('the fake cmux will answer {string} to the next new-surface on the task\'s workspace', async ({ world }, message: string) => {
  await world.project.editFakeCmux((state) => {
    state.failNext = { command: 'new-surface', message };
  });
});

When('the task is handed over and a reviewer session starts', async ({ world }) => {
  await world.project.acs('move', world.current, 'in-review');
});

When('the coordinator runs acs spawn on the task', async ({ world }) => {
  await rememberTabs(world);
  let finished = false;
  const before = await world.project.lastSequence();
  const pending = world.project.acsAs('coordinator', world.current, 'spawn', world.current).finally(() => (finished = true));
  const [{ stdout, stderr }] = await Promise.all([pending, world.project.confirmStart('developer', world.current, before, () => finished)]);
  world.noted.set('output', stdout + stderr);
});

Given('the fake cmux lists a closed surface once more after its close', async ({ world }) => {
  await world.project.editFakeCmux((state) => {
    state.relistClosed = true;
  });
});

Then('both tabs are recorded closed and the move happened', async ({ world }) => {
  const summaries = await world.project.summaries(world.current);
  const closed = summaries.filter((line) => line.includes('closed a session'));
  expect(closed.length - Number(world.noted.get('closed before'))).toBe(2);
  expect(summaries.join('\n')).not.toContain('invalid_state');
  expect(summaries.join('\n')).toMatch(/moved .* → done/);
});

When('the coordinator finishes the task', async ({ world }) => {
  await rememberTabs(world);
  const live = JSON.parse(world.noted.get('live sessions') ?? '[]') as string[];
  if (live.length === 0) {
    await world.project.acsAs('coordinator', world.current, 'move', world.current, 'done');
    return;
  }
  const tabs: Record<string, string[]> = JSON.parse(world.noted.get('tabs')!);
  const closedBefore = (await world.project.summaries(world.current)).filter((line) => line.includes('closed a session')).length;
  world.noted.set('closed before', String(closedBefore));
  const sendsBefore = (await world.project.cmuxCalls()).filter(([command]) => command === 'send').length;
  let finished = false;
  const pending = world.project.acsAs('coordinator', world.current, 'move', world.current, 'done').finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoffs(live, tabs, world.current, sendsBefore, () => finished)]);
});

When('the reviewer sends the task back', async ({ world }) => {
  await rememberTabs(world);
  let finished = false;
  const pending = world.project.acsAsSession('reviewer', world.current, 'move', world.current, 'in-development').finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoff('developer', world.current, () => finished)]);
});

When('the human runs acs start', async ({ world }) => {
  await world.project.acs('start', 'coordinator');
});

When('the human runs acs up', async ({ world }) => {
  const { stdout } = await world.project.acs('up');
  world.noted.set('up', stdout);
});

When("the human edits the task's title to {string} with the CLI", async ({ world }, title: string) => {
  await world.project.acs('edit', world.current, '--title', title);
});

When('the coordinator wakes the developer by sending the task back', async ({ world }) => {
  let finished = false;
  const pending = world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development').finally(() => (finished = true));
  const delivered = world.project.confirmWake('developer', world.current, () => finished);
  await Promise.all([pending, delivered]);
});

Then('cmux has a workspace titled {string} with the description {string} in the project\'s group', async ({ world }, title: string, description: string) => {
  const workspace = await workspaceTitled(world, await fill(world, title));
  expect(workspace, 'a workspace with that title').toBeDefined();
  expect(workspace!.description).toBe(description);
  const group = (await world.project.fakeCmux()).groups.find((g) => g.name === projectName)!;
  expect(group.members).toContain(workspace!.ref);
});

Then('cmux has a workspace titled {string} in the project\'s group', async ({ world }, title: string) => {
  const workspace = await workspaceTitled(world, await fill(world, title));
  expect(workspace, 'a workspace with that title').toBeDefined();
  const group = (await world.project.fakeCmux()).groups.find((g) => g.name === projectName)!;
  expect(group.members).toContain(workspace!.ref);
});

Then('that workspace has one tab named {string}', async ({ world }, name: string) => {
  expect(tabNames(await thatWorkspace(world))).toEqual([name]);
});

Then('it has a tab named {string}', async ({ world }, name: string) => {
  expect(tabNames(await thatWorkspace(world))).toContain(name);
});

Then('that workspace has the tabs {string} and {string}', async ({ world }, first: string, second: string) => {
  expect(tabNames(await thatWorkspace(world))).toEqual([first, second]);
});

Then("the tab's command changes to the task's working directory before it runs the launcher", async ({ world }) => {
  const [tab] = (await thatWorkspace(world)).surfaces;
  expect(tab.command).toMatch(new RegExp(`^cd '${world.project.dir}' && sh '[^']+\\.sh'$`));
});

Then('cmux has one workspace for the task', async ({ world }) => {
  expect(await taskWorkspaces(world)).toHaveLength(1);
});

Then('cmux still has one workspace for the task', async ({ world }) => {
  expect(await taskWorkspaces(world)).toHaveLength(1);
});

Then("the reviewer's session runs in a new workspace of the task with one tab", async ({ world }) => {
  const workspaces = await taskWorkspaces(world);
  expect(workspaces).toHaveLength(1);
  expect(tabNames(workspaces[0])).toEqual(['reviewer']);
});

Then('cmux has no workspace for the task', async ({ world }) => {
  expect(await taskWorkspaces(world)).toHaveLength(0);
});

Then('it has the tabs {string} and {string} in that order', async ({ world }, first: string, second: string) => {
  const [workspace] = await taskWorkspaces(world);
  expect(tabNames(workspace)).toEqual([first, second]);
});

Then('the {string} tab was closed and a new {string} tab opened', async ({ world }, closed: string, opened: string) => {
  const before: string[] = JSON.parse(world.noted.get('tabs')!)[closed];
  const now = (await taskWorkspaces(world)).flatMap((w) => w.surfaces);
  expect(now.filter((s) => before.includes(s.ref))).toEqual([]);
  expect(now.filter((s) => s.title === opened)).toHaveLength(1);
});

Then('the {string} tab was closed', async ({ world }, name: string) => {
  const before: string[] = JSON.parse(world.noted.get('tabs')!)[name];
  expect(before).toHaveLength(1);
  const now = (await world.project.fakeCmux()).workspaces.flatMap((w) => w.surfaces);
  expect(now.map((s) => s.ref)).not.toContain(before[0]);
});

Then("a new developer session runs in a new tab of the task's workspace", async ({ world }) => {
  const before: string[] = JSON.parse(world.noted.get('tabs')!).developer;
  const workspaces = await taskWorkspaces(world);
  expect(workspaces).toHaveLength(1);
  const developers = workspaces[0].surfaces.filter((s) => s.title === 'developer');
  expect(developers).toHaveLength(1);
  expect(before).not.toContain(developers[0].ref);
});

Then("the history says the developer's session was started, not found", async ({ world }) => {
  const spawns = (await world.project.summaries(world.current)).filter((line) => line.includes('agent.spawn'));
  expect(spawns.at(-1)).toMatch(/agent\.spawn` passed \([^)]*\): started /);
});

Then("the developer's old tab was closed", async ({ world }) => {
  const before: string[] = JSON.parse(world.noted.get('tabs')!).developer;
  expect(before).toHaveLength(1);
  const now = (await world.project.fakeCmux()).workspaces.flatMap((w) => w.surfaces);
  expect(now.map((s) => s.ref)).not.toContain(before[0]);
});

Then('acs spawn says {string}', async ({ world }, text: string) => {
  expect(world.noted.get('output')).toContain(text);
});

Then("the task's workspace has the description {string}", async ({ world }, description: string) => {
  const [workspace] = await taskWorkspaces(world);
  expect(workspace.description).toBe(description);
});

Then('the old workspace was closed', async ({ world }) => {
  const { workspaces } = await world.project.fakeCmux();
  expect(workspaces.map((w) => w.ref)).not.toContain(world.noted.get('old workspace'));
});

Then('cmux has a workspace titled {string} with a {string} tab', async ({ world }, title: string, tab: string) => {
  const workspace = await workspaceTitled(world, await fill(world, title));
  expect(workspace, 'a workspace with that title').toBeDefined();
  expect(tabNames(workspace!)).toContain(tab);
});

Then('no workspace was closed', async ({ world }) => {
  const closes = (await world.project.cmuxCalls()).filter(([command]) => command.startsWith('close-'));
  expect(closes).toEqual([]);
});

Then("acs show says that the developer session's process is gone", async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toMatch(/^session developer: .*, its process is gone/m);
  const json = await world.project.acs('show', world.current, '-o', 'json');
  expect(JSON.parse(json.stdout).sessions).toContainEqual(expect.objectContaining({ agent: 'developer', process_gone: true }));
});

Then('acs up says the session is alive', async ({ world }) => {
  expect(world.noted.get('up')).toMatch(new RegExp(`${world.current} developer: alive`));
});

Then('acs up says the coordinator is alive and the dashboard is started', async ({ world }) => {
  const up = world.noted.get('up')!;
  expect(up).toMatch(/^coordinator: alive/m);
  expect(up).toMatch(/^dashboard: started fresh/m);
});

Then('the wake was typed into the {string} tab and not into {string}', async ({ world }, typed: string, other: string) => {
  const [workspace] = await taskWorkspaces(world);
  const ref = (name: string) => workspace.surfaces.find((s) => s.title === name)!.ref;
  const sends = (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
  const targets = sends.map((call) => call[call.indexOf('--surface') + 1]);
  expect(targets).toContain(ref(typed));
  expect(targets).not.toContain(ref(other));
});

Then('the fake cmux received a send of the text with no line break, and then a send-key enter on the same tab', async ({ world }) => {
  const calls = (await world.project.cmuxCalls()).filter(([command]) => command === 'send' || command === 'send-key');
  expect(calls.map(([command]) => command)).toEqual(['send', 'send-key']);
  const [text, key] = calls;
  expect(text.at(-1)).not.toMatch(/\\n$/);
  expect(key.at(-1)).toBe('enter');
  expect(key[key.indexOf('--surface') + 1]).toBe(text[text.indexOf('--surface') + 1]);
});

Then('the wake is refused and the history names both tabs', async ({ world }) => {
  const summaries = (await world.project.summaries(world.current)).join('\n');
  const [workspace] = await taskWorkspaces(world);
  for (const tab of workspace.surfaces.filter((s) => s.title === 'developer')) expect(summaries).toContain(tab.ref);
  const sends = (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
  expect(sends).toEqual([]);
});

Given('a task {string} in in-development whose developer session closed three times and runs a fourth', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await startTask(world, title);
  let pid = world.project.runProcess();
  await world.project.recordSessionStart('developer', world.current, pid);
  for (let round = 0; round < 3; round++) {
    const next = world.project.runProcess();
    await reopenSession(world, 'developer', pid, next);
    pid = next;
  }
  await world.project.recordTurnStart('developer', world.current, 'go');
});

Given('a task {string} in rollout whose developer session closed and whose deployer session runs', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await startTask(world, title);
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
  let finished = false;
  const moved = world.project.acsAs('coordinator', world.current, 'move', world.current, 'rollout').finally(() => (finished = true));
  await Promise.all([moved, world.project.answerHandoff('developer', world.current, () => finished)]);
  await world.project.recordSessionStart('deployer', world.current, world.project.runProcess());
  await world.project.recordTurnStart('deployer', world.current, 'go');
});

// confirmingResumes runs command and confirms each session that it resumes.
export async function confirmingResumes(world: World, command: () => Promise<{ stdout: string }>): Promise<string> {
  const after = await world.project.lastSequence();
  world.noted.set('before', String(after));
  let finished = false;
  const pending = command().finally(() => (finished = true));
  const [{ stdout }] = await Promise.all([pending, world.project.confirmResumes(after, () => finished)]);
  return stdout;
}

async function bringUp(world: World, ...flags: string[]): Promise<void> {
  const stdout = await confirmingResumes(world, () => world.project.acs('up', '--no-dashboard', '--no-otel', ...flags));
  world.noted.set('up', stdout);
}

// spawnedSince are the data of the session.spawned events of a subject ("" for
// the project) that the command under test recorded.
async function spawnedSince(world: World, subject: string): Promise<Record<string, any>[]> {
  const before = Number(world.noted.get('before'));
  return (await world.project.events())
    .filter((e) => Number(e.sequence) > before && e.type.endsWith('.session.spawned') && (e.subject ?? '') === subject)
    .map((e) => e.data!);
}

async function reviewedTask(world: World, title: string): Promise<void> {
  await startTask(world, title);
  await liveSession(world, 'developer');
  await world.project.acs('move', world.current, 'in-review');
  await liveSession(world, 'reviewer');
}

// endEverySession kills the process of each session that a step made live.
async function endEverySession(world: World): Promise<void> {
  for (const [key, pid] of world.noted) if (key.endsWith(' pid')) await world.project.killProcess(Number(pid));
}

Given('a task {string} in in-review that had a developer session and a reviewer session', async ({ world }, title: string) => {
  await reviewedTask(world, title);
});

Given('a task {string} in human-review that had a developer session and a tester session', async ({ world }, title: string) => {
  await world.project.addHumanReviewStatus();
  await world.project.replaceInProfile('  reviewer:    {model: sonnet, limit: 1}', '  reviewer:    {model: sonnet, limit: 1}\n  tester:      {model: sonnet}');
  await startTask(world, title, [], 'feature');
  await liveSession(world, 'developer');
  await liveSession(world, 'tester');
  await world.project.acs('move', world.current, 'human-review');
});

Given('every session of the project is gone, as after a restart', async ({ world }) => {
  await endEverySession(world);
});

Given('a project whose coordinator session is gone, as after a restart', async ({ world }) => {
  await world.project.acs('start', 'coordinator');
  const pid = world.project.runProcess();
  await world.project.recordSessionStart('coordinator', '', pid);
  await world.project.killProcess(pid);
});

Given('a task {string} in in-review whose developer session was left out when the project came up', async ({ world }, title: string) => {
  await world.project.replaceInProfile('send-back: {from: in-review, to: in-development, restrict: [coordinator, human]', 'send-back: {from: in-review, to: in-development, restrict: [reviewer, coordinator, human]');
  await reviewedTask(world, title);
  await endEverySession(world);
  await bringUp(world);
  expect(await spawnedSince(world, world.current)).not.toContainEqual(expect.objectContaining({ agent: 'developer' }));
});

When('the human brings the project up', async ({ world }) => {
  await bringUp(world);
});

When('the human brings the project up with every session', async ({ world }) => {
  await bringUp(world, '--all');
});

When('the human asks what bringing the project up would do', async ({ world }) => {
  await bringUp(world, '--dry-run');
});

Then('the reviewer of {string} has a session again', async ({ world }, title: string) => {
  expect(await spawnedSince(world, world.tasks.get(title)!)).toContainEqual(expect.objectContaining({ agent: 'reviewer', resumed: true }));
});

Then('the developer of {string} has none, and the output says that it comes back when the task moves to it', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect(world.noted.get('up')).toContain(`${id} developer: skipped: comes back when the task moves to it`);
  expect(await spawnedSince(world, id)).not.toContainEqual(expect.objectContaining({ agent: 'developer' }));
  const { stdout } = await world.project.acs('show', id);
  expect(stdout).toMatch(/^session developer: .*, its process is gone/m);
});

Then('no session starts for {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect(await spawnedSince(world, id)).toEqual([]);
  for (const agent of ['developer', 'tester']) {
    expect(world.noted.get('up')).toContain(`${id} ${agent}: skipped: comes back when the task moves to it`);
  }
});

Then('the coordinator has a session again', async ({ world }) => {
  expect(await spawnedSince(world, '')).toContainEqual(expect.objectContaining({ agent: 'coordinator', resumed: true }));
});

Then("the developer's session is resumed, not started fresh", async ({ world }) => {
  const spawned = (await spawnedSince(world, world.current)).filter((d) => d.agent === 'developer');
  expect(spawned).toHaveLength(1);
  expect(spawned[0]).toMatchObject({ resumed: true, session_id: world.project.sessionId('developer', world.current) });
});

Then('the developer and the reviewer of {string} have a session again', async ({ world }, title: string) => {
  const spawned = await spawnedSince(world, world.tasks.get(title)!);
  for (const agent of ['developer', 'reviewer']) {
    expect(spawned).toContainEqual(expect.objectContaining({ agent, resumed: true }));
  }
});

Then('the answer names the reviewer of {string} as coming back and the developer as left out', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  expect(world.noted.get('up')).toContain(`${id} reviewer: resumed`);
  expect(world.noted.get('up')).toContain(`${id} developer: skipped: comes back when the task moves to it`);
});

Then('no session starts', async ({ world }) => {
  const before = Number(world.noted.get('before'));
  expect(await world.project.lastSequence()).toBe(before);
});

Given('acs runs on a system that is not macOS', async ({ $test }) => {
  $test.skip(process.platform === 'darwin', 'on macOS a focus also activates the application');
});

When('the human asks for the window of a session', async ({ world }) => {
  await startTask(world, 'Show me');
  await liveSession(world, 'developer');
  const url = await world.dashboardUrl();
  const answer = await fetch(new URL('/api/sessions/focus', url), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ task: world.current, agent: 'developer' }),
  });
  expect(await answer.json()).toEqual({ ok: true });
});

Then('acs asks cmux for the window', async ({ world }) => {
  expect(await world.project.cmuxCalls()).toContainEqual(['focus-window', '--window', 'window:1']);
});

Then('acs activates no application', async ({ world }) => {
  expect(await world.project.opened()).toEqual([]);
});

// documentedLogin returns the command of the automation rule that the docs of
// the dashboard give for a start at login, with the project's root in place of
// its placeholder and without the wait for cmux to restore its sessions. cmux
// is the path of cmux that the command names.
async function documentedLogin(root: string): Promise<{ command: string; cmux: string }> {
  const docs = await readFile(join(repoRoot, 'docs', 'dashboard-app.md'), 'utf8');
  // A block in a list is indented, and its end has the same indent.
  const block = [...docs.matchAll(/^( *)```json\n([\s\S]*?)^\1```/gm)].map((m) => m[2]).find((text) => text.includes('"rules"'));
  expect(block, 'an automation rule of cmux in docs/dashboard-app.md').toBeDefined();
  const documented: string = JSON.parse(block!).rules[0].then[0].command;
  const wait = /^sleep \d+; /;
  expect(documented).toMatch(wait);
  expect(documented).toContain('PROJECT_ROOT');
  const cmux = documented.match(/\S+\/cmux(?= new-workspace )/)?.[0];
  expect(cmux, 'the path of cmux in the command of the rule').toBeDefined();
  return { command: documented.replace(wait, '').replaceAll('PROJECT_ROOT', root), cmux: cmux! };
}

Given('a project whose dashboard was started outside any cmux window, in the way the docs give', async ({ world }) => {
  const name = await world.project.takeFreeDefaultPort();
  const rule = await documentedLogin(world.project.dir);
  await world.project.runAsCmux(rule.command, rule.cmux);

  const up = (await world.project.fakeCmux()).workspaces.flatMap((w) => w.surfaces).at(-1)!;
  let finished = false;
  const before = await world.project.lastSequence();
  const running = world.project.runTab(up.command).finally(() => (finished = true));
  await Promise.all([running, world.project.confirmStart('coordinator', '', before, () => finished)]);

  const workspaces = (await world.project.fakeCmux()).workspaces;
  const tab = workspaces.find((w) => w.title.endsWith(name))?.surfaces.find((s) => s.title === 'dashboard');
  expect(tab, 'the tab of the dashboard').toBeDefined();
  world.noted.set('url', await world.project.serveTab(tab!.command));
});

When('the human starts the task from the dashboard', async ({ world }) => {
  await world.next.open(world.noted.get('url')!);
  await world.next.waitForBoard();
  await world.next.openView('All tasks');
  const before = await world.project.lastSequence();
  let finished = false;
  const confirmed = world.project.confirmStart('developer', world.current, before, () => finished);
  try {
    await world.next.pressMove(world.current, 'start');
    await world.next.sendBox();
    await confirmed;
  } finally {
    finished = true;
  }
  await world.next.expectNoBox();
});

Then("the task's session opens in cmux", async ({ world }) => {
  await expect.poll(async () => (await world.project.show(world.current)).status).toBe('in-development');
  expect((await taskWorkspaces(world)).flatMap(tabNames)).toEqual(['developer']);
});

async function breakCmux(world: World, faults: Record<string, { message: string; done?: boolean }>): Promise<void> {
  await world.project.editFakeCmux((state) => {
    state.faults = faults;
  });
}

// developerTabs are the tabs of the task that run the developer's launcher,
// whatever their names are.
async function developerTabs(world: World, id: string) {
  const { workspaces } = await world.project.fakeCmux();
  return workspaces
    .filter((w) => w.title.endsWith(` ${id}`))
    .flatMap((w) => w.surfaces.map((surface) => ({ workspace: w.ref, ...surface })))
    .filter((s) => /developer[^/]*'$/.test(s.command));
}

Given('a cmux that fails to rename a tab', async ({ world }) => {
  await breakCmux(world, { 'rename-tab': { message: 'Command timed out' } });
});

Given('a cmux that fails to make a tab', async ({ world }) => {
  const fault = { message: 'internal_error: cannot create' };
  await breakCmux(world, { 'new-workspace': fault, 'new-surface': fault });
});

Given('a cmux that makes the tab but gives no answer in time', async ({ world }) => {
  const fault = { message: 'Command timed out', done: true };
  await breakCmux(world, { 'new-workspace': fault, 'new-surface': fault });
});

Given('the coordinator started {string}', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-development');
});

When("acs starts the developer's session of {string} again", async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('coordinator', id, 'spawn', id);
});

When('the coordinator deploys {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('coordinator', id, 'move', id, 'rollout');
});

Then("the developer's session is recorded with its tab", async ({ world }) => {
  const session = (await world.project.show(world.current)).sessions?.find((s) => s.agent === 'developer');
  const [tab] = await developerTabs(world, world.current);
  const mark = tab.title === 'developer' ? '' : '/unnamed';
  expect(session?.ref).toBe(`${tab.workspace}/${tab.ref}${mark}`);
});

Then('the move warns that the tab could not be named', async ({ world }) => {
  const { code, stdout } = JSON.parse(world.noted.get('outcome')!);
  expect(code).toBe(0);
  expect(stdout).toContain('could not name the tab');
});

Then('the history of {string} warns that the tab could not be named', async ({ world }, title: string) => {
  const lines = await world.project.summaries(world.tasks.get(title)!);
  expect(lines.find((line) => line.includes('agent.spawn'))).toContain('could not name the tab');
});

Then('cmux holds one tab for the developer of {string}', async ({ world }, title: string) => {
  expect(await developerTabs(world, world.tasks.get(title)!)).toHaveLength(1);
});

Then('cmux holds no tab for the developer of {string}', async ({ world }, title: string) => {
  expect(await developerTabs(world, world.tasks.get(title)!)).toHaveLength(0);
});

Then('cmux holds no tab for {string}', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  expect(await taskWorkspaces(world)).toHaveLength(0);
});

