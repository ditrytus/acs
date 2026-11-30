import { defineConfig } from '@playwright/test';
import { defineBddConfig } from 'playwright-bdd';

const testDir = defineBddConfig({
  features: 'features/**/*.feature',
  steps: ['steps/*.ts', 'support/fixtures.ts'],
  tags: process.env.ACS_E2E_OLD_DASHBOARD ? undefined : 'not @old-dashboard',
});

export default defineConfig({
  testDir,
  globalSetup: './support/build.ts',
  fullyParallel: true,
  reporter: [['list'], ['html', { outputFolder: 'report', open: 'never' }]],
  outputDir: 'test-results',
  use: { trace: 'retain-on-failure' },
});
