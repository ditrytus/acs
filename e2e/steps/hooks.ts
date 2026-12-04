import { execFile } from 'node:child_process';
import { readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { cloneRepository, shellOutsideGit } from '../support/clone.ts';
import { repoRoot } from '../support/paths.ts';
import { outcomeOf } from '../support/project.ts';

const execFileAsync = promisify(execFile);

Given('the pre-push hook of the repository', async ({ world }) => {
  const hook = await readFile(join(repoRoot, '.githooks', 'pre-push'), 'utf8');
  const targets = /^make (.+)$/m.exec(hook)?.[1].split(/\s+/);
  expect(targets, 'the hook has a line "make <targets>"').toBeDefined();
  // A dry run lists the commands of the targets and of their prerequisites.
  const { stdout } = await execFileAsync('make', ['--dry-run', ...targets!], { cwd: repoRoot });
  world.noted.set('hook commands', stdout);
});

Then('it runs the format, the vet and the lint', async ({ world }) => {
  for (const command of ['gofmt -w .', 'go vet ./...', 'golangci-lint run ./...']) {
    expect(world.noted.get('hook commands')).toContain(command);
  }
});

Then('it runs no test', async ({ world }) => {
  expect(world.noted.get('hook commands')).not.toContain('go test');
  expect(world.noted.get('hook commands')).not.toContain('playwright test');
});

const brokenEntry = 'docs/changelog/2026-12-01-E-1.md';

Given('a clone of the repository with an entry file that has no Adopt line', async ({ world }) => {
  const clone = await cloneRepository();
  world.noted.set('clone', clone);
  await writeFile(join(clone, brokenEntry), '# E-1: a change\n\nAdded: a change.\n');
});

When('the pre-push hook runs', async ({ world, $test }) => {
  // The lint of a new clone has no cache to start from.
  $test.setTimeout(180_000);
  const clone = world.noted.get('clone')!;
  const { code, stdout, stderr } = await outcomeOf(execFileAsync('sh', [join('.githooks', 'pre-push')], { cwd: clone, env: shellOutsideGit() }));
  world.noted.set('hook code', String(code));
  world.noted.set('hook output', stdout + stderr);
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
  await rm(clone, { recursive: true });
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
