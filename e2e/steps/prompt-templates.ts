import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf } from '../support/project.ts';
import { checkOutcome, outcomes, writeProse } from './check.ts';
import { liveSession, startTask } from './cmux.ts';
import { runInSession, saysUnchanged } from './prompt-stale.ts';

const paragraph = 'Work in the tool repository.';
const bugSentence = 'Reproduce the bug first.';
const linkSentence = 'Read the pull request first.';

const agentFile = (agent: string) => join('agents', `${agent}.md`);

// The key of the line of the developer's prose that the check must name.
const badLine = 'bad line';

// A label repo=tool names a repository of the project, so a task can carry it.
const labelValue = 'tool';

async function declareRepo(world: World): Promise<void> {
  await world.project.appendConfig(`repos:\n  ${labelValue}: {workdir: .}\n`);
}

async function labelParagraph(world: World, agent: string, label: string): Promise<void> {
  await declareRepo(world);
  await writeProse(world, agentFile(agent), [`You are the ${agent}.`, '', `{{if label "${label}"}}`, paragraph, '{{end}}'].join('\n'));
}

async function developerPrompt(world: World, title: string): Promise<string> {
  const { stdout } = await world.project.acs('prompt', '--role', 'developer', '--status', 'in-development', '--task', world.tasks.get(title)!);
  return stdout;
}

Given('a project whose developer prose holds a paragraph for a task with the label {string}', async ({ world }, label: string) => {
  await labelParagraph(world, 'developer', label);
});

Given('a project whose coordinator prose holds a paragraph for a task with the label {string}', async ({ world }, label: string) => {
  await labelParagraph(world, 'coordinator', label);
});

Given(
  'a project whose developer prose holds one sentence for a bug and one for a task with a link of kind {string}',
  async ({ world }, kind: string) => {
    const lines = ['You are the developer.', `{{if eq task.type "bug"}}${bugSentence}{{end}}`, `{{if link "${kind}"}}${linkSentence}{{end}}`];
    await writeProse(world, agentFile('developer'), lines.join('\n'));
  },
);

Given('a project whose developer prose names the project\'s prefix and a setting that has a value', async ({ world }) => {
  await world.project.appendConfig('settings:\n  review_team: platform\n');
  await writeProse(world, agentFile('developer'), 'Prefix: {{project.prefix}}.\nTeam: {{ setting.review_team }}.');
});

Given('a project whose developer prose holds {string}', async ({ world }, text: string) => {
  world.noted.set(badLine, '2');
  await writeProse(world, agentFile('developer'), `You are the developer.\n${text}`);
});

Given('a project whose developer prose holds a condition that is never closed', async ({ world }) => {
  world.noted.set(badLine, '4');
  await writeProse(world, agentFile('developer'), ['You are the developer.', '{{if label "repo"}}', paragraph].join('\n'));
});

Given('a project whose developer prose holds no condition', async ({ world }) => {
  await declareRepo(world);
  await writeProse(world, agentFile('developer'), 'You are the developer.');
});

Given('a task {string} with the label {string} and a task {string} without it', async ({ world }, labeled: string, label: string, plain: string) => {
  world.remember(labeled, await world.project.createTask(labeled, { labels: [`${label}=${labelValue}`] }));
  world.remember(plain, await world.project.createTask(plain));
});

Given('a bug {string} with no link and a feature {string} with a link of kind {string}', async ({ world }, bug: string, feature: string, kind: string) => {
  world.remember(bug, await world.project.createTask(bug, { type: 'bug' }));
  const id = await world.project.createTask(feature, { type: 'feature' });
  world.remember(feature, id);
  await world.project.acs('link', id, kind, 'https://example.com/pr/1');
});

Given('a task {string} in in-development with a developer session whose prompt is current', async ({ world }, title: string) => {
  await world.project.useFakeCmux();
  await startTask(world, title);
  await liveSession(world, 'developer');
});

Then("the developer's prompt for {string} holds the paragraph", async ({ world }, title: string) => {
  expect(await developerPrompt(world, title)).toContain(paragraph);
});

Then("the developer's prompt for {string} does not", async ({ world }, title: string) => {
  const text = await developerPrompt(world, title);
  expect(text).toContain('You are the developer.');
  expect(text).not.toContain(paragraph);
  expect(text).not.toContain('{{');
});

Then("the developer's prompt for {string} holds only the sentence for a bug", async ({ world }, title: string) => {
  const text = await developerPrompt(world, title);
  expect(text).toContain(bugSentence);
  expect(text).not.toContain(linkSentence);
});

Then("the developer's prompt for {string} holds only the sentence for a link", async ({ world }, title: string) => {
  const text = await developerPrompt(world, title);
  expect(text).toContain(linkSentence);
  expect(text).not.toContain(bugSentence);
});

Then("the developer's prompt holds both values", async ({ world }) => {
  const { stdout } = await world.project.acs('prompt', '--role', 'developer');
  expect(stdout).toContain('Prefix: E.');
  expect(stdout).toContain('Team: platform.');
});

Then("the coordinator's prompt does not hold the paragraph", async ({ world }) => {
  const { stdout } = await world.project.acs('prompt', '--role', 'coordinator');
  expect(stdout).toContain('You are the coordinator.');
  expect(stdout).not.toContain(paragraph);
});

When('the human checks the project', async ({ world }) => {
  outcomes.set(world, await outcomeOf(world.project.acs('check')));
});

Then('the check fails and names the prose file and the line', async ({ world }) => {
  const outcome = checkOutcome(world);
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain(`${agentFile('developer')}:${world.noted.get(badLine)}:`);
});

When('the human labels {string} with {string}', async ({ world }, title: string, label: string) => {
  await world.project.acs('edit', world.tasks.get(title)!, '--label', `${label}=${labelValue}`);
});

Then("the developer's session is told that its prompt changed, and the difference holds the paragraph", async ({ world }) => {
  expect((await runInSession(world, 'developer', 'list')).stderr).toContain('your prompt changed since this session started');
  expect((await runInSession(world, 'developer', 'prompt', '--diff')).stdout).toContain(`+${paragraph}`);
});

Then("the developer's session is not told that its prompt changed", async ({ world }) => {
  expect((await runInSession(world, 'developer', 'list')).stderr).not.toContain('your prompt changed');
  await saysUnchanged(world, 'developer');
});
