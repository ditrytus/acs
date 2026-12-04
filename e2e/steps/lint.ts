import { execFile } from 'node:child_process';
import { copyFile, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { gitIn, shellOutsideGit } from '../support/clone.ts';
import { Given, When, Then } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';

const faulty = 'unusedInOneWorktree';

Given('two worktrees of the repository', async ({ world }) => {
  const root = await world.project.makeDirectory('acs-e2e-lint-');
  const clone = join(root, 'clone');
  await gitIn(root, 'clone', '--quiet', repoRoot, clone);
  const worktrees = ['clean', 'faulty'].map((name) => join(root, name));
  for (const worktree of worktrees) {
    await gitIn(clone, 'worktree', 'add', '--quiet', '--detach', worktree);
    // The target under test is that of the working tree, committed or not.
    await copyFile(join(repoRoot, 'Makefile'), join(worktree, 'Makefile'));
  }
  world.lint = { root, worktrees, results: [] };
});

Given('one of them has a lint error', async ({ world }) => {
  const file = join(world.lint!.worktrees[1], 'internal', 'version', 'faulty.go');
  await writeFile(file, `package version\n\nfunc ${faulty}() {}\n`);
});

// The two runs share a lint cache and a temporary directory, as two worktrees on
// one machine do. Both are of this scenario alone: an empty cache makes each run
// long enough to overlap the other, and the lock of the linter, which is in the
// temporary directory, holds no lint outside the scenario.
When('both run the lint at the same time', async ({ world, $testInfo }) => {
  // Two lints with an empty cache can take minutes on a busy machine.
  $testInfo.setTimeout(300_000);
  const { root, worktrees } = world.lint!;
  const temporary = join(root, 'tmp');
  await mkdir(temporary);
  const env = { ...shellOutsideGit(), TMPDIR: temporary, GOLANGCI_LINT_CACHE: join(root, 'cache') };
  world.lint!.results = await Promise.all(
    worktrees.map(
      (cwd) =>
        new Promise<{ code: number | string; output: string }>((resolve) => {
          execFile('make', ['lint'], { cwd, env }, (error, stdout, stderr) =>
            resolve({ code: error ? (error.code ?? 'killed') : 0, output: stdout + stderr }),
          );
        }),
    ),
  );
});

Then('each ends with its own result, and neither is refused because of the other', async ({ world }) => {
  const [clean, withError] = world.lint!.results;
  for (const { output } of [clean, withError]) expect(output).not.toContain('parallel golangci-lint is running');
  expect(clean.code, clean.output).toBe(0);
  expect(clean.output).not.toContain(faulty);
  expect(withError.code, withError.output).not.toBe(0);
  expect(withError.output).toContain(faulty);
});
