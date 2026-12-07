import { execFile } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import { delimiter, join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { cloneRepository, gitIn, shellOutsideGit } from '../support/clone.ts';
import { e2eDir, recordedToolsDir, repoRoot } from '../support/paths.ts';
import { outcomeOf } from '../support/project.ts';
import { readAgentGuide, readCIPage, requiredJobs } from '../support/ci.ts';
import { flat } from './prompt.ts';

const execFileAsync = promisify(execFile);

// The command of `make lint`, with any flags.
const lintCommand = /^golangci-lint run( .+)? \.\/\.\.\.$/m;

Given('the pre-push hook of the repository', async ({ world }) => {
  const hook = await readFile(join(repoRoot, '.githooks', 'pre-push'), 'utf8');
  const targets = /^make (.+)$/m.exec(hook)?.[1].split(/\s+/);
  expect(targets, 'the hook has a line "make <targets>"').toBeDefined();
  // A dry run lists the commands of the targets and of their prerequisites.
  const { stdout } = await execFileAsync('make', ['--dry-run', ...targets!], { cwd: repoRoot });
  world.noted.set('hook commands', stdout);
});

Then('it runs the format, the vet and the lint', async ({ world }) => {
  for (const command of ['gofmt -w .', 'go vet ./...']) {
    expect(world.noted.get('hook commands')).toContain(command);
  }
  expect(world.noted.get('hook commands')).toMatch(lintCommand);
});

Then('it runs no test', async ({ world }) => {
  expect(world.noted.get('hook commands')).not.toContain('go test');
  expect(world.noted.get('hook commands')).not.toContain('playwright test');
});

const brokenEntry = 'docs/changelog/2026-12-01-E-1.md';

Given('a clone of the repository with an entry file that has no Adopt line', async ({ world, clones }) => {
  const clone = await cloneRepository();
  clones.push(clone);
  world.noted.set('clone', clone);
  await writeFile(join(clone, brokenEntry), '# E-1: a change\n\nAdded: a change.\n');
});

When('the pre-push hook runs', async ({ world }) => {
  const clone = world.noted.get('clone')!;
  // go and golangci-lint are recorded and do no work. A real vet and lint of a
  // whole clone take longer on a busy machine, and no step asserts on their
  // findings.
  const record = join(clone, '.git', 'tool-calls');
  const env = shellOutsideGit({ ...process.env, PATH: `${recordedToolsDir}${delimiter}${process.env.PATH}`, ACS_E2E_TOOL_RECORD: record });
  const { code, stdout, stderr } = await outcomeOf(execFileAsync('sh', [join('.githooks', 'pre-push')], { cwd: clone, env }));
  world.noted.set('hook code', String(code));
  world.noted.set('hook output', stdout + stderr);
  // A hook that stops before vet writes no record; its output says why.
  const calls = await readFile(record, 'utf8').catch(() => '');
  const [vet, lint, ...rest] = calls.split('\n');
  expect(vet, stdout + stderr).toBe('go vet ./...');
  expect(lint, stdout + stderr).toMatch(lintCommand);
  expect(rest, stdout + stderr).toEqual(['']);
});

Then('the hook succeeds', async ({ world }) => {
  expect(world.noted.get('hook code'), world.noted.get('hook output')).toBe('0');
});

Then('the unit tests of the changelog fail and name that file', async ({ world }) => {
  const clone = world.noted.get('clone')!;
  // Only the package of the changelog runs, and not through make test-unit,
  // which waits for a turn in the check queue.
  const { code, stdout, stderr } = await outcomeOf(execFileAsync('go', ['test', './internal/changelog'], { cwd: clone, env: shellOutsideGit() }));
  expect(code).not.toBe(0);
  expect(stdout + stderr).toContain(brokenEntry);
});

Given('the make targets of the unit tests', async ({ world }) => {
  // A dry run prints the commands of a target without running them.
  for (const target of ['test-unit', 'test-claude-code']) {
    const { stdout } = await execFileAsync('make', ['--dry-run', target], { cwd: repoRoot });
    world.noted.set(`${target} commands`, stdout);
  }
});

Then('they give each package a time limit of two minutes', async ({ world }) => {
  for (const target of ['test-unit', 'test-claude-code']) {
    expect(world.noted.get(`${target} commands`), target).toContain('go test -timeout 2m ./...');
  }
});

Given('the repository', async ({ world }) => {
  world.noted.set('source head', (await gitIn(repoRoot, 'rev-parse', 'HEAD')).trim());
  world.noted.set('source files', await gitIn(repoRoot, 'ls-tree', '-r', '--name-only', 'HEAD'));
});

When('a scenario makes its clone of the repository', async ({ world, clones }) => {
  const clone = await cloneRepository();
  clones.push(clone);
  world.noted.set('clone', clone);
});

Then('the clone is a repository with the tracked files and the hooks', async ({ world }) => {
  const clone = world.noted.get('clone')!;
  expect((await gitIn(clone, 'rev-parse', 'HEAD')).trim()).toBe(world.noted.get('source head'));
  expect(await gitIn(clone, 'ls-files')).toBe(world.noted.get('source files'));
  // git status prints nothing when each tracked file is on disk, unchanged.
  expect(await gitIn(clone, 'status', '--porcelain')).toBe('');
  expect((await gitIn(clone, 'ls-files', '.githooks')).split('\n')).toContain('.githooks/pre-push');
});

Then('making it copies no object of the history', async ({ world }) => {
  const counts = await gitIn(world.noted.get('clone')!, 'count-objects', '-v');
  expect(counts).toMatch(/^count: 0$/m);
  expect(counts).toMatch(/^in-pack: 0$/m);
});

Given('the steps of the hook scenarios', async ({ world }) => {
  world.noted.set('hook steps', await readFile(join(e2eDir, 'steps', 'hooks.ts'), 'utf8'));
  world.noted.set('hook feature', await readFile(join(e2eDir, 'features', 'cli', 'hooks.feature'), 'utf8'));
});

Then('none of them raises its own time limit', async ({ world }) => {
  expect(world.noted.get('hook steps')).not.toMatch(/\.(setTimeout|slow)\(/);
  expect(world.noted.get('hook feature')).not.toMatch(/^\s*@.*(slow|timeout)/m);
});

Given('the rules of the repository for agents', async ({ world }) => {
  world.noted.set('rules', flat(await readAgentGuide()));
});

Then("they say that the race detector runs in CI and not on the developer's machine", async ({ world }) => {
  const rules = world.noted.get('rules') ?? '';
  expect(rules).toContain('The race detector runs in CI');
  expect(rules).toContain('Do not run `make test-race` or `go test -race ./...` on this machine');
  expect(rules).not.toContain('you can also run `go test -race -count=1 ./...`');
});

Then('they allow a race run of one failing package or test', async ({ world }) => {
  expect(world.noted.get('rules') ?? '').toContain('run the race detector on the one package or test that failed');
});

Given('the page on CI of the manual', async ({ world }) => {
  world.noted.set('ci page', await readCIPage());
});

Then('it lists the jobs fast, e2e and race as required for a merge', async ({ world }) => {
  const page = world.noted.get('ci page') ?? '';
  expect(requiredJobs).toEqual(['fast', 'e2e', 'race']);
  for (const job of requiredJobs) {
    expect(page, job).toMatch(new RegExp(`^\\| \`${job}\` \\|.*\\| yes \\|$`, 'm'));
  }
  expect(flat(page)).toContain('A red `race` blocks a merge');
});
