import { execFile } from 'node:child_process';
import { readdir, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { CucumberExpression, ParameterTypeRegistry } from '@cucumber/cucumber-expressions';
import { expect } from '@playwright/test';
import { readScenarios, type Scenario } from '../support/features.ts';
import { Given, Then } from '../support/fixtures.ts';
import { e2eDir } from '../support/paths.ts';

// The features that open the old dashboard and stay in the run all the same.
const openersThatStay = new Map([
  [
    'features/dashboard/restart.feature',
    'it tests the restart of the server, and sees it through the old page',
  ],
]);

const newDashboardFeatures = ['features/dashboard/next.feature', 'features/dashboard/next-actions.feature'];

// The call by which a step opens the old page.
const opensOldPage = /\bdashboard\s*\.\s*open\(/g;

let listed: string[] = [];
let scenarios: Scenario[] = [];

// listRun returns "file › scenario" for each test that the suite runs.
async function listRun(): Promise<string[]> {
  const playwright = join(e2eDir, 'node_modules', '.bin', 'playwright');
  const { stdout } = await promisify(execFile)(playwright, ['test', '--list', '--reporter=json'], {
    cwd: e2eDir,
    maxBuffer: 64 * 1024 * 1024,
  });
  interface Suite {
    title: string;
    file: string;
    specs?: { title: string }[];
    suites?: Suite[];
  }
  const found: string[] = [];
  const walk = (suite: Suite, file: string) => {
    for (const spec of suite.specs ?? []) found.push(`${file} › ${spec.title}`);
    for (const child of suite.suites ?? []) walk(child, file);
  };
  const report: { suites: Suite[] } = JSON.parse(stdout);
  for (const suite of report.suites) walk(suite, suite.file.replace(/\.spec\.js$/, ''));
  return found;
}

// oldPageSteps returns the patterns of the step definitions that open the old
// page. It refuses a call that it cannot give to a pattern.
async function oldPageSteps(): Promise<CucumberExpression[]> {
  const registry = new ParameterTypeRegistry();
  const dir = join(e2eDir, 'steps');
  const patterns: CucumberExpression[] = [];
  for (const name of (await readdir(dir)).filter((n) => n.endsWith('.ts') && n !== 'suite.ts')) {
    const source = await readFile(join(dir, name), 'utf8');
    // Each part after the first starts with one step definition.
    const [head, ...definitions] = source.split(/^(?=(?:Given|When|Then)\()/m);
    expect(head.match(opensOldPage), `${name} opens the old page outside a step`).toBeNull();
    for (const definition of definitions) {
      const end = definition.search(/^\}?\);$/m);
      const body = definition.slice(0, end);
      expect(definition.slice(end).match(opensOldPage), `${name} opens the old page outside a step`).toBeNull();
      if (!body.match(opensOldPage)) continue;
      const pattern = /^\w+\(\s*(?:'((?:\\.|[^'\\])*)'|"((?:\\.|[^"\\])*)")/.exec(body);
      expect(pattern, `${name}: a step that opens the old page has a string pattern`).not.toBeNull();
      const text = (pattern![1] ?? pattern![2]).replace(/\\(['"\\])/g, '$1');
      patterns.push(new CucumberExpression(text, registry));
    }
  }
  expect(patterns.length, 'steps that open the old page').toBeGreaterThan(0);
  return patterns;
}

Given('the list of the scenarios that the suite runs', async ({}) => {
  listed = await listRun();
  scenarios = await readScenarios();
});

Then('no scenario of a feature marked as the old dashboard is in the list', async ({}) => {
  const marked = scenarios.filter((s) => s.oldDashboard).map((s) => `${s.file} › ${s.name}`);
  expect(marked.length, 'marked scenarios').toBeGreaterThan(0);
  expect(listed.filter((test) => marked.includes(test))).toEqual([]);
});

Then('the scenarios of the new dashboard are in the list', async ({}) => {
  for (const file of newDashboardFeatures) {
    const wanted = scenarios.filter((s) => s.file === file && !s.oldDashboard).map((s) => `${file} › ${s.name}`);
    expect(wanted.length, file).toBeGreaterThan(0);
    expect(wanted.filter((test) => !listed.includes(test))).toEqual([]);
  }
});

Given('the feature files of the suite', async ({}) => {
  scenarios = await readScenarios();
});

Then('each feature that is not marked as the old dashboard has no step that opens the old dashboard', async ({}) => {
  const patterns = await oldPageSteps();
  const opening = scenarios
    .filter((s) => !s.oldDashboard && !openersThatStay.has(s.file))
    .filter((s) => s.steps.some((step) => patterns.some((p) => p.match(step))))
    .map((s) => `${s.file} › ${s.name}`);
  expect(opening).toEqual([]);
});
