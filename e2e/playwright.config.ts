import { defineConfig } from '@playwright/test';
import { defineBddConfig } from 'playwright-bdd';

const testDir = defineBddConfig({
  features: 'features/**/*.feature',
  steps: ['steps/*.ts', 'support/fixtures.ts'],
});

export default defineConfig({
  testDir,
  globalSetup: './support/build.ts',
  fullyParallel: true,
  reporter: [['list'], ['html', { outputFolder: 'report', open: 'never' }]],
  outputDir: 'test-results',
  use: { trace: 'retain-on-failure' },
});
