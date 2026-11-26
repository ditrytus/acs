import { execFile } from 'node:child_process';
import { access, readFile, writeFile } from 'node:fs/promises';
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

// plainClone makes a plain clone of a fresh origin the project's own
// repository, with a worktrees folder beside it.
export async function plainClone(world: World): Promise<{ origin: string; plain: string }> {
  const origin = await makeOrigin(world);
  const plain = join(world.project.dir, 'plain');
  await git(world.project.dir, 'clone', '-q', origin, plain);
  world.noted.set('worktrees', join(world.project.dir, 'plain-worktrees'));
  world.noted.set('repository', plain);
  await world.project.appendConfig(`workdir: ${plain}\nworktrees: ${world.noted.get('worktrees')}\n`);
  return { origin, plain };
}

// currentBranch is the branch that the checkout in dir is on.
export async function currentBranch(dir: string): Promise<string> {
  return git(dir, 'rev-parse', '--abbrev-ref', 'HEAD');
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
  await plainClone(world);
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

Then('the worktree is gone and the branch is gone from the repository', async ({ world }) => {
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

When('the coordinator starts the task through a start transition whose only action is worktree.create', async ({ world }) => {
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

async function startedOnMirror(world: World, title: string, repo: string, stackedOn?: string): Promise<string> {
  const id = await world.project.createTask(title, { type: 'worktree', labels: [`repo=${repo}`], stackedOn });
  world.remember(title, id);
  await world.project.acsAs('coordinator', id, 'move', id, 'in-development');
  return id;
}

async function pushedBranch(world: World, id: string): Promise<string> {
  const dir = join(world.noted.get('worktrees')!, id);
  const branch = await git(dir, 'rev-parse', '--abbrev-ref', 'HEAD');
  await writeFile(join(dir, `${id}.txt`), id);
  await git(dir, 'add', `${id}.txt`);
  await git(dir, 'commit', '-q', '-m', id);
  await git(dir, 'push', '-q', '-u', 'origin', branch);
  return branch;
}

Given('a task {string} on {string} that was started and pushed', async ({ world }, title: string, repo: string) => {
  const id = await startedOnMirror(world, title, repo);
  world.noted.set(`branch of ${title}`, await pushedBranch(world, id));
});

Given('{string} is moved through to its finishing move', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'done');
});

Given('a task {string} on {string} in new, stacked on {string}', async ({ world }, title: string, repo: string, base: string) => {
  world.remember(title, await world.project.createTask(title, { type: 'worktree', labels: [`repo=${repo}`], stackedOn: world.tasks.get(base) }));
});

Given('tasks {string} on {string} with a branch on the bare repository, {string} stacked on {string} with a branch, and {string} in new stacked on {string}', async ({ world }, a: string, repo: string, b: string, aAgain: string, c: string, bAgain: string) => {
  const aID = await startedOnMirror(world, a, repo);
  world.noted.set(`branch of ${a}`, await pushedBranch(world, aID));
  const bID = await startedOnMirror(world, b, repo, aID);
  world.noted.set(`branch of ${b}`, await pushedBranch(world, bID));
  world.remember(c, await world.project.createTask(c, { type: 'worktree', labels: [`repo=${repo}`], stackedOn: bID }));
});

Given('the branch of {string} is gone from the bare repository', async ({ world }, title: string) => {
  const branch = world.noted.get(`branch of ${title}`)!;
  const bare = world.noted.get('repository')!;
  const worktree = join(world.noted.get('worktrees')!, world.tasks.get(title)!);
  if (await exists(worktree)) await git(bare, 'worktree', 'remove', '--force', worktree);
  if ((await git(bare, 'branch', '--list', branch)) !== '') await git(bare, 'branch', '-D', branch);
  await git(join(world.project.dir, 'origin.git'), 'branch', '-D', branch);
});

When('the coordinator starts {string}', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  world.noted.set('outcome', JSON.stringify(await world.project.acsAsOutcome('coordinator', world.current, 'move', world.current, 'in-development')));
});

Then('the start passes', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.stderr).not.toContain('no branch yet');
  expect(outcome.code).toBe(0);
});

Then("the task's branch starts from main", async ({ world }) => {
  const dir = join(world.noted.get('worktrees')!, world.current);
  expect(await git(dir, 'rev-parse', 'HEAD')).toBe(await git(world.noted.get('repository')!, 'rev-parse', 'origin/main'));
});

Then('the task\'s branch starts from the branch of {string}', async ({ world }, title: string) => {
  const dir = join(world.noted.get('worktrees')!, world.current);
  expect(await git(dir, 'rev-parse', 'HEAD')).toBe(await git(world.noted.get('repository')!, 'rev-parse', world.noted.get(`branch of ${title}`)!));
});

Then('acs show says that branch.create started from main because the branch of {string} is gone', async ({ world }, title: string) => {
  const line = (await world.project.summaries(world.current)).find((s) => s.includes('branch.create'));
  expect(line).toContain(`from main: the branch of ${world.tasks.get(title)} is gone`);
});

Then('acs show names {string} as the start and {string} as skipped', async ({ world }, start: string, skipped: string) => {
  const line = (await world.project.summaries(world.current)).find((s) => s.includes('branch.create'));
  expect(line).toContain(`from ${world.noted.get(`branch of ${start}`)}: the branch of ${world.tasks.get(skipped)} is gone`);
});

Given('a check on the hand-over move that prints ACS_STACKED_ON_BRANCH', async ({ world }) => {
  const status = '      in-development: {category: active, owner: coordinator}\n      done:    {category: done,   final: true}\n    transitions:\n      start:  {from: new, to: in-development, restrict: [coordinator, human], validate: [stacked_on: branched], actions: [branch.create, worktree.create]}';
  const check = `{check: 'printf %s "$ACS_STACKED_ON_BRANCH" > "$ACS_BOARD/stacked-on-branch"'}`;
  await world.project.replaceInProfile(status, status.replace('      done:', '      in-review: {category: active, owner: human}\n      done:') + `\n      hand-over: {from: in-development, to: in-review, restrict: developer, validate: [${check}]}`);
});

Then('acs show prints the branch of {string} and, after it, that it started from the branch of {string}', async ({ world }, title: string, from: string) => {
  const id = world.tasks.get(title)!;
  const { stdout } = await world.project.acs('show', id);
  const branch = await git(join(world.noted.get('worktrees')!, id), 'rev-parse', '--abbrev-ref', 'HEAD');
  expect(stdout).toContain(`branch ${branch} (from ${world.noted.get(`branch of ${from}`)})`);
});

When('the developer hands {string} over', async ({ world }, title: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'move', id, 'in-review');
});

Then('the check printed the branch of {string}', async ({ world }, title: string) => {
  const printed = await readFile(join(world.project.dir, 'stacked-on-branch'), 'utf8');
  expect(printed).toBe(world.noted.get(`branch of ${title}`));
});

async function commitIn(dir: string, name: string): Promise<void> {
  await writeFile(join(dir, name), name);
  await git(dir, 'add', name);
  await git(dir, 'commit', '-q', '-m', name);
}

// startedOnPlain starts a task on a plain clone of a fresh origin and notes
// its worktree, its branch, the clone and the origin.
async function startedOnPlain(world: World, title: string): Promise<string> {
  const { origin } = await plainClone(world);
  world.noted.set('remote', origin);
  world.remember(title, await world.project.createTask(title, { type: 'worktree' }));
  await world.project.acs('move', world.current, 'in-development');
  const dir = join(world.noted.get('worktrees')!, world.current);
  const branch = await git(dir, 'rev-parse', '--abbrev-ref', 'HEAD');
  world.noted.set('branch', branch);
  world.noted.set(`branch of ${title}`, branch);
  world.noted.set(`branch of ${world.current}`, branch);
  return dir;
}

Given('a started task {string} with two commits pushed to origin', async ({ world }, title: string) => {
  const dir = await startedOnPlain(world, title);
  await commitIn(dir, 'a');
  await commitIn(dir, 'b');
  await git(dir, 'push', '-q', 'origin', world.noted.get('branch')!);
  world.noted.set('tip', await git(dir, 'rev-parse', 'HEAD'));
});

Given('a started task {string} with one commit pushed to origin', async ({ world }, title: string) => {
  const dir = await startedOnPlain(world, title);
  await commitIn(dir, 'a');
  await git(dir, 'push', '-q', 'origin', world.noted.get('branch')!);
});

Given('a started task {string} with one commit pushed and a second commit not pushed', async ({ world }, title: string) => {
  const dir = await startedOnPlain(world, title);
  await commitIn(dir, 'a');
  await git(dir, 'push', '-q', 'origin', world.noted.get('branch')!);
  await commitIn(dir, 'b');
});

Given("origin rewrites the task's branch to one unrelated commit and the local repository fetches it", async ({ world }) => {
  const seed = join(world.project.dir, 'seed');
  const branch = world.noted.get('branch')!;
  await git(seed, 'checkout', '-q', '--orphan', 'rewritten');
  await git(seed, 'rm', '-rfq', '.');
  await commitIn(seed, 'unrelated');
  await git(seed, 'push', '-q', '-f', world.noted.get('remote')!, `rewritten:${branch}`);
  await git(world.noted.get('repository')!, 'fetch', '-q', 'origin');
});

Given("origin merges the task's branch into main with a merge commit and deletes the branch, and the local repository fetches with prune", async ({ world }) => {
  const seed = join(world.project.dir, 'seed');
  const branch = world.noted.get('branch')!;
  await git(seed, 'checkout', '-q', 'main');
  await git(seed, 'fetch', '-q', world.noted.get('remote')!, branch);
  await git(seed, 'merge', '-q', '--no-ff', '-m', 'merge', 'FETCH_HEAD');
  await git(seed, 'push', '-q', world.noted.get('remote')!, 'main');
  await git(world.noted.get('remote')!, 'branch', '-q', '-D', branch);
  await git(world.noted.get('repository')!, 'fetch', '-q', '--prune', 'origin');
});

Then("the finishing move's action says the tip was on origin's branch of the task before", async ({ world }) => {
  const branch = world.noted.get('branch')!;
  const tip = world.noted.get('tip')!.slice(0, 10);
  const summaries = await world.project.summaries(world.current);
  expect(summaries.join('\n')).toContain(`tip ${tip} was on origin/${branch}`);
});

Then('the worktree and the branch still exist', async ({ world }) => {
  expect(await exists(join(world.noted.get('worktrees')!, world.current))).toBe(true);
  expect(await git(world.noted.get('repository')!, 'branch', '--list', world.noted.get('branch')!)).toContain(world.noted.get('branch')!);
});

async function remoteTrackingExists(world: World, branch: string): Promise<boolean> {
  const out = await git(world.noted.get('repository')!, 'branch', '-r', '--list', `origin/${branch}`);
  return out !== '';
}

Given('the task {string} is in in-review', async ({ world }, title: string) => {
  const finish = '      finish: {from: in-development, to: done, restrict: [coordinator, human], actions: [worktree.remove]}';
  await world.project.replaceInProfile(finish, `${finish}
      review: {from: in-development, to: in-review, restrict: [coordinator, human]}
      finish-review: {from: in-review, to: done, restrict: [coordinator, human], actions: [worktree.remove]}`);
  await world.project.replaceInProfile('      done:    {category: done,   final: true}\n    transitions:\n      start:  {from: new, to: in-development, restrict: [coordinator, human], validate: [stacked_on: branched]', '      in-review: {category: active, owner: coordinator}\n      done:    {category: done,   final: true}\n    transitions:\n      start:  {from: new, to: in-development, restrict: [coordinator, human], validate: [stacked_on: branched]');
  await world.project.acs('move', world.tasks.get(title)!, 'in-review');
});

Given('origin deletes the branch of {string}', async ({ world }, title: string) => {
  await git(world.noted.get('remote')!, 'branch', '-q', '-D', world.noted.get(`branch of ${title}`)!);
});

async function startNext(world: World, title: string): Promise<void> {
  world.remember(title, await world.project.createTask(title, { type: 'worktree' }));
  await world.project.acs('move', world.current, 'in-development');
}

Given('a second task {string} starts in the same repository', async ({ world }, title: string) => {
  await startNext(world, title);
});

When('a task {string} starts in the same repository', async ({ world }, title: string) => {
  await startNext(world, title);
});

Then('the remote-tracking branch of {string} still exists, and the start\'s event says it was kept for {string}', async ({ world }, title: string, kept: string) => {
  expect(await remoteTrackingExists(world, world.noted.get(`branch of ${title}`)!)).toBe(true);
  const summaries = await world.project.summaries(world.current);
  expect(summaries.join('\n')).toContain(`kept origin/${world.noted.get(`branch of ${title}`)!} (${world.tasks.get(kept)!} is in in-review)`);
});

When('the human moves {string} to done', async ({ world }, title: string) => {
  world.current = world.tasks.get(title)!;
  await world.project.acs('move', world.current, 'done');
});

Then('its worktree is gone and its branch is gone from the repository', async ({ world }) => {
  expect(await exists(join(world.noted.get('worktrees')!, world.current))).toBe(false);
  expect(await git(world.noted.get('repository')!, 'branch', '--list', world.noted.get(`branch of ${world.current}`)!)).toBe('');
});

Then('the remote-tracking branch of {string} is gone', async ({ world }, title: string) => {
  expect(await remoteTrackingExists(world, world.noted.get(`branch of ${title}`)!)).toBe(false);
});

Then("the action's event says the tip is on origin's default branch and the branch's ref is gone", async ({ world }) => {
  const branch = world.noted.get(`branch of ${world.current}`)!;
  const summaries = await world.project.summaries(world.current);
  expect(summaries.join('\n')).toContain(`on origin/main; origin/${branch} is gone`);
  expect(await remoteTrackingExists(world, branch)).toBe(false);
});
