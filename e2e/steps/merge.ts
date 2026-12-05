import { cp, readFile, rm, writeFile } from 'node:fs/promises';
import { delimiter, dirname, join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { prLink, writeFakeGh } from '../support/fake-gh.ts';
import { acsBinary, repoRoot } from '../support/paths.ts';
import type { CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// The fake gh keeps what GitHub holds in files beside itself, and writes each
// call to the file "asked".
const gh = `#!/bin/sh
dir=$(dirname "$0")
echo "$*" >>"$dir/asked"
holds() { cat "$dir/$1" 2>/dev/null || echo "$2"; }
case "$1 $2" in
"pr view")
  status=BLOCKED
  [ "$(holds behind 0)" = 0 ] || status=BEHIND
  printf '{"state":"%s","mergeable":"%s","mergeStateStatus":"%s","isDraft":false,"baseRefName":"%s","url":"${prLink}","autoMergeRequest":%s,"mergeCommit":{"oid":"abc123"}}\\n' \\
    "$(holds state OPEN)" "$(holds mergeable MERGEABLE)" "$status" "$(holds base main)" "$(holds auto null)" ;;
"repo view")
  case "$*" in
  *--jq*) echo main ;;
  *) echo '{"defaultBranchRef":{"name":"main"},"rebaseMergeAllowed":true,"viewerDefaultMergeMethod":"SQUASH"}' ;;
  esac ;;
"pr update-branch") echo 0 >"$dir/behind" ;;
"pr merge")
  case "$*" in
  *--disable-auto*) echo null >"$dir/auto" ;;
  *) echo '{}' >"$dir/auto" ;;
  esac ;;
"pr checks") holds red "" ;;
"api repos/o/r/compare/main...abc123") echo identical ;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
`;

// The probe of a red check, in the fixture: the library of the human has its
// own, which reads the required checks of the base branch.
const redProbe = `#!/bin/sh
red=$(gh pr checks "$ACS_LINK_PR") || exit 2
[ -n "$red" ] || exit 1
printf '%s\\n' "$red"
`;

const conflictProbe = `#!/bin/sh
gh pr view "$ACS_LINK_PR" --json mergeable | grep -q CONFLICTING
`;

const transitions = [
  'merge:                    {from: human-review, to: human-review, restrict: human, actions: [pr-merge-when-green]}',
  'human-sends-back:         {from: human-review, to: in-development, restrict: human, actions: [pr-merge-cancel]}',
  'accept-on-merge-asked:    {from: human-review, to: done, on: pr-merged, order: 1}',
  'conflict-in-human-review: {from: human-review, to: in-development, on: pr-conflict, order: 3, actions: [pr-merge-cancel]}',
  'red-in-human-review:      {from: human-review, to: in-development, on: checks-red, order: 6, actions: [pr-merge-cancel]}',
  'merge-again:              {from: human-review, to: human-review, on: merge-behind, order: 7, actions: [pr-merge-again]}',
];

const ghDir = (world: World): string => join(world.project.dir, 'fake-gh');

const set = (world: World, name: string, value: string): Promise<void> => writeFile(join(ghDir(world), name), `${value}\n`);

// changes returns the calls of the fake gh that change the PR, oldest first.
async function changes(world: World): Promise<string[]> {
  const text = await readFile(join(ghDir(world), 'asked'), 'utf8').catch(() => '');
  return text.split('\n').filter((call) => /^pr (update-branch|merge|ready)/.test(call));
}

const updates = async (world: World): Promise<number> => (await changes(world)).filter((call) => call.startsWith('pr update-branch')).length;

// mergeProject gives the project the merge move of the personal library, with
// the scripts of the example profile and a fake gh.
async function mergeProject(world: World): Promise<void> {
  const { project } = world;
  const bin = await writeFakeGh(project.dir, gh);
  project.suitePath = [bin, dirname(acsBinary), project.suitePath].join(delimiter);

  const example = join(repoRoot, 'examples', 'personal');
  for (const path of ['actions', 'lib', 'triggers/github-pr-merged.sh', 'triggers/github-merge-behind.sh']) {
    await cp(join(example, path), join(project.dir, path), { recursive: true });
  }
  await writeFile(join(project.dir, 'triggers', 'red.sh'), redProbe);
  await writeFile(join(project.dir, 'triggers', 'conflicting.sh'), conflictProbe);

  await project.addHumanReviewStatus();
  await project.replaceInProfile('pr-merged: {probe: triggers/never.sh}', [
    'pr-merged: {probe: triggers/github-pr-merged.sh}',
    '  pr-conflict: {probe: triggers/conflicting.sh}',
    '  checks-red: {probe: triggers/red.sh}',
    '  merge-behind: {probe: triggers/github-merge-behind.sh}',
    'actions:',
    '  pr-merge-when-green: {run: actions/pr-merge-when-green.sh}',
    '  pr-merge-again: {run: actions/pr-merge-again.sh}',
    '  pr-merge-cancel: {run: actions/pr-merge-cancel.sh}',
  ].join('\n'));
  const before = '      send-back:  {from: review, to: in-development, restrict: human}';
  await project.replaceInProfile(before, [...transitions.map((t) => `      ${t}`), before].join('\n'));
}

async function taskInReview(world: World, title: string): Promise<void> {
  await mergeProject(world);
  await createTaskIn(world, title, 'human-review');
  await world.project.acs('link', idOf(world, title), 'pr', prLink);
}

async function merge(world: World, title: string): Promise<void> {
  outcomes.set(world, await world.project.acsOutcome('move', idOf(world, title), 'human-review'));
}

async function poll(world: World): Promise<void> {
  await world.project.acs('poll');
}

async function askedToMerge(world: World, title: string): Promise<void> {
  await taskInReview(world, title);
  await merge(world, title);
  expect(outcomes.get(world)).toMatchObject({ code: 0 });
}

Given('a task {string} in human-review with a PR that is behind its base', async ({ world }, title: string) => {
  await taskInReview(world, title);
  await set(world, 'behind', '2');
});

Given('a task {string} in human-review with a PR that has a conflict', async ({ world }, title: string) => {
  await taskInReview(world, title);
  await set(world, 'mergeable', 'CONFLICTING');
});

Given('a task {string} in human-review with a PR that is stacked on another branch', async ({ world }, title: string) => {
  await taskInReview(world, title);
  await set(world, 'base', 'under');
});

Given('a task {string} in human-review that the human asked to merge', async ({ world }, title: string) => {
  await askedToMerge(world, title);
});

Given('a gh that records what it is asked', async ({ world }) => {
  // The record starts here.
  await rm(join(ghDir(world), 'asked'), { force: true });
});

When('the human merges {string} on the board', async ({ world }, title: string) => {
  await merge(world, title);
});

When('the checks of its PR turn red', async ({ world }) => {
  await set(world, 'red', 'fast');
  await poll(world);
});

When('its base moves three times before the PR merges', async ({ world }) => {
  for (let move = 0; move < 3; move++) {
    await set(world, 'behind', '1');
    await poll(world);
  }
});

When('the PR of {string} is merged and the board is polled for it', async ({ world }, _title: string) => {
  await set(world, 'state', 'MERGED');
  await poll(world);
});

When('the human sends {string} back to the developer', async ({ world }, title: string) => {
  await world.project.acs('move', idOf(world, title), 'in-development', '--note', 'not yet');
});

Then('gh was asked to update the branch of the PR, then to merge it when its checks pass', async ({ world }) => {
  expect(outcomes.get(world)).toMatchObject({ code: 0 });
  expect(await changes(world)).toEqual([`pr update-branch ${prLink} --rebase`, `pr merge ${prLink} --auto --squash`]);
});

async function expectRefused(world: World, reason: RegExp): Promise<void> {
  const { code, stderr } = outcomes.get(world)!;
  expect(code).not.toBe(0);
  expect(stderr).toMatch(reason);
  expect(await changes(world)).toEqual([]);
  expect((await world.project.show(world.current)).labels ?? {}).not.toHaveProperty('merge-updates');
}

Then('the move is refused and says that the PR has a conflict', async ({ world }) => {
  await expectRefused(world, /has a conflict/);
});

Then('the move is refused and says that the PR targets another branch', async ({ world }) => {
  await expectRefused(world, /targets under, not main/);
});

Then('{string} is in in-development, and the note names the failed check', async ({ world }, title: string) => {
  expect((await world.project.show(idOf(world, title))).status).toBe('in-development');
  expect((await world.project.summaries(idOf(world, title))).join('\n')).toContain('(on checks-red: fast)');
});

Then('gh was asked to turn auto-merge off', async ({ world }) => {
  expect(await changes(world)).toContain(`pr merge ${prLink} --disable-auto`);
});

Then('the board asks the human about {string} and updates its branch no more', async ({ world }, title: string) => {
  const assumed = async () => (await world.project.summaries(idOf(world, title))).filter((line) => line.includes('main moved again'));
  expect(await assumed()).toHaveLength(1);
  expect(await updates(world)).toBe(3);
  await set(world, 'behind', '1');
  await poll(world);
  expect(await updates(world)).toBe(3);
  expect(await assumed()).toHaveLength(1);
});
