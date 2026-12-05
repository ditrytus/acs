import { expect } from '@playwright/test';
import { Given, When, Then, developing } from '../support/fixtures.ts';

Given('a project with tasks, a question and a note', async ({ world }) => {
  const asked = await developing(world, 'Asked');
  await world.project.acsAs('developer', asked, 'note', asked, 'A first note.');
  await world.project.acsAs('developer', asked, 'ask', asked, 'Which way?');
  await world.project.acsAs('developer', asked, 'assume', asked, 'The left way.');
  world.remember('Quiet', await world.project.createTask('Quiet', { blockedBy: [asked] }));
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
});

When(
  "the human goes through the detail's tabs, writes a note, answers the question, sets a filter and opens and closes a menu, all by keyboard",
  async ({ world }) => {
    await world.nextKeys.walk();
  },
);

When('the human opens the box of a note in the detail by keyboard and closes it with Escape', async ({ world }) => {
  await world.nextKeys.selectRowAndOpen();
  await world.nextKeys.openNoteBoxAndClose();
});

When('the human selects a row with {string} and opens it with Enter', async ({ world }, key: string) => {
  expect(key).toBe('j');
  await world.nextKeys.selectRowAndOpen();
});

Then('after each action the keyboard focus is on a control of the page', async ({ world }) => {
  world.nextKeys.expectNeverLost();
});

Then('the keyboard focus is on the button that writes a note', async ({ world }) => {
  await world.nextKeys.expectOnNoteButton();
});

Then('the keyboard focus is on a control of the page', async ({ world }) => {
  world.nextKeys.expectNeverLost();
});
