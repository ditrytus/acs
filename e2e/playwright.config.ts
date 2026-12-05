import { defineConfig } from '@playwright/test';
import { defineBddConfig } from 'playwright-bdd';
import { oldDashboardRuns, oldDashboardTag } from './support/features.ts';

const testDir = defineBddConfig({
  features: 'features/**/*.feature',
  steps: ['steps/*.ts', 'support/fixtures.ts'],
  tags: oldDashboardRuns ? undefined : `not ${oldDashboardTag}`,
});

export default defineConfig({
  testDir,
  globalSetup: './support/build.ts',
  fullyParallel: true,
  // A runner of continuous integration runs only the suite, so it gets all the
  // cores. Elsewhere the default of Playwright, half the cores, stays.
  workers: process.env.CI ? '100%' : undefined,
  reporter: [['list'], ['html', { outputFolder: 'report', open: 'never' }]],
  outputDir: 'test-results',
  use: {
    trace: 'retain-on-failure',
    // Headless Chromium hides its scrollbars, so they take no room and a fault
    // of layout that a human sees does not exist in the suite.
    launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] },
  },
});
