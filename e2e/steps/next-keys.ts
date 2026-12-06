import { expect } from '@playwright/test';
import { Given, When, Then, developing, idOf } from '../support/fixtures.ts';

Given('a project with tasks, a question and a note', async ({ world }) => {
  const asked = await developing(world, 'Asked');
  await world.project.acsAs('developer', asked, 'note', asked, 'A first note.');
  await world.project.acsAs('developer', asked, 'ask', asked, 'Which way?');
  await world.project.acsAs('developer', asked, 'assume', asked, 'The left way.');
  world.remember('Asked', asked);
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

When('the human selects a row with j and opens it with Enter', async ({ world }) => {
  await world.nextKeys.selectRowAndOpen();
});

When('the human selects a row with j', async ({ world }) => {
  await world.nextKeys.selectRow();
});

When('the human presses Escape where the focus is', async ({ world }) => {
  await world.nextKeys.escape();
});

Given('the human has clicked into the box of the question', async ({ world }) => {
  await world.nextDetail.open(idOf(world, 'Asked'));
  await world.nextKeys.clickIntoQuestion();
});

When('the human presses Shift and the question is answered elsewhere', async ({ world }) => {
  const id = idOf(world, 'Asked');
  await world.nextKeys.pressShiftWhileAnswered(() => world.project.acs('answer', id, 'The left way.'));
});

Then('after each action the keyboard focus is on a control of the page', async ({ world }) => {
  world.nextKeys.expectNeverLost();
});

Then('the keyboard focus is on the button that writes a note', async ({ world }) => {
  await world.nextKeys.expectOnNoteButton();
});

Then('the keyboard focus is on the selected row', async ({ world }) => {
  await world.nextKeys.expectOnSelectedRow();
});

Then('no control has the keyboard focus', async ({ world }) => {
  await world.nextKeys.expectOnNothing();
});
