import { execFile } from 'node:child_process';
import { readFile, readdir, symlink, writeFile } from 'node:fs/promises';
import { cpus } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { CucumberExpression, ParameterTypeRegistry } from '@cucumber/cucumber-expressions';
import { expect } from '@playwright/test';
import { oldDashboardRuns, readScenarios, type Scenario } from '../support/features.ts';
import { fixturePath } from '../support/fixture-path.ts';
import { Given, When, Then } from '../support/fixtures.ts';
import { e2eDir, repoRoot } from '../support/paths.ts';
import { outcomeOf } from '../support/project.ts';
import { writeRecorder } from '../support/scripts.ts';
import { startTask } from './cmux.ts';

const execFileAsync = promisify(execFile);

const newDashboardFeatures = [
  'features/dashboard/next.feature',
  'features/dashboard/next-actions.feature',
  'features/dashboard/next-catch-up.feature',
];

// The call by which a step opens the old page.
const opensOldPage = /\bdashboard\s*\.\s*open\(/g;

// listReport returns the JSON report of the list of the suite, made in an
// environment with env. It runs no scenario.
async function listReport(env: NodeJS.ProcessEnv) {
  const playwright = join(e2eDir, 'node_modules', '.bin', 'playwright');
  const { stdout } = await execFileAsync(playwright, ['test', '--list', '--reporter=json'], {
    cwd: e2eDir,
    env,
    maxBuffer: 64 * 1024 * 1024,
  });
  return JSON.parse(stdout) as { config: { workers: number }; suites: Suite[] };
}

interface Suite {
  title: string;
  file: string;
  specs?: { title: string }[];
  suites?: Suite[];
}

// listRun returns "file › scenario" for each test that the suite runs.
async function listRun(): Promise<string[]> {
  const found: string[] = [];
  const walk = (suite: Suite, file: string) => {
    for (const spec of suite.specs ?? []) {
      // An outline with no placeholder in its name has tests named by example.
      const name = /^Example #\d+$/.test(spec.title) ? suite.title : spec.title;
      found.push(`${file} › ${name}`);
    }
    for (const child of suite.suites ?? []) walk(child, file);
  };
  const report = await listReport(process.env);
  for (const suite of report.suites) walk(suite, suite.file.replace(/\.spec\.js$/, ''));
  return found;
}

const id = (s: Scenario) => `${s.file} › ${s.name}`;

// oldPageSteps returns the patterns of the step definitions that call
// `dashboard.open(`. It fails on such a call in support/, or outside a step
// definition with a string pattern. It does not see a call through another name
// for the page object.
async function oldPageSteps(): Promise<CucumberExpression[]> {
  const registry = new ParameterTypeRegistry();
  const dir = join(e2eDir, 'steps');
  const patterns: CucumberExpression[] = [];
  const support = join(e2eDir, 'support');
  for (const name of (await readdir(support)).filter((n) => n.endsWith('.ts'))) {
    const source = await readFile(join(support, name), 'utf8');
    expect(source.match(opensOldPage), `support/${name} opens the old page outside a step`).toBeNull();
  }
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

Given('the list of the scenarios that the suite runs', async ({ world }) => {
  world.suiteList = await listRun();
  world.scenarios = await readScenarios();
});

Then('no scenario of a feature marked as the old dashboard is in the list', async ({ world }) => {
  const known = world.scenarios!.map(id);
  expect(world.suiteList!.filter((test) => !known.includes(test)), 'tests with no scenario').toEqual([]);
  const marked = world.scenarios!.filter((s) => s.oldDashboard).map(id);
  expect(marked.length, 'marked scenarios').toBeGreaterThan(0);
  const run = marked.filter((test) => world.suiteList!.includes(test));
  expect(run).toEqual(oldDashboardRuns ? marked : []);
});

Then('the scenarios of the new dashboard are in the list', async ({ world }) => {
  for (const file of newDashboardFeatures) {
    const wanted = world.scenarios!.filter((s) => s.file === file && !s.oldDashboard).map(id);
    expect(wanted.length, file).toBeGreaterThan(0);
    expect(wanted.filter((test) => !world.suiteList!.includes(test))).toEqual([]);
  }
});

Given('the feature files of the suite', async ({ world }) => {
  world.scenarios = await readScenarios();
});

Then('each feature that is not marked as the old dashboard has no step that opens the old dashboard', async ({ world }) => {
  const patterns = await oldPageSteps();
  const opening = world.scenarios!
    .filter((s) => !s.oldDashboard)
    .filter((s) => s.steps.some((step) => patterns.some((p) => p.match(step))))
    .map(id);
  expect(opening).toEqual([]);
});

Given('two files of the project that cannot be removed', async ({ world }) => {
  await world.project.keepFile('stuck-one/pinned');
  await world.project.keepFile('stuck-two/pinned');
});

Given('a folder of the project that cannot be listed', async ({ world }) => {
  await world.project.keepFile('unlisted/pinned', 0o000);
});

When('the cleanup of the project runs', async ({ world }) => {
  world.project.disposeLimit = 300;
  await world.project.dispose().then(
    () => world.noted.set('cleanup error', ''),
    (error: Error) => world.noted.set('cleanup error', error.message),
  );
});

Then('the cleanup fails and names both files', async ({ world }) => {
  for (const file of ['stuck-one/pinned', 'stuck-two/pinned']) expect(world.noted.get('cleanup error')).toContain(file);
});

Then('the cleanup fails and names that folder', async ({ world }) => {
  expect(world.noted.get('cleanup error')).toContain('/unlisted');
});

Given('a path on which git is only in a folder with a cmux', async ({ world }) => {
  const folder = await world.project.makeDirectory('acs-path-');
  for (const name of ['cmux', 'git']) await writeRecorder(folder, name);
  // A system folder such as /bin can hold git, so sh gets a folder of its own.
  const shell = await world.project.makeDirectory('acs-path-sh-');
  await symlink('/bin/sh', join(shell, 'sh'));
  world.noted.set('suite path', `${folder}:${shell}`);
});

When('a fixture takes its path from it', async ({ world }) => {
  try {
    world.noted.set('path error', `no error, the path is ${fixturePath(world.noted.get('suite path')!)}`);
  } catch (error) {
    world.noted.set('path error', (error as Error).message);
  }
});

Then('the fixture fails and says that it cannot keep the real cmux away', async ({ world }) => {
  expect(world.noted.get('path error')).toContain('cannot keep the real cmux');
});

// The Go files that the guard reads in place of the engine's own, by name. Line
// 4 of each is the one that names GitHub.
const importer = 'importer.go';
const mentions = new Map([
  ['comment.go', '// The tables of GitHub.'],
  ['string.go', 'var host = "github.com/some/library"'],
  ['identifier.go', 'var githubHost string'],
]);

Given('the Go files of the engine', async ({ world }) => {
  const folder = await world.project.makeDirectory('acs-engine-');
  const files = new Map([[importer, 'import _ "github.com/some/library"'], ...mentions]);
  for (const [name, line] of files) await writeFile(join(folder, name), `package engine\n\n\n${line}\n`);
  world.noted.set('engine folder', folder);
});

When('the guard against naming a trigger source reads them', async ({ world }) => {
  const env = { ...process.env, NAMING_GUARD_ROOT: world.noted.get('engine folder')! };
  const args = ['test', '-count=1', '-run', '^TestEngineNamesNoGitHub$', './cmd/acs'];
  const { code, stdout, stderr } = await outcomeOf(execFileAsync('go', args, { cwd: repoRoot, env }));
  world.noted.set('guard code', String(code));
  world.noted.set('guard output', stdout + stderr);
});

Then('an import of a library is accepted', async ({ world }) => {
  expect(world.noted.get('guard output')).toContain('comment.go:4:');
  expect(world.noted.get('guard output')).not.toContain(importer);
});

Then('a mention of that source in code or in a comment is refused', async ({ world }) => {
  expect(world.noted.get('guard code')).not.toBe('0');
  for (const name of mentions.keys()) expect(world.noted.get('guard output')).toContain(`${name}:4:`);
});

Given('the suite runs where continuous integration says so', async ({ world }) => {
  world.noted.set('suite CI', 'true');
});

When('the suite starts', async ({ world }) => {
  const report = await listReport({ ...process.env, CI: world.noted.get('suite CI') });
  world.noted.set('suite workers', String(report.config.workers));
});

Then('it uses as many workers as the machine has cores', async ({ world }) => {
  expect(world.noted.get('suite workers')).toBe(String(cpus().length));
});

Given('a project of the suite with the fake cmux', async ({ world }) => {
  await world.project.useFakeCmux();
});

When('acs starts a session in the project', async ({ world }) => {
  await world.project.recordNodeStarts();
  await startTask(world, 'One');
});

When('two sessions start at the same time', async ({ world }) => {
  const ids: string[] = [];
  for (const title of ['One', 'Two']) ids.push(await world.project.createTask(title, { type: 'session' }));
  await Promise.all(ids.map((id) => world.project.acsAs('coordinator', id, 'move', id, 'in-development')));
  world.noted.set('started tasks', ids.join(' '));
});

Then('the fake cmux recorded the calls', async ({ world }) => {
  const commands = (await world.project.cmuxCalls()).map(([command]) => command);
  expect(commands).toContain('new-workspace');
});

Then('no call to cmux started a node process', async ({ world }) => {
  expect(await world.project.nodeStarts()).toEqual([]);
});

Then('the fake cmux holds both workspaces', async ({ world }) => {
  const { workspaces } = await world.project.fakeCmux();
  for (const id of world.noted.get('started tasks')!.split(' ')) {
    expect(workspaces.filter((w) => w.title.split(' ').includes(id)), `workspaces of ${id}`).toHaveLength(1);
  }
});
