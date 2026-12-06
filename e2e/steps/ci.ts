import { expect } from '@playwright/test';
import { readAgentGuide, namesWord, readBinaryCommands, readManualPage, sectionOf, readMakefile, readModuleFile, makeTargetsOf, publicOnly, readsSecret, readWorkflow, requiredTargets, targetsOf, targetsWithRecipe, type Step, type Workflow } from '../support/ci.ts';
import { readManual } from '../support/manual.ts';
import { Given, When, Then } from '../support/fixtures.ts';
import { flat } from './prompt.ts';

const unitStep = 'make test-unit';

Given('the workflow file of the repository and its Makefile', async ({ world }) => {
  world.workflow = await readWorkflow();
  world.makefile = await readMakefile();
});

Given(/^the unit tests run only (.*)$/, async ({ world }, way: string) => {
  const { jobs } = world.workflow!;
  for (const job of Object.values(jobs)) job.steps = job.steps?.filter((step) => step.run !== unitStep);
  const changed: Record<string, Step> = {
    'in a job that a merge does not need': { run: unitStep },
    'on some events': { run: unitStep, if: "github.event_name == 'push'" },
    'with their failure ignored': { run: `${unitStep} || true` },
    'in a step that may fail': { run: unitStep, 'continue-on-error': true },
  };
  if (way === 'in a job that only some events run') {
    jobs.fast.if = "github.event_name == 'push'";
    jobs.fast.steps!.push({ run: unitStep });
    return;
  }
  expect(Object.keys(changed)).toContain(way);
  if (way === 'in a job that a merge does not need') jobs.extra = { steps: [changed[way]] };
  else jobs.fast.steps!.push(changed[way]);
});

When('the test targets of the full check are compared with the jobs of the workflow', async ({ world }) => {
  world.checkTargets = targetsOf(world.makefile!, 'check');
});

const notRun = (checkTargets: string[], run: Set<string>) => checkTargets.filter((target) => !run.has(target));

Then('every test target is run by a job', async ({ world }) => {
  expect(world.checkTargets).toEqual(expect.arrayContaining(['test-claude-code', 'test-e2e', 'test-unit']));
  expect(notRun(world.checkTargets!, requiredTargets(world.workflow!)), 'targets of make check that no required job runs').toEqual([]);
});

When(/^the workflow is read$|^its jobs are read$/, async ({ world }) => {
  expect(Object.keys(world.workflow!.jobs).length).toBeGreaterThan(0);
});

Then('a job runs the target of the Makefile that tests with the race detector', async ({ world }) => {
  const targets = targetsWithRecipe(world.makefile!, /\bgo test\b.*-race\b/);
  expect(targets, 'targets of the Makefile that run go test with -race').toHaveLength(1);
  const jobs = Object.entries(world.workflow!.jobs).filter(([, job]) => makeTargetsOf(job).has(targets[0]));
  expect(jobs.map(([name]) => name)).toEqual(['race']);
});

Then('the job with the race detector has the same condition as the other jobs', async ({ world }) => {
  const { race } = world.workflow!.jobs;
  expect(race, 'a job named race').toBeDefined();
  expect(race.if).toBe(publicOnly);
});

Then('the unit tests count as not run', async ({ world }) => {
  expect(notRun(world.checkTargets!, requiredTargets(world.workflow!))).toContain('test-unit');
});

Given('the full check also runs a test target that needs the build first', async ({ world }) => {
  world.makefile = [
    'check: test-race',
    'build:',
    '\tgo build ./...',
    'test-race: build',
    '\tgo test -race ./...',
    '',
  ].join('\n');
});

When('the test targets of the full check are listed', async ({ world }) => {
  world.checkTargets = targetsOf(world.makefile!, 'check');
});

Then('the list names that test target', async ({ world }) => {
  expect(world.checkTargets).toContain('test-race');
});

Given('the workflow file of the repository', async ({ world }) => {
  world.workflow = await readWorkflow();
});

Given(/^the workflow reads (a secret for all of its jobs|all of the secrets in one value)$/, async ({ world }, secret: string) => {
  if (secret === 'a secret for all of its jobs') Object.assign(world.workflow!, { env: { TOKEN: '${{ secrets.TOKEN }}' } });
  else Object.assign(world.workflow!.jobs.fast, { env: { TOKEN: '${{ secrets }}' } });
});

Then('the workflow counts as reading a secret', async ({ world }) => {
  expect(readsSecret(world.workflow!)).toBe(true);
});

Then('no job reads a secret, and no job runs for a pull request with the rights of the target', async ({ world }) => {
  const workflow = world.workflow!;
  const jobs = Object.values(workflow.jobs);
  expect(readsSecret(workflow), 'an expression that reads a secret').toBe(false);
  expect(jobs.filter((job) => job.secrets !== undefined), 'jobs that pass secrets on').toEqual([]);
  expect(Object.keys(workflow.on as object).sort()).toEqual(['pull_request', 'push']);
  expect(workflow.permissions).toEqual({ contents: 'read' });
  expect(jobs.filter((job) => job.permissions !== undefined), 'jobs with rights of their own').toEqual([]);
});

const runnersOf = (workflow: Workflow) => Object.entries(workflow.jobs).map(([name, job]) => ({ name, runsOn: String(job['runs-on']) }));

Then('every job runs on Linux', async ({ world }) => {
  expect(runnersOf(world.workflow!).filter((job) => !job.runsOn.startsWith('ubuntu-')), 'jobs that do not run on Linux').toEqual([]);
});

Then('no job runs on macOS', async ({ world }) => {
  expect(runnersOf(world.workflow!).filter((job) => job.runsOn.includes('macos')), 'jobs that run on macOS').toEqual([]);
});

Given('the guide for agents of the repository and its workflow file', async ({ world }) => {
  world.agentGuide = await readAgentGuide();
  world.workflow = await readWorkflow();
});

Given('the module file of the repository', async ({ world }) => {
  world.moduleFile = await readModuleFile();
});

When('the module file is read', async ({ world }) => {
  expect(world.moduleFile).toBeTruthy();
});

Then('it names a toolchain of go 1.26.5 or later', async ({ world }) => {
  // `go mod tidy` removes a toolchain line that is not above the go line.
  const version = /^toolchain go(\d+)\.(\d+)\.(\d+)$/m.exec(world.moduleFile!) ?? /^go (\d+)\.(\d+)\.(\d+)$/m.exec(world.moduleFile!);
  expect(version, 'the Go version of the module file').not.toBeNull();
  const [major, minor, patch] = version!.slice(1).map(Number);
  expect(major * 1_000_000 + minor * 1_000 + patch).toBeGreaterThanOrEqual(1_026_005);
});

Given('the guide for agents of the repository', async ({ world }) => {
  world.agentGuide = await readAgentGuide();
});

Then('the rule on the race run names the toolchain of the module file', async ({ world }) => {
  const rules = world.agentGuide!.split('\n').filter((line) => line.includes('go test -race'));
  expect(rules).toHaveLength(1);
  expect(rules[0]).toContain('the toolchain of `go.mod`');
});

When('the guide is read', async ({ world }) => {
  expect(world.agentGuide).toBeTruthy();
});

Then('it says that continuous integration runs the whole check', async ({ world }) => {
  expect(world.agentGuide).toContain('CI runs the whole check on every push to a pull request and to `main`');
  expect(Object.keys(world.workflow!.on as object)).toEqual(expect.arrayContaining(['pull_request', 'push']));
});

Then('it does not require the whole check before a hand-over', async ({ world }) => {
  const sentences = world.agentGuide!.split(/(?<=[.;])\s+|\n/);
  expect(sentences.filter((s) => /make check|whole check/i.test(s) && /hand(s|ed|ing)?[- ]?(\w+ ){0,2}over/i.test(s))).toEqual([]);
});

Given('the manual of the repository', async ({ world }) => {
  world.manualPage = await readManualPage('command-reference');
  world.manual = await readManual();
});

When('the section of the checkpoint command is read', async ({ world }) => {
  world.manualSection = sectionOf(world.manualPage!, '`acs checkpoint`');
});

When('the section of the start command is read', async ({ world }) => {
  world.manualSection = sectionOf(world.manualPage!, '`acs start`');
});

Then('it says that the push flag alone decides whether the checkpoint is pushed', async ({ world }) => {
  const text = flat(world.manualSection!);
  expect(text).toContain('Only `--push` decides');
  expect(text).not.toMatch(/checkpoint: (local|off)/);
});

Then('it says that a session whose process runs refuses a second start', async ({ world }) => {
  const text = flat(world.manualSection!);
  expect(text).toContain('a second `acs start TYPE` refuses outright');
  expect(text).toContain("The session's process decides whether it is live");
});

Then('it does not name the title of a workspace as what decides', async ({ world }) => {
  expect(flat(world.manualSection!)).not.toMatch(/finding its workspace by title|no such workspace/);
});

When('the section of the stop guard is read', async ({ world }) => {
  world.manualSection = sectionOf(world.manual!['agents.md'], 'Watching');
});

Then('it says that a second stop with no progress ends the session', async ({ world }) => {
  const text = flat(world.manualSection!);
  expect(text).toContain('A second stop with no progress ends the session');
  expect(text).not.toMatch(/past 10 refusals in a row with no progress/i);
});

Then('no page says that a session that recorded no process counts as alive', async ({ world }) => {
  // The three conditions under which acs does not look for the process and is right to call the session alive.
  const knownCause = /cannot read the process table|has no name|is not known/i;
  const found: string[] = [];
  for (const [name, text] of Object.entries(world.manual!)) {
    if (name === 'CHANGELOG.md') continue;
    for (const sentence of text.split(/\n\s*\n/).flatMap((paragraph) => flat(paragraph).split(/(?<=[.!?])\s+(?=[A-Z`])/))) {
      const about = /\b(?:no recorded process|recorded no process|no process on record)\b/i.test(sentence);
      if (about && /\balive\b/i.test(sentence) && !knownCause.test(sentence)) found.push(`${name}: ${sentence}`);
    }
  }
  expect(found).toEqual([]);
});

Given('the commands of the binary with their flags', async ({ world }) => {
  world.binaryCommands = await readBinaryCommands();
});

When('the command reference of the manual is read', async ({ world }) => {
  world.manualPage = await readManualPage('command-reference');
});

Then('the section of each command names each of its flags', async ({ world }) => {
  const missing: string[] = [];
  for (const { name, flags } of world.binaryCommands!) {
    const section = sectionOf(world.manualPage!, `\`acs ${name}\``);
    for (const flag of flags) if (!namesWord(section, flag)) missing.push(`acs ${name} ${flag}`);
  }
  expect(missing).toEqual([]);
});

Given('the manual of the repository without its changelog', async ({ world }) => {
  world.binaryCommands = await readBinaryCommands();
  world.manual = await readManual();
  delete world.manual['CHANGELOG.md'];
});

Then('every command of the binary is named', async ({ world }) => {
  const text = Object.values(world.manual!).join('\n');
  const missing = world.binaryCommands!.filter((c) => !namesWord(text, `acs ${c.name}`)).map((c) => c.name);
  expect(missing).toEqual([]);
});

When(/^the page on (durability|troubleshooting) is read$/, async ({ world }, name: string) => {
  // A paragraph is wrapped across lines: join them so that a sentence is one string.
  world.manualPage = (await readManualPage(name)).replace(/(?<!\n)\n(?!\n)/g, ' ');
  expect(world.manualPage).toBeTruthy();
});

Then('it says that every read refuses the log until the repair command runs', async ({ world }) => {
  expect(world.manualPage).toMatch(/every read[^.]*refuses the log until `acs repair` runs/i);
});

Then('it does not say that a read removes the partial line', async ({ world }) => {
  const sentences = world.manualPage!.split(/(?<=[.;])\s+/);
  expect(sentences.filter((s) => /partial/i.test(s) && /remov/i.test(s) && !/acs repair/.test(s) && !/No read removes/.test(s))).toEqual([]);
  expect(world.manualPage).not.toMatch(/removes the partial event automatically/);
});

Then("its sections on a session's window describe a tab in the workspace of the task", async ({ world }) => {
  const page = world.manualPage!;
  expect(page).toContain('no tab "TAB" in a workspace titled "TITLE"');
  for (const old of ['no workspace is titled', 'titles more than one workspace', 'its own title together', "windows that carry the session's title"]) {
    expect(page, `the old text: ${old}`).not.toContain(old);
  }
});
