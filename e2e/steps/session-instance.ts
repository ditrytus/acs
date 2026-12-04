import { expect } from '@playwright/test';
import { type ChildProcess } from 'node:child_process';
import { existsSync } from 'node:fs';
import { readdir, readFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';
import { processesOf } from '../support/processes.ts';
import { writeRecorder } from '../support/scripts.ts';
import { writeScript } from './settings.ts';

// A TabsNoted holds the refs of the tabs of the task, by title, as they were
// when a step noted them.
type TabsNoted = Record<string, string[]>;

async function tabsOfTask(world: World): Promise<TabsNoted> {
  const tabs: TabsNoted = {};
  const { workspaces } = await world.project.fakeCmux();
  for (const w of workspaces) {
    if (!w.title.includes(world.current)) continue;
    for (const s of w.surfaces) (tabs[s.title] ??= []).push(s.ref);
  }
  return tabs;
}

async function noteTabs(world: World): Promise<void> {
  const history = await world.project.history(world.current);
  world.noted.set('instance seq', String(Math.max(...history.map((e) => Number(e.sequence)))));
  world.noted.set('instance tabs', JSON.stringify(await tabsOfTask(world)));
}

function notedTabs(world: World): TabsNoted {
  return JSON.parse(world.noted.get('instance tabs')!);
}

async function sendTargets(world: World): Promise<string[]> {
  const sends = (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
  return sends.map((call) => call[call.indexOf('--surface') + 1]);
}

async function startInRollout(world: World, title: string): Promise<void> {
  const id = await world.project.createTask(title, { type: 'session' });
  world.remember(title, id);
  await world.project.acsAs('coordinator', id, 'move', id, 'in-development');
  await world.project.acsAs('coordinator', id, 'move', id, 'rollout');
}

async function liveSession(world: World, agent: string): Promise<void> {
  await world.project.recordSessionStart(agent, world.current, world.project.runProcess());
  await world.project.recordTurnStart(agent, world.current, 'go');
}

Given('a task {string} in rollout with a live deployer session', async ({ world }, title: string) => {
  await startInRollout(world, title);
  await liveSession(world, 'deployer');
});

Given("a task {string} in rollout whose deployer session's process is gone", async ({ world }, title: string) => {
  await startInRollout(world, title);
  const pid = world.project.runProcess();
  await world.project.recordSessionStart('deployer', world.current, pid);
  await world.project.killProcess(pid);
});

Given('a task {string} in in-review with a live reviewer session and a live deployer session', async ({ world }, title: string) => {
  await startInRollout(world, title);
  await liveSession(world, 'deployer');
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-review');
  await liveSession(world, 'reviewer');
});

Given('a task {string} in rollout with a live reviewer session and a live deployer session', async ({ world }, title: string) => {
  await startInRollout(world, title);
  await liveSession(world, 'deployer');
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-review');
  await liveSession(world, 'reviewer');
  let finished = false;
  const pending = world.project
    .acsAs('coordinator', world.current, 'move', world.current, 'rollout')
    .finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoff('deployer', world.current, () => finished)]);
  await liveSession(world, 'deployer');
  world.noted.set('live sessions', JSON.stringify(['reviewer', 'deployer']));
});

When('the task moves out of rollout and back in, with agent.spawn on the move back', async ({ world }) => {
  await world.project.acsAs('coordinator', world.current, 'move', world.current, 'in-review');
  await noteTabs(world);
  let finished = false;
  const pending = world.project
    .acsAs('coordinator', world.current, 'move', world.current, 'rollout')
    .finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoff('deployer', world.current, () => finished)]);
});

When('the coordinator moves the task into rollout with agent.spawn', async ({ world }) => {
  await noteTabs(world);
  let finished = false;
  const pending = world.project
    .acsAs('coordinator', world.current, 'move', world.current, 'rollout')
    .finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoff('deployer', world.current, () => finished)]);
});

When('the human runs acs spawn on the task for the deployer', async ({ world }) => {
  await noteTabs(world);
  let finished = false;
  const pending = world.project
    .acs('spawn', world.current, '--handoff-timeout', '10s')
    .finally(() => (finished = true));
  await Promise.all([pending, world.project.answerHandoff('deployer', world.current, () => finished)]);
});

Then('the first deployer session is asked for a handoff note and closed, with a session.closed event on the task', async ({ world }) => {
  const [first] = notedTabs(world).deployer;
  expect(await sendTargets(world)).toEqual([first]);
  const now = Object.values(await tabsOfTask(world)).flat();
  expect(now).not.toContain(first);
  const history = await world.project.history(world.current);
  const closedAfter = history.filter((e) => e.type === 'session.closed' && Number(e.sequence) > Number(world.noted.get('instance seq')));
  expect(closedAfter).toHaveLength(1);
});

Then('a deployer session with a new tab is started for the task', async ({ world }) => {
  const before = notedTabs(world).deployer ?? [];
  const now = (await tabsOfTask(world)).deployer ?? [];
  expect(now).toHaveLength(1);
  expect(before).not.toContain(now[0]);
});

Then('no launcher resumes a session', async ({ world }) => {
  const dir = join(world.project.dir, 'prompts');
  const files = (await readdir(dir)).filter((f) => f.endsWith('.sh'));
  for (const f of files) expect(await readFile(join(dir, f), 'utf8')).not.toMatch(/--resume/);
});

Then("the reviewer's tab was neither asked nor closed", async ({ world }) => {
  const [reviewer] = notedTabs(world).reviewer;
  expect(await sendTargets(world)).not.toContain(reviewer);
  expect(Object.values(await tabsOfTask(world)).flat()).toContain(reviewer);
});

Given('the process of that session is gone', async ({ world }) => {
  await world.project.killProcess(Number(world.noted.get('developer pid')));
});

Given('the session index is empty', async ({ world }) => {
  await world.project.emptySessionIndex();
});

When('the same session starts again with no acs variable in its environment', async ({ world }) => {
  await world.project.resumeOutsideAcs('developer', world.current);
});

async function developerLine(world: World, id: string): Promise<string> {
  const { stdout } = await world.project.acs('show', id);
  return stdout.match(/^session developer: .*$/m)?.[0] ?? '';
}

Then('acs show says the developer session of {string} is alive', async ({ world }, title: string) => {
  const line = await developerLine(world, world.tasks.get(title)!);
  expect(line).toContain('session developer: ');
  expect(line).not.toMatch(/process is gone|ended/);
});

Then('it does not say that the session waits for a permission', async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current, '-o', 'json');
  const developer = JSON.parse(stdout).sessions.find((s: { agent: string }) => s.agent === 'developer');
  expect(developer).toMatchObject({ state: 'started' });
  expect(developer).not.toHaveProperty('waits');
  expect(await developerLine(world, world.current)).not.toContain('permission');
});

When('the scenario ends before the replacement has started', async ({ world }) => {
  await expect.poll(async () => (await sendTargets(world)).length, { intervals: [20] }).toBeGreaterThan(0);
  await world.project.dispose();
});

Then('the folder of the project is gone', async ({ world }) => {
  expect(existsSync(world.project.dir)).toBe(false);
});

Then('no process of the project is left', async ({ world }) => {
  expect(await processesOf(world.project.dir, [])).toEqual([]);
});

// A Survivor is a process of a project that outlives the folder of the
// project. The PATH of the suite holds a stand-in for the real cmux, which
// records its calls, so that the scenario can see a call that reaches it.
interface Survivor {
  shell: ChildProcess;
  standIn: string;
  stderr: string;
  code?: number | null;
}

const survivors = new WeakMap<World, Survivor>();

Given('a project with a session backend, and a process of it that still runs', async ({ world }) => {
  const standIn = await world.project.makeDirectory('acs-standin-');
  await writeRecorder(standIn, 'cmux');
  world.project.suitePath = `${standIn}:${process.env.PATH}`;
  const survivor: Survivor = { shell: world.project.startShell('cmux new-workspace --name survivor'), standIn, stderr: '' };
  survivor.shell.stderr!.on('data', (chunk: Buffer) => (survivor.stderr += chunk.toString()));
  survivors.set(world, survivor);
});

When('the folder of the project is removed', async ({ world }) => {
  await rm(world.project.dir, { recursive: true });
});

When('that process starts a session', async ({ world }) => {
  const survivor = survivors.get(world)!;
  const closed = new Promise<number | null>((resolve) => survivor.shell.once('close', resolve));
  survivor.shell.stdin!.end('go\n');
  survivor.code = await closed;
});

// The stand-in records every call that would have reached the real cmux.
Then('the real cmux received no command', async ({ world }) => {
  const { standIn } = survivors.get(world)!;
  expect(await readFile(join(standIn, 'calls'), 'utf8').catch(() => '')).toBe('');
});

Then('the process failed in words', async ({ world }) => {
  const { code, stderr } = survivors.get(world)!;
  expect(code).not.toBe(0);
  expect(stderr).toMatch(/cmux.*not found/);
});

When("the session is restored without its variables, in the task's worktree", async ({ world }) => {
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
  world.noted.set('seq', String(await world.project.lastSequence()));
});

Given('the hand-over has a check that records the agent it sees', async ({ world }) => {
  await writeScript(world, 'checks/rec-agent.sh', 'printf %s "${ACS_AGENT-}" > "$ACS_BOARD/check-agent.txt"\n');
  await world.project.replaceInProfile(
    'hand-over: {from: in-development, to: in-review, restrict: [developer, human], actions: [agent.spawn]}',
    'hand-over: {from: in-development, to: in-review, restrict: [developer, human], validate: [{check: checks/rec-agent.sh}], actions: [agent.spawn]}',
  );
});

Given('the session is restored with only the agent set', async ({ world }) => {
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
});

When('the session shows its task with no id', async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.acsRestoredWith({ ACS_AGENT: 'developer' }, 'developer', world.current, 'show')));
});

When('the session hands the task over', async ({ world }) => {
  const outcome = await world.project.acsRestored('developer', world.current, 'move', world.current, 'in-review');
  expect(outcome.code, outcome.stderr).toBe(0);
});

const agentSeenByCheck = (world: World) => readFile(join(world.project.dir, 'check-agent.txt'), 'utf8');

Then('the check saw the agent {string}', async ({ world }, agent: string) => {
  expect(await agentSeenByCheck(world)).toBe(agent);
});

Then('the check saw no agent', async ({ world }) => {
  expect(await agentSeenByCheck(world)).toBe('');
});

When('the session writes a note on {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  world.noted.set('outcome', JSON.stringify(await world.project.acsRestored('developer', world.current, 'note', id, 'from a restored session')));
});

When('the session asks who it is', async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.acsRestored('developer', world.current, 'whoami')));
});

When('the session runs the first command of its prompt', async ({ world }) => {
  const prompt = await readFile(join(repoRoot, 'internal', 'profile', 'root', 'base', 'task-agent.md'), 'utf8');
  const command = prompt.match(/Run `(acs [^`]+)` at the start/)?.[1];
  expect(command, 'the base prompt names a first command').toBeTruthy();
  world.noted.set('outcome', JSON.stringify(await world.project.acsRestored('developer', world.current, ...command!.split(' ').slice(1))));
});

Then('the answer is the task {string}', async ({ world }, title: string) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(outcome.stdout).toContain(`${world.tasks.get(title)!}  ${title}`);
});

When('a harness session with no record and no variables writes a note on {string}', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  world.noted.set('seq', String(await world.project.lastSequence()));
  await world.project.indexSessionOf('developer', 'unknown');
  world.noted.set('outcome', JSON.stringify(await world.project.acsRestored('developer', 'unknown', 'note', id, 'from a stranger')));
});

Then("the task's history has the note, written by the developer", async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  const added = (await world.project.history(world.current)).filter((e) => Number(e.sequence) > Number(world.noted.get('seq')));
  expect(added.map((e) => [e.type, e.actor])).toContainEqual(['task.noted', 'developer']);
});

Then("the answer names the developer and {string}, and says that they come from the session's record", async ({ world }, title: string) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(outcome.stdout).toContain('developer');
  expect(outcome.stdout).toContain(world.tasks.get(title)!);
  expect(outcome.stdout).toContain("the session's record");
});

Then("the task's history has no new note", async ({ world }) => {
  const added = (await world.project.history(world.current)).filter((e) => Number(e.sequence) > Number(world.noted.get('seq')));
  expect(added.map((e) => e.type)).not.toContain('task.noted');
});

Then('the command is refused', async ({ world }) => {
  expect(JSON.parse(world.noted.get('outcome')!).code).not.toBe(0);
});

const versionNotice = /Read the entries added to docs\/changelog\/ since /;

Given('the binary is newer than the one the session started with', async ({ world }) => {
  // The newer binary, run with ACS_AGENT and ACS_PROMPT_FILE, gives the notice
  // on this project. So the silence of the restored session does not come from
  // a project that already adopted this version.
  const promptFile = join(world.project.dir, 'developer-prompt.md');
  const { stderr } = await world.project.nextAcsInSession('developer', promptFile, 'list');
  expect(stderr).toMatch(versionNotice);
});

When('the session runs a command', async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.nextAcsRestored('developer', world.current, 'list')));
});

Then('the command works', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(outcome.stdout).toContain(world.current);
});

Then('it prints no version notice', async ({ world }) => {
  expect(JSON.parse(world.noted.get('outcome')!).stderr).not.toMatch(versionNotice);
});

Given('a session that no board has recorded', async ({ world }) => {
  world.noted.set('session', 'session-nobody');
  world.noted.set('seq', String(await world.project.lastSequence()));
});

When("the session's hook runs with no board in its environment", async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.hookWithNoBoard(world.noted.get('session')!)));
});

Then('the hook ends without an error', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(outcome.stderr).toBe('');
});

Then('no board gets an event', async ({ world }) => {
  expect(await world.project.lastSequence()).toBe(Number(world.noted.get('seq')));
});
