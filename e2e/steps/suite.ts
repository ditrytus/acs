import { execFile } from 'node:child_process';
import { readFile, readdir, symlink, writeFile } from 'node:fs/promises';
import { createServer } from 'node:net';
import { cpus } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect } from '@playwright/test';
import { fixturePath } from '../support/fixture-path.ts';
import { Given, When, Then } from '../support/fixtures.ts';
import { e2eDir, repoRoot } from '../support/paths.ts';
import { outcomeOf, projectName, servedProject } from '../support/project.ts';
import { writeRecorder } from '../support/scripts.ts';
import { startTask } from './cmux.ts';

const execFileAsync = promisify(execFile);

// listReport returns the JSON report of the list of the suite, made in an
// environment with env. It runs no scenario.
async function listReport(env: NodeJS.ProcessEnv) {
  const playwright = join(e2eDir, 'node_modules', '.bin', 'playwright');
  const { stdout } = await execFileAsync(playwright, ['test', '--list', '--reporter=json'], {
    cwd: e2eDir,
    env,
    maxBuffer: 64 * 1024 * 1024,
  });
  return JSON.parse(stdout) as { config: { workers: number } };
}

// The call by which a step opens the old page.
const opensOldPage = /\bdashboard\s*\.\s*open\(/;

// The files that the old page loaded, at the addresses that served them.
const oldPageFiles = [
  'index.html',
  'style.css',
  'app.js',
  'assumption_actions.js',
  'chip_sessions.js',
  'copy_button.js',
  'dependency_overlay.js',
  'dependency_view.js',
  'done_list.js',
  'emoji_prefix.js',
  'focus_keeper.js',
  'grouping.js',
  'label_filter.js',
  'move_groups.js',
  'notify_toggle.js',
  'panel_resize.js',
  'selection.js',
  'tab_title.js',
  'workflow_collapse.js',
  'vendor/elk-api.js',
  'vendor/elk-worker.min.js',
];

// filesThatOpenTheOldPage returns each feature file that marks a scenario as one
// of the old page, and each step or support file that opens that page.
async function filesThatOpenTheOldPage(): Promise<string[]> {
  const found: string[] = [];
  for (const folder of ['features', 'steps', 'support']) {
    const names = await readdir(join(e2eDir, folder), { recursive: true });
    for (const name of names.filter((n) => /\.(feature|ts)$/.test(n)).sort()) {
      const source = await readFile(join(e2eDir, folder, name), 'utf8');
      const opens = name.endsWith('.feature') ? /^\s*@old-dashboard\b/m.test(source) : opensOldPage.test(source);
      if (opens) found.push(`${folder}/${name}`);
    }
  }
  return found;
}

Given('the feature files and the steps of the suite', async () => {
  expect((await readdir(join(e2eDir, 'features'), { recursive: true })).length).toBeGreaterThan(0);
});

When('they are searched for the old page', async ({ world }) => {
  world.noted.set('old page files', (await filesThatOpenTheOldPage()).join('\n'));
});

Then('no scenario and no step opens it', async ({ world }) => {
  expect(world.noted.get('old page files')).toBe('');
});

When('the browser asks for each file that the old page loaded', async ({ world }) => {
  const url = await world.dashboardUrl();
  const answers: string[] = [];
  for (const file of oldPageFiles) {
    for (const path of [`/${file}`, `/static/${file}`]) {
      const { status } = await world.next.request(new URL(path, url).toString());
      answers.push(`${path} ${status}`);
    }
  }
  world.noted.set('old page answers', answers.join('\n'));
});

Then('none of them is served', async ({ world }) => {
  const answers = world.noted.get('old page answers')!.split('\n');
  expect(answers).toHaveLength(2 * oldPageFiles.length);
  expect(answers.filter((answer) => !answer.endsWith(' 404'))).toEqual([]);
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

Given('a fixture whose first choice of a port is taken by another process', async ({ world }) => {
  // The listener does not keep the worker alive when the scenario fails.
  const other = createServer().unref();
  await new Promise<void>((resolve) => other.listen(0, '127.0.0.1', resolve));
  const { port } = other.address() as { port: number };
  world.noted.set('taken port', String(port));
  const choose = world.project.choosePort;
  world.project.choosePort = async () => {
    world.project.choosePort = choose;
    return port;
  };
});

When('the fixture starts its dashboard', async ({ world }) => {
  world.noted.set('url', await world.dashboardUrl());
});

Then('the dashboard runs and the fixture has its address', async ({ world }) => {
  const url = world.noted.get('url')!;
  expect(new URL(url).port).not.toBe(world.noted.get('taken port'));
  expect(world.project.dashboardState()).toContain('running');
  expect((await servedProject(url))?.name).toBe(projectName);
});
