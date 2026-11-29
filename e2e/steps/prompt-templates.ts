import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { outcomeOf, type CliOutcome } from '../support/project.ts';
import { liveSession, startTask } from './cmux.ts';
import { launcherExports } from './otel.ts';

const paragraph = 'Work in the tool repository.';
const bugSentence = 'Reproduce the bug first.';
const linkSentence = 'Read the pull request first.';

const checks = new WeakMap<World, CliOutcome>();

async function writeAgentProse(world: World, agent: string, lines: string[]): Promise<void> {
  const dir = join(world.project.dir, 'agents');
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, `${agent}.md`), `${lines.join('\n')}\n`);
}

// The label repo names a repository of the project, so a task can carry it.
async function declareRepo(world: World): Promise<void> {
  await world.project.appendConfig('repos:\n  tool: {workdir: .}\n');
}

async function labelParagraph(world: World, agent: string): Promise<void> {
  await declareRepo(world);
  await writeAgentProse(world, agent, [`You are the ${agent}.`, '', '{{if label "repo"}}', paragraph, '{{end}}']);
}

async function developerPrompt(world: World, title: string): Promise<string> {
  const { stdout } = await world.project.acs('prompt', '--role', 'developer', '--status', 'in-development', '--task', world.tasks.get(title)!);
  return stdout;
}

Given('a project whose developer prose holds a paragraph for a task with the label {string}', async ({ world }, _label: string) => {
  await labelParagraph(world, 'developer');
});

Given('a project whose coordinator prose holds a paragraph for a task with the label {string}', async ({ world }, _label: string) => {
  await labelParagraph(world, 'coordinator');
});

Given(
  'a project whose developer prose holds one sentence for a bug and one for a task with a link of kind {string}',
  async ({ world }, kind: string) => {
    await writeAgentProse(world, 'developer', [
      'You are the developer.',
      `{{if eq task.type "bug"}}${bugSentence}{{end}}`,
      `{{if link "${kind}"}}${linkSentence}{{end}}`,
    ]);
  },
);

Given('a project whose developer prose names the project\'s prefix and a setting that has a value', async ({ world }) => {
  await world.project.appendConfig('settings:\n  review_team: platform\n');
  await writeAgentProse(world, 'developer', ['Prefix: {{project.prefix}}.', 'Team: {{ setting.review_team }}.']);
});

Given('a project whose developer prose holds a condition that is never closed', async ({ world }) => {
  await writeAgentProse(world, 'developer', ['You are the developer.', '{{if label "repo"}}', paragraph]);
});

Given('a project whose developer prose holds no condition', async ({ world }) => {
  await declareRepo(world);
  await writeAgentProse(world, 'developer', ['You are the developer.']);
});

Given('a task {string} with the label {string} and a task {string} without it', async ({ world }, labeled: string, _label: string, plain: string) => {
  world.remember(labeled, await world.project.createTask(labeled, { labels: ['repo=tool'] }));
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
  checks.set(world, await outcomeOf(world.project.acs('check')));
});

Then('the check fails and names the prose file and the line', async ({ world }) => {
  const outcome = checks.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stdout + outcome.stderr).toContain(`${join('agents', 'developer.md')}:4:`);
});

When('the human labels {string} with {string}', async ({ world }, title: string, label: string) => {
  await world.project.acs('edit', world.tasks.get(title)!, '--label', `${label}=tool`);
});

async function sessionRuns(world: World, ...args: string[]) {
  const exported = await launcherExports(world, 'developer');
  return world.project.acsWithEnv(Object.fromEntries(exported), ...args);
}

Then("the developer's session is told that its prompt changed, and the difference holds the paragraph", async ({ world }) => {
  expect((await sessionRuns(world, 'list')).stderr).toContain('your prompt changed since this session started');
  expect((await sessionRuns(world, 'prompt', '--diff')).stdout).toContain(`+${paragraph}`);
});

Then("the developer's session is not told that its prompt changed", async ({ world }) => {
  expect((await sessionRuns(world, 'list')).stderr).not.toContain('your prompt changed');
  expect((await sessionRuns(world, 'prompt', '--diff')).stdout).toBe('your prompt has not changed.\n');
});
