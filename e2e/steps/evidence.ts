import { readFile } from 'node:fs/promises';
import { expect, type TestInfo } from '@playwright/test';
import { keepDashboardEvidence } from '../support/evidence.ts';
import { When, Then } from '../support/fixtures.ts';

const kept = (testInfo: TestInfo, name: string) => readFile(testInfo.outputPath(name), 'utf8');

When('the suite keeps the evidence of this scenario', async ({ world, $testInfo }) => {
  await keepDashboardEvidence($testInfo, world.dashboard, world.project);
});

Then('the evidence says that the server runs and the page follows its stream', async ({ world, $testInfo }) => {
  const last = await world.project.lastSequence();
  const state = await kept($testInfo, 'state.txt');
  expect(state).toContain(`page: stream live, drawn to event ${last}\n`);
  expect(state).toMatch(/^dashboard: running, pid \d+$/m);
});

Then("the evidence holds the board's last event", async ({ world, $testInfo }) => {
  const lines = (await kept($testInfo, 'board.log')).trim().split('\n');
  expect(Number(JSON.parse(lines.at(-1)!).sequence)).toBe(await world.project.lastSequence());
});

Then("the evidence lists the page's browser process", async ({ $testInfo }) => {
  expect(await kept($testInfo, 'processes.txt')).toContain('--type=renderer');
});
