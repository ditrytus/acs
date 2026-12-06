import { expect } from '@playwright/test';
import { commandsOf, readManual } from '../support/manual.ts';
import { Given, When, Then } from '../support/fixtures.ts';

const walkThrough = 'start-a-project.md';
// The pages that walk a reader through a project; the command reference shows the command once, as reference.
const walkThroughPages = ['introduction.md', 'getting-started.md', 'start-a-project.md'];
const isInit = (command: string) => /(^|\s)acs\b.*\binit\b/.test(command);
const initOutput = /^\$ .*acs\b.*\binit\b.*\nwrote profile\.yaml/m;

Given('the manual of the repository', async ({ world }) => {
  world.manual = await readManual();
});

When('the walk-through for a new project is read', async ({ world }) => {
  expect(world.manual![walkThrough]).toBeTruthy();
});

When('its pages are read', async ({ world }) => {
  expect(Object.keys(world.manual!).length).toBeGreaterThan(0);
});

Then('its first command makes the folder a git repository', async ({ world }) => {
  expect(commandsOf(world.manual![walkThrough])[0]).toMatch(/\bgit init\b/);
});

Then('it says that a second start of the coordinator is refused while its session runs', async ({ world }) => {
  const page = world.manual![walkThrough];
  expect(page).toContain('acs start: coordinator already has a live session');
  expect(page).toContain('pass --force-new to start another');
});

Then('the command that makes a folder a project is shown with its output on one page only', async ({ world }) => {
  const pages = Object.entries(world.manual!)
    .filter(([name]) => walkThroughPages.includes(name))
    .filter(([, text]) => commandsOf(text).some(isInit) && initOutput.test(text))
    .map(([name]) => name);
  expect(pages).toEqual([walkThrough]);
});
