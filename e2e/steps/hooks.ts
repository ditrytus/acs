import { execFile } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, Then } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';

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
  expect(world.noted.get('hook commands')).toContain('go test ./...');
});

Then('it does not run the end-to-end suite', async ({ world }) => {
  expect(world.noted.get('hook commands')).not.toContain('playwright test');
});
