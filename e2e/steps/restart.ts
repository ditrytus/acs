import { chmod, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { developing, Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { exists, nextAcsVersion } from '../support/paths.ts';

// The watcher polls every ten seconds and then waits for the file to settle.
const restartTimeout = 30_000;

// Longer than a restart takes: one poll of ten seconds and a settle of two.
const noRestartWindow = 15_000;

Given('the dashboard runs from its own copy of the binary, and is open', async ({ world, $test }) => {
  $test.setTimeout(2 * restartTimeout);
  const url = await world.project.startOwnDashboard();
  world.noted.set('dashboard url', url);
  await world.next.open(url);
});

Given('the dashboard runs from its own copy of the binary, told not to restart', async ({ world }) => {
  const url = await world.project.startOwnDashboard('--no-reexec');
  const version = await world.project.dashboardVersion(url);
  // The last step compares with this version, so it must be the version of a
  // dashboard that answers, from the build before the replacement.
  expect(['not answering', nextAcsVersion]).not.toContain(version);
  world.noted.set('dashboard url', url);
  world.noted.set('dashboard version', version);
});

When('that copy of the binary is replaced by another build', async ({ world }) => {
  await world.next.markLoad();
  await world.project.replaceOwnBinary();
});

// The restart replaces the process image in place, so the version that the
// dashboard reports is what tells the new process from the old one.
Then('the dashboard runs as a new process from the new build', async ({ world }) => {
  const version = () => world.project.dashboardVersion(world.noted.get('dashboard url')!);
  await expect.poll(version, { timeout: restartTimeout }).toBe(nextAcsVersion);
});

Then('the page shows the board again without a reload by the human', async ({ world }) => {
  await world.next.expectLive(restartTimeout);
  await world.next.expectNoReload();
  const id = await world.project.createTask('made after the restart');
  await world.next.expectRow(id, 'made after the restart');
});

// No event shows that a restart did not occur. Thus the step first waits longer
// than a restart takes. The new build stays after a restart, so one read of the
// version at the end is sufficient.
Then('the dashboard still runs from the old build', async ({ world }) => {
  await sleep(noRestartWindow);
  const version = await world.project.dashboardVersion(world.noted.get('dashboard url')!);
  expect(version).toBe(world.noted.get('dashboard version'));
});

// The limit of a check in the scenario of a check that does not end: longer
// than the watcher takes to see the new binary, so that the restart waits
// first.
const checkLimit = 25_000;

const checkFile = (world: World, name: string) => join(world.project.dir, name);

// moveFromPage serves the project from a binary of its own and, on the new
// page, makes the move whose check runs script. The check first records its
// process, so that a step can wait for it and ask for its end.
async function moveFromPage(world: World, script: string): Promise<void> {
  await developing(world, 'checked');
  await world.project.acs('move', world.current, 'review');
  const check = checkFile(world, 'checks/pass.sh');
  await writeFile(check, `#!/bin/sh\necho $$ >'${checkFile(world, 'check.pid')}'\n${script}\n`);
  await chmod(check, 0o755);
  const url = await world.project.startOwnDashboard();
  world.noted.set('dashboard url', url);
  world.noted.set('dashboard version', await world.project.dashboardVersion(url));
  await world.next.open(url);
  await world.next.waitForBoard();
  await world.next.pressMove(world.current, 'accept');
  await world.next.sendBox();
  await expect.poll(() => exists(checkFile(world, 'check.pid'))).toBe(true);
}

const served = (world: World) => world.project.dashboardVersion(world.noted.get('dashboard url')!);

Given('a dashboard whose page started a move with a slow check', async ({ world, $test }) => {
  $test.setTimeout(4 * restartTimeout);
  // The check ends by itself too, so that a failed scenario leaves no process.
  const release = checkFile(world, 'release');
  await moveFromPage(world, `i=0; while [ ! -e '${release}' ] && [ $i -lt 900 ]; do sleep 0.1; i=$((i+1)); done`);
});

Given('a dashboard whose page started a move with a check that does not end', async ({ world, $test }) => {
  $test.setTimeout(4 * restartTimeout);
  world.project.setDashboardEnv({ ACS_FIXTURE_CHECK_LIMIT: `${checkLimit}ms` });
  await moveFromPage(world, 'i=0; while [ $i -lt 900 ]; do sleep 0.1; i=$((i+1)); done');
});

Given('a dashboard with no move in flight', async ({ world, $test }) => {
  $test.setTimeout(2 * restartTimeout);
  const url = await world.project.startOwnDashboard();
  world.noted.set('dashboard url', url);
});

When('a new binary is installed', async ({ world }) => {
  await world.project.replaceOwnBinary();
});

When('a new binary is installed and the limit of the check passes', async ({ world }) => {
  await world.project.replaceOwnBinary();
  await sleep(checkLimit);
});

Then('the dashboard still runs the old version while the check runs', async ({ world }) => {
  await sleep(noRestartWindow);
  expect(await served(world)).toBe(world.noted.get('dashboard version'));
  await world.next.expectHeaderState(`A new version is installed. The restart waits for the move of ${world.current}.`);
});

Then('when the check ends, the move is recorded and the dashboard restarts', async ({ world }) => {
  await writeFile(checkFile(world, 'release'), '');
  await expect.poll(async () => (await world.project.show(world.current)).status).toBe('done');
  await expect.poll(() => served(world), { timeout: restartTimeout }).toBe(nextAcsVersion);
  await world.next.expectNoBox();
});

Then(
  'the check is stopped, the move is refused with a message about the restart, and the dashboard restarts',
  async ({ world }) => {
    await world.next.expectRefusal('restarts on a new version');
    await expect.poll(() => served(world), { timeout: restartTimeout }).toBe(nextAcsVersion);
    const pid = Number(await readFile(checkFile(world, 'check.pid'), 'utf8'));
    expect(() => process.kill(pid, 0)).toThrow('ESRCH');
    expect((await world.project.show(world.current)).status).toBe('review');
  },
);

Then('the dashboard restarts on the new binary', async ({ world }) => {
  await expect.poll(() => served(world), { timeout: restartTimeout }).toBe(nextAcsVersion);
});
