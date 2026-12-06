import { When } from '../support/fixtures.ts';

When('the human resizes the window to {int} pixels wide', async ({ world }, width: number) => {
  await world.next.resizeTo(width);
});

When('the human presses Escape', async ({ world }) => {
  await world.next.press('Escape');
});
