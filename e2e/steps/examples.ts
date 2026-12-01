import { execFile } from 'node:child_process';
import { chmod, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { repoRoot } from '../support/paths.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';

const execFileAsync = promisify(execFile);

const outcomes = new WeakMap<World, CliOutcome>();

const prLink = 'https://github.com/o/r/pull/7';
const mergeCommit = 'abc123';

// fakeGh writes a gh that runs the shell script body, in a directory that the
// example scripts of this scenario get first on their PATH.
async function fakeGh(world: World, body: string): Promise<void> {
  const bin = join(world.project.dir, 'fake-gh');
  await mkdir(bin);
  await writeFile(join(bin, 'gh'), `#!/bin/sh\n${body}\n`);
  await chmod(join(bin, 'gh'), 0o755);
  world.noted.set('gh', bin);
}

// runExample runs a script of the example profile as the engine does, with the
// link of the task's PR in its environment.
async function runExample(world: World, script: string): Promise<void> {
  const env = { ...process.env, PATH: `${world.noted.get('gh')}:${process.env.PATH}`, ACS_LINK_PR: prLink };
  const path = join(repoRoot, 'examples', 'personal', script);
  outcomes.set(world, await outcomeOf(execFileAsync('sh', [path], { env })));
}

Given('a gh that answers with a merged PR and prints a hint on its error stream', async ({ world }) => {
  const view = JSON.stringify({ state: 'MERGED', mergeCommit: { oid: mergeCommit }, baseRefName: 'main', url: prLink });
  await fakeGh(world, [
    'echo "hint: a message for an agent" >&2',
    'case "$1 $2" in',
    `"pr view") echo '${view}' ;;`,
    '"repo view") echo main ;;',
    `"api repos/o/r/compare/main...${mergeCommit}") echo identical ;;`,
    '*) echo "unexpected gh call: $*" >&2; exit 1 ;;',
    'esac',
  ].join('\n'));
});

Given('a gh that fails with the reason {string}', async ({ world }, reason: string) => {
  await fakeGh(world, `echo '${reason}' >&2\nexit 1`);
});

When('the example trigger for a merged PR runs for a task with that PR', async ({ world }) => {
  await runExample(world, 'triggers/github-pr-merged.sh');
});

When('the example check for a merged PR runs for a task with a PR link', async ({ world }) => {
  await runExample(world, 'checks/pr-merged-or-none.sh');
});

Then('the trigger says that the PR is merged', async ({ world }) => {
  const { code, stdout } = outcomes.get(world)!;
  expect({ code, stdout }).toEqual({ code: 0, stdout: `${mergeCommit}\n` });
});

Then('the check refuses and its message holds {string}', async ({ world }, reason: string) => {
  const { code, stderr } = outcomes.get(world)!;
  expect(code).not.toBe(0);
  expect(stderr).toContain(reason);
});
