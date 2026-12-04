import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { openWithSavedView, openWithSavedViews } from './next-views.ts';

const ROCKET = '🚀';
// A word of the keywords of one emoji, and not of its name.
const KEYWORD = { word: 'gesundheit', emoji: '🤧' };

// openWithOnlyViews opens the page with only "Needs you" and the views first and
// second, in this order, so that the key 2 is the key of the view first.
async function openWithOnlyViews(world: World, first: string, second: string): Promise<void> {
  await openWithSavedViews(world, first, second);
  await world.next.removeView('All tasks');
  await world.next.expectViewOrder(['Needs you', first, second]);
}

async function chooseRocket(world: World, view: string): Promise<void> {
  await world.next.openEmojiPicker(view);
  await world.next.searchEmoji('rocket');
  await world.next.chooseFirstEmoji();
}

Given('the new dashboard is open with the emoji picker of a view open', async ({ world }) => {
  await openWithSavedView(world, 'Mine');
  await world.next.openEmojiPicker('Mine');
});

Given('the new dashboard is open with the saved views {string} and {string}, in this order', async ({ world }, first: string, second: string) => {
  await openWithOnlyViews(world, first, second);
});

Given(
  'the new dashboard is open, the view {string} is above the view {string} and has the rocket emoji',
  async ({ world }, upper: string, lower: string) => {
    await openWithOnlyViews(world, lower, upper);
    await world.next.dragViewAbove(upper, lower);
    await world.next.expectViewAbove(upper, lower);
    await chooseRocket(world, upper);
    await world.next.expectViewEmoji(upper, ROCKET);
  },
);

When(
  'the human opens the emoji picker of the view {string}, types {string} and chooses the first emoji',
  async ({ world }, view: string, word: string) => {
    await world.next.openEmojiPicker(view);
    await world.next.searchEmoji(word);
    await world.next.chooseFirstEmoji();
  },
);

When('the human opens the emoji picker of the view {string}', async ({ world }, view: string) => {
  await world.next.openEmojiPicker(view);
});

When('the human opens the emoji picker of a view', async ({ world }) => {
  await world.next.openEmojiPicker('All tasks');
});

Then('the list of the picker cannot scroll sideways', async ({ world }) => {
  await world.next.expectPickerNotSideways();
});

Then('the last emoji of the first row is whole', async ({ world }) => {
  await world.next.expectPickerRowWhole();
});

When('the human moves to an emoji of the picker and presses the key {string}', async ({ world }, key: string) => {
  await world.next.pressOnPickerEmoji(key);
});

When('the human clicks a heading of the picker and presses the key {string}', async ({ world }, key: string) => {
  await world.next.pressAfterPickerHeading(key);
});

When('the human moves the focus out of the open picker and presses the key {string}', async ({ world }, key: string) => {
  await world.next.pressOutsideOpenPicker(key);
});

Then('the left column is still shown', async ({ world }) => {
  await world.next.expectColumnVisible();
});

When('the human types a keyword of one emoji that is not in its name', async ({ world }) => {
  await world.next.searchEmoji(KEYWORD.word);
});

When('the human drags the view {string} above the view {string}', async ({ world }, moved: string, target: string) => {
  await world.next.dragViewAbove(moved, target);
});

When('the human moves the focused view {string} up with the keyboard', async ({ world }, view: string) => {
  await world.next.moveViewByKey(view, 'ArrowUp');
});

When('the human moves the focused view {string} down with the keyboard', async ({ world }, view: string) => {
  await world.next.moveViewByKey(view, 'ArrowDown');
});

Then('the view {string} shows the rocket emoji', async ({ world }, view: string) => {
  await world.next.expectViewEmoji(view, ROCKET);
});

Then('the view {string} shows the default emoji', async ({ world }, view: string) => {
  await world.next.expectViewEmoji(view, '📌');
});

Then('the picker shows that emoji', async ({ world }) => {
  await world.next.expectPickerShows(KEYWORD.emoji);
});

Then('no emoji picker is open', async ({ world }) => {
  await world.next.expectNoEmojiPicker();
});

Then('the page did not load the emoji data', async ({ world }) => {
  await world.next.expectEmojiDataLoaded(false);
});

Then('the page loaded the emoji data', async ({ world }) => {
  await world.next.expectEmojiDataLoaded(true);
});

Then('the view {string} is above the view {string}', async ({ world }, upper: string, lower: string) => {
  await world.next.expectViewAbove(upper, lower);
});

Then('the view {string} is above the view {string} and shows the rocket emoji', async ({ world }, upper: string, lower: string) => {
  await world.next.expectViewAbove(upper, lower);
  await world.next.expectViewEmoji(upper, ROCKET);
});

Then('the key {int} opens the view {string}', async ({ world }, key: number, view: string) => {
  await world.next.press(String(key));
  await world.next.expectViewOpen(view);
});

Then('the view {string} is still the first view', async ({ world }, view: string) => {
  await world.next.expectFirstView(view);
});

Then('the view {string} has an emoji and no picker', async ({ world }, view: string) => {
  await world.next.expectViewEmojiFixed(view);
});
