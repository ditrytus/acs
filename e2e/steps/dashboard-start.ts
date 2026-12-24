import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';

Given('a project whose log has a line that cannot be read', async ({ world }) => {
  await world.project.appendToLog('this line is not an event\n');
});

Given('a project and a port that another process holds', async ({ world }) => {
  world.noted.set('port', String(await world.project.takeNextPort()));
});

When('the human starts the dashboard on a free port', async ({ world }) => {
  world.noted.set('start error', await startFailure(world.project.startDashboard()));
});

Given('a project', async () => {});

When('the human starts the dashboard on the port {int}', async ({ world }, port: number) => {
  world.noted.set('start error', await startFailure(world.project.startDashboard(port)));
});

When('the human starts the dashboard on that port', async ({ world }) => {
  const port = Number(world.noted.get('port'));
  world.noted.set('start error', await startFailure(world.project.startDashboard(port)));
});

Then('the start fails and names the line of the log', async ({ world }) => {
  expect(world.noted.get('start error')).toContain('line 2:');
});

Then('the message does not say that a port is taken', async ({ world }) => {
  expect(world.noted.get('start error')).not.toContain('is taken');
});

Then('the start fails and says that the port is taken and how to pick another', async ({ world }) => {
  const message = world.noted.get('start error')!;
  expect(message).toContain(`port ${world.noted.get('port')} is taken`);
  expect(message).toContain('pick a free one with --port N');
});

Then('the message names the command once', async ({ world }) => {
  // A failed start carries the fixture's own words before what acs printed.
  const startError = world.noted.get('start error')?.replace(/^acs dashboard exited with \d+: /, '');
  const message = startError ?? world.noted.get('message')!;
  const command = `acs ${world.noted.get('command') ?? 'dashboard'}`;
  expect(message.split(command).length - 1, message).toBe(1);
});

When('an agent starts the dashboard', async ({ world }) => {
  // A development build lets an agent start the dashboard of a fixture, so the
  // step removes the fixture mark.
  await world.project.unmarkFixture();
  const { code, stderr } = await world.project.acsAsOutcome('developer', '', 'dashboard');
  world.noted.set('code', String(code));
  world.noted.set('message', stderr);
});

Then('the command is refused and says that the dashboard is for the human', async ({ world }) => {
  expect(world.noted.get('code')).not.toBe('0');
  expect(world.noted.get('message')).toContain('dashboard is for the human');
});

Then('the start fails and says that {int} is not a port and names the range', async ({ world }, port: number) => {
  expect(world.noted.get('start error')).toContain(`${port} is not a port; pick one from 1 to 65535`);
});

async function startFailure(start: Promise<string>): Promise<string> {
  try {
    await start;
  } catch (error) {
    return (error as Error).message;
  }
  throw new Error('the dashboard started');
}
