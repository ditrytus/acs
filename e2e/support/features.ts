import { readdir, readFile } from 'node:fs/promises';
import { join, relative } from 'node:path';
import { AstBuilder, compile, GherkinClassicTokenMatcher, Parser } from '@cucumber/gherkin';
import { IdGenerator } from '@cucumber/messages';
import { e2eDir } from './paths.ts';

// The tag of a scenario of the old dashboard. The server does not serve that
// page, so these scenarios fail if they run; they stay only until the page's
// code is removed.
export const oldDashboardTag = '@old-dashboard';

// Whether the suite runs the scenarios of the old dashboard. It takes effect
// when bddgen makes the tests.
export const oldDashboardRuns = process.env.ACS_E2E_OLD_DASHBOARD === '1';

export interface Scenario {
  // file is the feature file, relative to the suite's folder.
  file: string;
  name: string;
  steps: string[];
  oldDashboard: boolean;
}

// readScenarios returns the scenarios of every feature file of the suite, each
// with the steps of its background and the tags of its feature.
export async function readScenarios(): Promise<Scenario[]> {
  const root = join(e2eDir, 'features');
  const names = await readdir(root, { recursive: true });
  const newId = IdGenerator.uuid();
  const parser = new Parser(new AstBuilder(newId), new GherkinClassicTokenMatcher());
  const scenarios: Scenario[] = [];
  for (const name of names.filter((n) => n.endsWith('.feature')).sort()) {
    const path = join(root, name);
    const file = relative(e2eDir, path);
    const document = parser.parse(await readFile(path, 'utf8'));
    for (const pickle of compile(document, file, newId)) {
      scenarios.push({
        file,
        name: pickle.name,
        steps: pickle.steps.map((step) => step.text),
        oldDashboard: pickle.tags.some((tag) => tag.name === oldDashboardTag),
      });
    }
  }
  return scenarios;
}
