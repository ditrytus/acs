import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import { nextAcsVersion } from '../support/paths.ts';

// The watcher polls every ten seconds and then waits for the file to settle.
const restartTimeout = 30_000;

Given('the dashboard runs from its own copy of the binary, and is open', async ({ world, $test }) => {
  $test.setTimeout(2 * restartTimeout);
  const url = await world.project.startRestartingDashboard();
  world.noted.set('dashboard url', url);
  await world.dashboard.open(url);
  await world.dependencyView.switchTo('workflows');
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
