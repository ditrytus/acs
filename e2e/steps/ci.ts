import { expect } from '@playwright/test';
import { readMakefile, readWorkflow, requiredTargets, targetsOf, type Workflow } from '../support/ci.ts';
import { Given, When, Then } from '../support/fixtures.ts';

let workflow: Workflow;
let makefile: string;
let notRun: string[];
let checkTargets: string[];

// A scenario runs from its first step to its last in one worker, so its steps
// share these values.
Given('the workflow file of the repository and its Makefile', async () => {
  workflow = await readWorkflow();
  makefile = await readMakefile();
});

When('the test targets of the full check are compared with the jobs of the workflow', async () => {
  checkTargets = targetsOf(makefile, 'check');
  const run = requiredTargets(workflow);
  notRun = checkTargets.filter((target) => !run.has(target));
});

Then('every test target is run by a job', async () => {
  expect(checkTargets).toEqual(expect.arrayContaining(['test-claude-code', 'test-e2e', 'test-unit']));
  expect(notRun, 'targets of make check that no required job runs').toEqual([]);
});

Given('the workflow file of the repository', async () => {
  workflow = await readWorkflow();
});

let read: string;

When('its jobs are read', async () => {
  read = JSON.stringify(workflow.jobs);
});

Then('no job reads a secret, and no job runs for a pull request with the rights of the target', async () => {
  const jobs = Object.values(workflow.jobs);
  expect(jobs.length).toBeGreaterThan(0);
  expect(read, 'an expression that reads a secret').not.toMatch(/\bsecrets\b\s*[.[)]/);
  expect(jobs.filter((job) => job.secrets !== undefined), 'jobs that pass secrets on').toEqual([]);
  expect(Object.keys(workflow.on as object).sort()).toEqual(['pull_request', 'push']);
  expect(workflow.permissions).toEqual({ contents: 'read' });
  expect(jobs.filter((job) => job.permissions !== undefined), 'jobs with rights of their own').toEqual([]);
});
