import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { launcherExports } from './otel.ts';
import { liveSession, startTask } from './cmux.ts';

interface ShownSession {
  agent: string;
  prompt?: string;
}

// shownPrompt is how the latest "the human shows the task" marked the prompt
// of the session of agent.
function shownPrompt(world: World, agent: string): string | undefined {
  const sessions = JSON.parse(world.noted.get('shown sessions')!) as ShownSession[];
  return sessions.find((s) => s.agent === agent)?.prompt;
}

// runInSession runs acs with the environment of the session of agent.
export async function runInSession(world: World, agent: string, ...args: string[]) {
  const exported = await launcherExports(world, agent);
  return world.project.acsWithEnv(Object.fromEntries(exported), ...args);
}

// saysUnchanged runs acs prompt --diff in the session of agent. With no
// difference, the command prints one line that says so, and no diff.
export async function saysUnchanged(world: World, agent: string): Promise<void> {
  const { stdout, stderr } = await runInSession(world, agent, 'prompt', '--diff');
  expect(stdout).toBe('your prompt has not changed.\n');
  expect(stderr).not.toContain('your prompt changed');
}

Given('the profile has a second workflow whose rollout is also owned by the deployer', async ({ world }) => {
  const profile = await readFile(join(world.project.dir, 'profile.yaml'), 'utf8');
  const shared = profile.match(/rollout: +\{category: active, owner: deployer\b/g) ?? [];
  expect(shared.length).toBeGreaterThanOrEqual(2);
});

When("the {word}'s note for {word} changes", async ({ world }, agent: string, status: string) => {
  const dir = join(world.project.dir, 'notes', status);
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, `${agent}.md`), 'Check the version after the install.\n');
});

// A note file applies to each workflow that has the status. To change the
// prose of one workflow only, the step gives that workflow's status its own
// activity file.
When("the deployer's note for rollout in the other workflow changes", async ({ world }) => {
  const file = join(world.project.dir, 'profile.yaml');
  const profile = await readFile(file, 'utf8');
  const status = 'rollout: {category: active, owner: deployer, instance: new}\n      done:    {category: done,   final: true}\n    transitions:\n      start:  {from: new, to: rollout,';
  expect(profile).toContain(status);
  await writeFile(file, profile.replace(status, status.replace('instance: new', 'instance: new, activity: other-rollout.md')));
  await writeFile(join(world.project.dir, 'other-rollout.md'), 'Check the operations dashboard.\n');
});

When('the developer asks a question on the task', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'ask', world.current, 'Which colour?');
});

When('the human shows the task', async ({ world }) => {
  const { stdout } = await world.project.acs('show', world.current, '-o', 'json');
  world.noted.set('shown sessions', JSON.stringify(JSON.parse(stdout).sessions));
});

Then("the {word} session's prompt reads {word}", async ({ world }, agent: string, state: string) => {
  expect(shownPrompt(world, agent)).toBe(state);
  const { stdout } = await world.project.acs('show', world.current);
  expect(stdout).toMatch(new RegExp(`^session ${agent}: .*, prompt: ${state}\\b`, 'm'));
});

When("the {word}'s session reports that it used a tool", async ({ world }, agent: string) => {
  const exported = await launcherExports(world, agent);
  await world.project.recordToolUse(agent, world.current, 'Read', Object.fromEntries(exported));
});

When("the {word}'s session runs a command", async ({ world }, agent: string) => {
  const { stderr } = await runInSession(world, agent, 'list');
  world.noted.set('session stderr', stderr);
});

When("the {word}'s session adds a note {string} to the task", async ({ world }, agent: string, text: string) => {
  const exported = await launcherExports(world, agent);
  const { stderr } = await world.project.acsWithEnv(Object.fromEntries(exported), 'note', world.current, text);
  world.noted.set('session stderr', stderr);
});

Then('that command tells the session that its prompt changed', async ({ world }) => {
  expect(world.noted.get('session stderr')).toContain('your prompt changed since this session started');
});

Then("the {word}'s session sees that its prompt has not changed", async ({ world }, agent: string) => {
  await saysUnchanged(world, agent);
});

Given('the session is restored with only its prompt file known', async ({ world }) => {
  await world.project.recordSessionStart('developer', world.current, world.project.runProcess());
});

When('the session asks what changed in its prompt', async ({ world }) => {
  const promptFile = (await launcherExports(world, 'developer')).get('ACS_PROMPT_FILE')!;
  const outcome = await world.project.acsRestoredWith({ ACS_PROMPT_FILE: promptFile }, 'developer', world.current, 'prompt', '--diff');
  world.noted.set('outcome', JSON.stringify(outcome));
});

Then('the answer says that nothing changed', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
  expect(outcome.stdout).toBe('your prompt has not changed.\n');
});

Given('a session whose prompt changed since it started', async ({ world }) => {
  await startTask(world, 'Stale');
  await liveSession(world, 'developer');
  const dir = join(world.project.dir, 'notes', 'in-development');
  await mkdir(dir, { recursive: true });
  await writeFile(join(dir, 'developer.md'), 'Check the version after the install.\n');
});

When('the session writes the note {string} on its task', async ({ world }, text: string) => {
  await rm(world.project.readerAsksFile, { force: true });
  const exported = await launcherExports(world, 'developer');
  const { stderr } = await world.project.acsWithEnv(Object.fromEntries(exported), 'note', world.current, text);
  world.noted.set('session stderr', stderr);
  world.noted.set('note text', text);
});

Then('the command tells the session that its prompt changed', async ({ world }) => {
  expect(world.noted.get('session stderr')).toContain('your prompt changed since this session started');
});

Then('the board file lists the note among the recent events', async ({ world }) => {
  const board = await readFile(join(world.project.dir, 'BOARD.md'), 'utf8');
  const recent = board.slice(board.indexOf('## Recent events'));
  expect(recent).toContain(world.noted.get('note text')!);
});

Then('the command read no raw event from the state', async ({ world }) => {
  const lines = (await readFile(world.project.readerAsksFile, 'utf8')).trim().split('\n');
  expect(lines.length, 'a render and the notices each traced their asks').toBeGreaterThanOrEqual(2);
  expect(lines, 'the raw events that the render and the notices asked for').toEqual(lines.map(() => '0'));
});
