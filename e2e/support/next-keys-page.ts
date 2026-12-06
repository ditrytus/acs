import { expect, type Locator, type Page } from '@playwright/test';
import type { NextCardsPage } from './next-cards-page.ts';
import type { NextDetailPage } from './next-detail-page.ts';
import type { NextPage } from './next-page.ts';
import type { NotesHistoryPage } from './notes-history-page.ts';

// NextKeysPage drives the new dashboard with the keyboard only, and records
// where each action leaves the focus.
export class NextKeysPage {
  private lost: string[] = [];
  private actions = 0;

  constructor(
    private readonly page: Page,
    private readonly detail: NextDetailPage,
    private readonly list: NextPage,
    private readonly tabs: NotesHistoryPage,
    private readonly cards: NextCardsPage,
  ) {}

  private get box(): Locator {
    return this.list.box.locator('textarea');
  }

  private get selectedRow(): Locator {
    return this.page.locator('#list [data-task][data-selected]');
  }

  // after waits for the effect of an action and then notes a focus that fell to
  // the body.
  private async after(action: string, effect: () => Promise<unknown> = async () => {}): Promise<void> {
    await effect();
    this.actions++;
    const onControl = () =>
      this.page.evaluate(() => {
        const at = document.activeElement;
        return Boolean(at && at !== document.body && at.checkVisibility({ visibilityProperty: true }) && !at.matches(':disabled'));
      });
    try {
      await expect.poll(onControl, { timeout: 1000 }).toBe(true);
    } catch {
      this.lost.push(action);
    }
  }

  private async press(target: Locator, key: string, action: string, effect?: () => Promise<unknown>): Promise<void> {
    await target.focus();
    await this.page.keyboard.press(key);
    await this.after(action, effect);
  }

  // key presses a key where the focus is.
  private async key(key: string, action: string, effect?: () => Promise<unknown>): Promise<void> {
    await this.page.keyboard.press(key);
    await this.after(action, effect);
  }

  async selectRowAndOpen(): Promise<void> {
    await this.selectRow();
    await this.key('Enter', 'open the selected row', () => expect(this.detail.head).toBeVisible());
  }

  async selectRow(): Promise<void> {
    await this.key('j', 'select a row', () => expect(this.selectedRow).toHaveCount(1));
  }

  async escape(): Promise<void> {
    await this.key('Escape', 'press Escape', () => expect(this.detail.head).toHaveCount(0));
  }

  async expectOnSelectedRow(): Promise<void> {
    await expect(this.selectedRow).toBeFocused();
  }

  async clickIntoQuestion(): Promise<void> {
    await this.cards.box('question').click();
  }

  // pressShiftWhileAnswered presses a key that does nothing and then has the
  // question answered elsewhere, which takes the card away.
  async pressShiftWhileAnswered(answer: () => Promise<unknown>): Promise<void> {
    await this.page.keyboard.press('Shift');
    await answer();
    await expect(this.cards.box('question')).toHaveCount(0);
  }

  async expectOnNothing(): Promise<void> {
    expect(await this.page.evaluate(() => document.activeElement === document.body)).toBe(true);
  }

  async openNoteBoxAndClose(): Promise<void> {
    await this.press(this.detail.noteButton, 'Enter', 'open the box of a note', () => expect(this.box).toBeFocused());
    await this.key('Escape', 'close the box', () => expect(this.box).toHaveCount(0));
  }

  async expectOnNoteButton(): Promise<void> {
    await expect(this.detail.noteButton).toBeFocused();
  }

  async walk(): Promise<void> {
    await this.selectRowAndOpen();
    for (const name of ['Notes', 'History', 'Map', 'Task']) {
      await this.press(this.tabs.tab(name), 'Enter', `the tab ${name}`, () => this.tabs.expectTabOpen(name));
    }
    await this.openNoteBoxAndClose();
    await this.press(this.detail.noteButton, 'Enter', 'open the box of a note', () => expect(this.box).toBeFocused());
    await this.page.keyboard.type('A note by keyboard.');
    await this.key('ControlOrMeta+Enter', 'send the note', () => expect(this.box).toHaveCount(0));
    await this.cards.box('question').focus();
    await this.page.keyboard.type('Yes.');
    await this.key('ControlOrMeta+Enter', 'answer the question', () => this.cards.expectCards('question', 0));
    const ack = this.detail.detail.getByRole('button', { name: 'Acknowledge' });
    await this.press(ack, 'Enter', 'acknowledge the assumption', () => expect(ack).toHaveCount(0));
    const waited = this.detail.detail.locator('a.task-link').first();
    const head = this.detail.head.locator('.task-id');
    const before = await head.innerText();
    await this.press(waited, 'Enter', 'follow a task link', () => expect(head).not.toHaveText(before));
    await this.press(this.detail.detail.locator('a.task-link').first(), 'Enter', 'follow the link back', () => expect(head).toHaveText(before));
    const move = this.detail.detail.locator('.d-moves [data-act="move"]').first();
    const moveName = await move.getAttribute('data-move');
    await this.press(move, 'Enter', 'open the box of a move', () => expect(this.box).toBeFocused());
    await this.page.keyboard.type('Because.');
    await this.key('ControlOrMeta+Enter', 'send the move', () => expect(this.detail.detail.locator(`.d-moves [data-move="${moveName}"]`)).toHaveCount(0));
    await this.press(this.detail.detail.getByRole('button', { name: 'Close' }), 'Enter', 'close the detail', () => expect(this.detail.head).toHaveCount(0));

    const tick = this.list.column.getByRole('checkbox').first();
    await this.press(tick, 'Space', 'set a filter');
    await this.key('Escape', 'leave the filters');
    const all = this.list.column.getByRole('button', { name: 'show everything' });
    await this.press(all, 'Enter', 'show everything', () => expect(all).toHaveCount(0));
    await this.press(tick, 'Space', 'set a filter again');

    const saveAs = this.list.viewAction('Save as new');
    const name = this.list.nameBox;
    await this.press(saveAs, 'Enter', 'ask for a name of a view', () => expect(name).toBeFocused());
    await this.page.keyboard.type('Mine');
    await this.key('Enter', 'name the view', () => expect(name).toHaveCount(0));
    const more = this.list.menuButton('Mine');
    const menu = this.list.column.getByRole('menu');
    await this.press(more, 'Enter', 'open the menu of a view', () => expect(menu).toBeVisible());
    await this.key('Escape', 'close the menu of a view', () => expect(menu).toHaveCount(0));
    await this.press(more, 'Enter', 'open the menu again', () => expect(menu).toBeVisible());
    await this.press(menu.getByRole('menuitem', { name: 'Rename' }), 'Enter', 'rename the view', () => expect(name).toBeFocused());
    await this.key('Escape', 'cancel the new name', () => expect(name).toHaveCount(0));
    const emoji = this.list.emojiButton('Mine');
    const picker = this.page.getByRole('dialog', { name: 'Emoji for Mine' });
    await this.press(emoji, 'Enter', 'open the emoji picker', () => expect(picker).toBeVisible());
    await this.key('Escape', 'close the emoji picker', () => expect(picker).toBeHidden());
    await this.press(emoji, 'Enter', 'open the emoji picker again', () => expect(picker).toBeVisible());
    await this.page.keyboard.type('rocket');
    await expect(picker.locator('[data-emoji="🚀"]')).toBeVisible();
    await this.key('Enter', 'choose an emoji', () => expect(emoji).toHaveText('🚀'));
    await this.press(more, 'Enter', 'open the menu to remove', () => expect(menu).toBeVisible());
    await this.press(menu.getByRole('menuitem', { name: 'Remove' }), 'Enter', 'remove the view', () => expect(more).toHaveCount(0));

    // A letter chooses the option of a closed list that starts with it.
    const group = this.list.control('Group by');
    await this.press(group, 's', 'group the list', () => expect(this.page.locator('#list .grp').first()).toBeVisible());
    // The control gives the keys back to the list.
    await expect(group).not.toBeFocused();
    const header = this.page.locator('#list .grp button').first();
    await this.press(header, 'Enter', 'fold a group', () => expect(header).toHaveAttribute('aria-expanded', 'false'));
    await this.key('Enter', 'open the group', () => expect(header).toHaveAttribute('aria-expanded', 'true'));

    await this.key('j', 'walk to a row');
    await this.key('n', 'open a box from the row', () => expect(this.box).toBeFocused());
    await this.key('Escape', 'close the box of the row', () => expect(this.box).toHaveCount(0));
  }

  expectNeverLost(): void {
    expect(this.actions).toBeGreaterThan(0);
    expect(this.lost, 'actions after which the focus was on no control').toEqual([]);
  }
}
