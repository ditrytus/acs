import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';

Given('a session of {string}', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  world.remember(title, id);
  await world.project.moveToStatus(id, 'in-development');
  await world.project.recordSessionStart('developer', id, world.project.runProcess());
});

When(/^the session is about to run the shell command ([^]+)$/, async ({ world }, command: string) => {
  world.noted.set('answer', await world.project.refusalOfShellCommand('developer', world.current, command));
});

Then('acs refuses the command and tells the session to end only what it started', async ({ world }) => {
  const { hookSpecificOutput } = JSON.parse(world.noted.get('answer')!);
  expect(hookSpecificOutput.hookEventName).toBe('PreToolUse');
  expect(hookSpecificOutput.permissionDecision).toBe('deny');
  expect(hookSpecificOutput.permissionDecisionReason).toContain('End only what you started');
});

Then('acs does not refuse the command', async ({ world }) => {
  expect(world.noted.get('answer')).toBe('');
});

Then('the history of {string} says that a command was refused', async ({ world }, title: string) => {
  const history = await world.project.summaries(world.tasks.get(title)!);
  expect(history.join('\n')).toContain('had a command refused');
});

Given('a project whose profile removes the forbidden command {string}', async ({ world }, name: string) => {
  await world.project.addToProfile(`forbidden_commands:\n  ${name}: null\n`);
});

Given('a project whose profile adds a forbidden command with a pattern that does not compile', async ({ world }) => {
  await world.project.addToProfile(`forbidden_commands:\n  broken: {pattern: '(', message: 'no'}\n`);
});

When('the project is checked', async ({ world }) => {
  const { code, stdout, stderr } = await world.project.acsOutcome('check');
  world.noted.set('check code', String(code));
  world.noted.set('check output', stdout + stderr);
});

Then('the check fails and names the forbidden command', async ({ world }) => {
  expect(world.noted.get('check code')).not.toBe('0');
  expect(world.noted.get('check output')).toContain('forbidden command broken');
});
