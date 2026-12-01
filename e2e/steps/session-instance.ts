import { expect } from '@playwright/test';
import { execFile, type ChildProcess } from 'node:child_process';
import { existsSync } from 'node:fs';
import { chmod, mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { fixturePath } from '../support/fixture-path.ts';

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
  const { readdir } = await import('node:fs/promises');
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

const stuck = ['stuck-one/pinned', 'stuck-two/pinned'];

When('the scenario ends before the replacement has started', async ({ world }) => {
  await expect.poll(async () => (await sendTargets(world)).length, { intervals: [20] }).toBeGreaterThan(0);
  await world.project.dispose();
});

Then('the folder of the project is gone', async ({ world }) => {
  expect(existsSync(world.project.dir)).toBe(false);
});

Then('no process of the project is left', async ({ world }) => {
  const { stdout } = await promisify(execFile)('ps', ['axww', '-o', 'command='], { maxBuffer: 1 << 26 });
  expect(stdout.split('\n').filter((line) => line.includes(world.project.dir))).toEqual([]);
});

// A file in a folder with no write permission cannot be removed.
Given('two files of the project that cannot be removed', async ({ world }) => {
  for (const file of stuck) {
    const folder = join(world.project.dir, file, '..');
    await mkdir(folder);
    await writeFile(join(world.project.dir, file), '');
    await chmod(folder, 0o555);
  }
});

When('the cleanup of the project runs', async ({ world }) => {
  try {
    await world.project.dispose().then(
      () => world.noted.set('cleanup error', ''),
      (error: Error) => world.noted.set('cleanup error', error.message),
    );
  } finally {
    // So that the cleanup of this scenario can remove the folder.
    for (const file of stuck) await chmod(join(world.project.dir, file, '..'), 0o755);
  }
});

Then('the cleanup fails and names both files', async ({ world }) => {
  for (const file of stuck) expect(world.noted.get('cleanup error')).toContain(file);
});

// A Survivor is a process of a project, with a stand-in for the real cmux on
// the PATH that the project got from the suite.
interface Survivor {
  shell: ChildProcess;
  standIn: string;
  stderr: string;
  code?: number | null;
}

const survivors = new WeakMap<World, Survivor>();

// folderWith makes a temporary folder that holds an executable of each name,
// each of which records its arguments in the file calls beside it.
async function folderWith(...names: string[]): Promise<string> {
  const folder = await mkdtemp(join(tmpdir(), 'acs-path-'));
  for (const name of names) {
    await writeFile(join(folder, name), `#!/bin/sh\necho "$@" >> '${join(folder, 'calls')}'\n`, { mode: 0o755 });
  }
  return folder;
}

Given('a project with a session backend, and a process of it that still runs', async ({ world }) => {
  const standIn = await folderWith('cmux');
  world.project.hostPath = `${standIn}:${process.env.PATH}`;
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

Then('the real cmux received no command', async ({ world }) => {
  const { standIn } = survivors.get(world)!;
  const calls = await readFile(join(standIn, 'calls'), 'utf8').catch(() => '');
  await rm(standIn, { recursive: true });
  expect(calls).toBe('');
});

Then('the process failed in words', async ({ world }) => {
  const { code, stderr } = survivors.get(world)!;
  expect(code).not.toBe(0);
  expect(stderr).toMatch(/cmux.*not found/);
});

Given('a path on which git is only in a folder with a cmux', async ({ world }) => {
  world.noted.set('host path', `${await folderWith('cmux', 'git')}:/bin`);
});

When('a fixture takes its path from it', async ({ world }) => {
  const path = world.noted.get('host path')!;
  try {
    world.noted.set('path error', `no error, the path is ${fixturePath(path)}`);
  } catch (error) {
    world.noted.set('path error', (error as Error).message);
  }
  await rm(path.split(':')[0], { recursive: true });
});

Then('the fixture fails and says that it cannot keep the real cmux away', async ({ world }) => {
  expect(world.noted.get('path error')).toContain('cannot keep the real cmux');
});
