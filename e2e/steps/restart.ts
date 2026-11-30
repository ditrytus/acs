import { setTimeout as sleep } from 'node:timers/promises';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { nextAcsVersion } from '../support/paths.ts';

// The watcher polls every ten seconds and then waits for the file to settle.
const restartTimeout = 30_000;

// Longer than a restart takes: one poll of ten seconds and a settle of two.
const noRestartWindow = 15_000;

Given('the dashboard runs from its own copy of the binary, and is open', async ({ world, $test }) => {
  $test.setTimeout(2 * restartTimeout);
  const url = await world.project.startOwnDashboard();
  world.noted.set('dashboard url', url);
  await world.dashboard.open(url);
  await world.dependencyView.switchTo('workflows');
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
  await world.dashboard.markLoad();
  await world.project.replaceOwnBinary();
});

// The restart replaces the process image in place, so the version that the
// dashboard reports is what tells the new process from the old one.
Then('the dashboard runs as a new process from the new build', async ({ world }) => {
  const version = () => world.project.dashboardVersion(world.noted.get('dashboard url')!);
  await expect.poll(version, { timeout: restartTimeout }).toBe(nextAcsVersion);
});

Then('the page shows the board again without a reload by the human', async ({ world }) => {
  await world.dashboard.expectLive(restartTimeout);
  await world.dashboard.expectNoReload();
  const id = await world.project.createTask('made after the restart');
  await world.dashboard.expectTaskInStatusOf(id, 'draft', 'delivery', restartTimeout);
});

// No event shows that a restart did not occur. Thus the step first waits longer
// than a restart takes. The new build stays after a restart, so one read of the
// version at the end is sufficient.
Then('the dashboard still runs from the old build', async ({ world }) => {
  await sleep(noRestartWindow);
  const version = await world.project.dashboardVersion(world.noted.get('dashboard url')!);
  expect(version).toBe(world.noted.get('dashboard version'));
});
