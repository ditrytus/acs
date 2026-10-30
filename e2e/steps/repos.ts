import { execFile } from 'node:child_process';
import { access, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const execFileAsync = promisify(execFile);

const gitEnv = {
  ...process.env,
  GIT_CONFIG_GLOBAL: '/dev/null',
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_AUTHOR_NAME: 'acs e2e',
  GIT_COMMITTER_NAME: 'acs e2e',
  GIT_AUTHOR_EMAIL: 'acs@e2e',
  GIT_COMMITTER_EMAIL: 'acs@e2e',
};

async function git(dir: string, ...args: string[]): Promise<string> {
  return (await execFileAsync('git', ['-C', dir, ...args], { env: gitEnv })).stdout.trim();
}

async function exists(path: string): Promise<boolean> {
  return access(path).then(() => true, () => false);
}

// makeOrigin makes a remote with a main branch, and returns its path.
async function makeOrigin(world: World): Promise<string> {
  const origin = join(world.project.dir, 'origin.git');
  const seed = join(world.project.dir, 'seed');
  await git(world.project.dir, 'init', '-q', '--bare', '-b', 'main', origin);
  await git(world.project.dir, 'init', '-q', '-b', 'main', seed);
  await writeFile(join(seed, 'f'), 'x');
  await git(seed, 'add', 'f');
  await git(seed, 'commit', '-q', '-m', 'init');
  await git(seed, 'push', '-q', origin, 'main');
  return origin;
}

Given('a bare repository {string} with a main branch and a remote, mapped in acs.yaml with its own worktrees folder', async ({ world }, name: string) => {
  const origin = await makeOrigin(world);
  const bare = join(world.project.dir, `${name}.git`);
  await git(world.project.dir, 'clone', '-q', '--bare', origin, bare);
  await git(bare, 'config', 'core.bare', 'false');
  await git(bare, 'config', 'core.worktree', world.project.dir);
  await git(bare, 'config', 'remote.origin.fetch', '+refs/heads/*:refs/remotes/origin/*');
  await git(bare, 'fetch', '-q', 'origin');
  world.noted.set('worktrees', join(world.project.dir, `${name}-worktrees`));
  world.noted.set('repository', bare);
  await world.project.appendConfig(`repos:\n  ${name}:\n    workdir: ${bare}\n    worktrees: ${world.noted.get('worktrees')}\n`);
});

Given('a task {string} on the repository {string} in new', async ({ world }, title: string, repo: string) => {
  world.remember(title, await world.project.createTask(title, { type: 'worktree', labels: [`repo=${repo}`] }));
});

Given('a task {string} in new that was started', async ({ world }, title: string) => {
  const origin = await makeOrigin(world);
  const plain = join(world.project.dir, 'plain');
  await git(world.project.dir, 'clone', '-q', origin, plain);
  world.noted.set('worktrees', join(world.project.dir, 'plain-worktrees'));
  world.noted.set('repository', plain);
  await world.project.appendConfig(`workdir: ${plain}\nworktrees: ${world.noted.get('worktrees')}\n`);
  world.remember(title, await world.project.createTask(title, { type: 'worktree' }));
  await world.project.acs('move', world.current, 'in-development');
});

Then("the task's worktree exists under the worktrees folder on its own branch", async ({ world }) => {
  const dir = join(world.noted.get('worktrees')!, world.current);
  expect(await exists(dir)).toBe(true);
  const branch = await git(dir, 'rev-parse', '--abbrev-ref', 'HEAD');
  expect(branch).toContain(world.current.toLowerCase());
  world.noted.set('branch', branch);
});

When("the task's branch is pushed and the task is moved through to its finishing move", async ({ world }) => {
  const dir = join(world.noted.get('worktrees')!, world.current);
  world.noted.set('branch', await git(dir, 'rev-parse', '--abbrev-ref', 'HEAD'));
  await git(dir, 'push', '-q', '-u', 'origin', world.noted.get('branch')!);
  await world.project.acs('move', world.current, 'done');
});

Then('the worktree is gone and the branch is gone from the bare repository', async ({ world }) => {
  expect(await exists(join(world.noted.get('worktrees')!, world.current))).toBe(false);
  expect(await git(world.noted.get('repository')!, 'branch', '--list', world.noted.get('branch')!)).toBe('');
});

Then("the task is in done and its worktree is gone", async ({ world }) => {
  expect((await world.project.show(world.current)).status).toBe('done');
  expect(await exists(join(world.noted.get('worktrees')!, world.current))).toBe(false);
});

Then('the task is in done', async ({ world }) => {
  expect((await world.project.show(world.current)).status).toBe('done');
});

Given('a repository {string} with a remote that has a branch {string} ahead of main', async ({ world }, name: string, branch: string) => {
  const origin = await makeOrigin(world);
  const seed = join(world.project.dir, 'seed');
  await git(seed, 'checkout', '-q', '-b', branch);
  await writeFile(join(seed, 'theirs'), 'y');
  await git(seed, 'add', 'theirs');
  await git(seed, 'commit', '-q', '-m', 'theirs');
  await git(seed, 'push', '-q', origin, branch);
  const clone = join(world.project.dir, name);
  await git(world.project.dir, 'clone', '-q', origin, clone);
  world.noted.set('worktrees', join(world.project.dir, `${name}-worktrees`));
  world.noted.set('repository', clone);
  world.noted.set('remote', origin);
  await world.project.appendConfig(`repos:\n  ${name}:\n    workdir: ${clone}\n    worktrees: ${world.noted.get('worktrees')}\n`);
});

Given('a task {string} on the repository {string} in new with the link branch {string}', async ({ world }, title: string, repo: string, branch: string) => {
  world.remember(title, await world.project.createTask(title, { type: 'worktree', labels: [`repo=${repo}`] }));
  await world.project.acs('link', world.current, 'branch', branch);
});

When('the coordinator starts the task through a transition whose actions are worktree.create and agent.spawn', async ({ world }) => {
  await world.project.replaceInProfile('actions: [branch.create, worktree.create]', 'actions: [worktree.create]');
  world.noted.set('outcome', JSON.stringify(await world.project.acsAsOutcome('coordinator', world.current, 'move', world.current, 'in-development')));
});

Then('the task\'s worktree exists under the worktrees folder on the local branch {string} tracking origin', async ({ world }, branch: string) => {
  const dir = join(world.noted.get('worktrees')!, world.current);
  expect(await git(dir, 'rev-parse', '--abbrev-ref', 'HEAD')).toBe(branch);
  expect(await git(dir, 'rev-parse', '--abbrev-ref', `${branch}@{upstream}`)).toBe(`origin/${branch}`);
  expect(await exists(join(dir, 'theirs'))).toBe(true);
});

Then('acs show prints that workdir and that branch', async ({ world }) => {
  const shown = await world.project.show(world.current);
  expect(shown.workdir).toContain(join(world.noted.get('worktrees')!, world.current).split('/').slice(-2).join('/'));
  expect(shown.branch).toBe((await git(join(world.noted.get('worktrees')!, world.current), 'rev-parse', '--abbrev-ref', 'HEAD')));
});

When('the task is moved through to its finishing move', async ({ world }) => {
  await world.project.acs('move', world.current, 'done');
});

Then('the worktree is gone, the local branch is gone, and the remote branch {string} still exists', async ({ world }, branch: string) => {
  expect(await exists(join(world.noted.get('worktrees')!, world.current))).toBe(false);
  expect(await git(world.noted.get('repository')!, 'branch', '--list', branch)).toBe('');
  expect(await git(world.noted.get('remote')!, 'branch', '--list', branch)).toContain(branch);
});

Then('the move is refused and the action\'s error names {string}', async ({ world }, name: string) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain(name);
});

Then('the task is still in new', async ({ world }) => {
  expect((await world.project.show(world.current)).status).toBe('new');
});
