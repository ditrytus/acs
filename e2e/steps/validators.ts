import { execFile } from 'node:child_process';
import { access, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const execFileAsync = promisify(execFile);

const outcomes = new WeakMap<World, CliOutcome>();

Given('a fixture project with the e2e profile whose hand-over validates with repo-check', async ({ world }) => {
  await world.project.validateHandOver('{repo-check: true}');
});

// writeCheckScripts puts the two scripts that a check names into a
// directory: ok.sh leaves a file named ran, fail.sh fails with a message.
async function writeCheckScripts(dir: string): Promise<void> {
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, 'ok.sh'), 'touch ran\n');
  await writeFile(join(dir, 'fail.sh'), 'echo "the check says no"\nexit 1\n');
}

Given('acs.yaml maps the repository {string} with the check {string}', async ({ world }, name: string, check: string) => {
  const dir = join(world.project.dir, `repo-${name}`);
  await writeCheckScripts(dir);
  await world.project.appendConfig(`repos:\n  ${name}:\n    workdir: ${dir}\n    check: ${JSON.stringify(check)}\n`);
});

Given('acs.yaml sets the top-level check {string}', async ({ world }, check: string) => {
  await writeCheckScripts(world.project.dir);
  await world.project.appendConfig(`check: ${JSON.stringify(check)}\n`);
});

Given('a task {string} on the repository {string} in in-development', async ({ world }, title: string, repo: string) => {
  const id = await world.project.createTask(title, { labels: [`repo=${repo}`] });
  await world.project.moveToStatus(id, 'in-development');
  world.remember(title, id);
});

When('the developer hands the task over', async ({ world }) => {
  const outcome = await world.project.acsAsOutcome('developer', world.current, 'move', world.current, 'review');
  outcomes.set(world, outcome);
  world.noted.set('outcome', JSON.stringify(outcome));
});

Then('the task is in review', async ({ world }) => {
  expect(outcomes.get(world)!.code).toBe(0);
  expect((await world.project.show(world.current)).status).toBe('review');
});

Then('the task is still in in-development', async ({ world }) => {
  expect((await world.project.show(world.current)).status).toBe('in-development');
});

Then('the refusal names/contains {string}', async ({ world }, text: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr + outcome.stdout).toContain(text);
});

Then("the file ok.sh in the task's worktree was run", async ({ world }) => {
  await access(join(world.project.dir, 'repo-docs', 'ran'));
});

Then('acs show says {string}', async ({ world }, text: string) => {
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toContain(text);
});

const git = (cwd: string, ...args: string[]) =>
  execFileAsync('git', ['-c', 'user.name=t', '-c', 'user.email=t@t', ...args], { cwd });

Given('a repository with a committed broken.json and a branch that changes only good.json', async ({ world }) => {
  const repo = join(world.project.dir, 'dotfiles');
  await mkdir(repo);
  world.noted.set('repo', repo);
  await git(repo, 'init', '-q', '-b', 'main');
  await writeFile(join(repo, 'broken.json'), '{ not json');
  await git(repo, 'add', 'broken.json');
  await git(repo, 'commit', '-q', '-m', 'base');
  await git(repo, 'update-ref', 'refs/remotes/origin/main', 'HEAD');
  await git(repo, 'checkout', '-q', '-b', 'work');
  await writeFile(join(repo, 'good.json'), '{"a": 1}');
  await git(repo, 'add', 'good.json');
  await git(repo, 'commit', '-q', '-m', 'good');
});

async function runDotfilesCheck(world: World, env: Record<string, string> = {}): Promise<void> {
  const script = join(repoRoot, 'examples', 'checks', 'dotfiles.sh');
  outcomes.set(world, await outcomeOf(execFileAsync(script, [], {
    cwd: world.noted.get('repo')!,
    env: { ...process.env, ACS_STACKED_ON_BRANCH: '', ...env },
  })));
}

When('checks\\/dotfiles.sh runs on the branch', async ({ world }) => {
  await runDotfilesCheck(world);
});

When('checks\\/dotfiles.sh runs on the branch of a task whose base branch origin does not have', async ({ world }) => {
  await runDotfilesCheck(world, { ACS_STACKED_ON_BRANCH: 'gone' });
});

When('the branch also changes a file bad.sh with a syntax error', async ({ world }) => {
  await commitBrokenScript(world, 'bad.sh');
});

When('the branch also changes a file {string} with a syntax error', async ({ world }, name: string) => {
  await commitBrokenScript(world, name);
});

async function commitBrokenScript(world: World, name: string): Promise<void> {
  const repo = world.noted.get('repo')!;
  await writeFile(join(repo, name), 'if then\n');
  await git(repo, 'add', name);
  await git(repo, 'commit', '-q', '-m', 'bad');
  await runDotfilesCheck(world);
}

Then('it exits 0 and says {string}', async ({ world }, text: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).toBe(0);
  expect(outcome.stdout).toContain(text);
});

Then('checks\\/dotfiles.sh exits {int} and names bad.sh', async ({ world }, code: number) => {
  await expectNamed(world, code, 'bad.sh');
});

Then('checks\\/dotfiles.sh exits {int} and names {string}', async ({ world }, code: number, name: string) => {
  await expectNamed(world, code, name);
});

async function expectNamed(world: World, code: number, name: string): Promise<void> {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).toBe(code);
  expect(outcome.stdout + outcome.stderr).toContain(name);
}
