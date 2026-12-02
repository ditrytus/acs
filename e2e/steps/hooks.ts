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
  const targets = /^exec make (.+)$/m.exec(hook)?.[1].split(/\s+/);
  expect(targets, 'the hook ends in "exec make <targets>"').toBeDefined();
  // A dry run lists the commands of the targets and of their prerequisites.
  const { stdout } = await execFileAsync('make', ['--dry-run', ...targets!], { cwd: repoRoot });
  world.noted.set('hook commands', stdout);
});

Then('it runs the lint and the unit tests', async ({ world }) => {
  expect(world.noted.get('hook commands')).toContain('golangci-lint run ./...');
  expect(world.noted.get('hook commands')).toContain('go test -timeout 2m ./...');
});

Then('it does not run the end-to-end suite', async ({ world }) => {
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
  // The unit tests that run are narrowed to those of the changelog, so that
  // the scenario does not run the whole of them a second time.
  const env = { ...shellOutsideGit(), GOFLAGS: '-run=Changelog' };
  const { code, stdout, stderr } = await outcomeOf(execFileAsync('sh', [join('.githooks', 'pre-push')], { cwd: clone, env }));
  world.noted.set('hook code', String(code));
  world.noted.set('hook output', stdout + stderr);
  await rm(clone, { recursive: true });
});

Then('the hook fails', async ({ world }) => {
  expect(world.noted.get('hook code')).not.toBe('0');
});

Then('its output names that file', async ({ world }) => {
  expect(world.noted.get('hook output')).toContain(brokenEntry);
});

Then('no end-to-end scenario ran', async ({ world }) => {
  expect(world.noted.get('hook output')).not.toContain('playwright');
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
