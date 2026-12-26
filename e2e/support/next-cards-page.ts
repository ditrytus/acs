import { holdRoute } from './hold.ts';
import { expectCheckLineFits } from './next-page.ts';
import { expect, type ElementHandle, type Locator, type Page } from '@playwright/test';
import type { NextDetailPage } from './next-detail-page.ts';

export type CardKind = 'question' | 'assumption' | 'found' | 'pick' | 'status' | 'permission';

// NextCardsPage holds every selector of the cards in the detail of the new
// dashboard: one card for each thing that waits for the human.
export class NextCardsPage {
  private noted?: ElementHandle<HTMLElement>;

  constructor(
    private readonly page: Page,
    private readonly detail: NextDetailPage,
  ) {}

  // card is the card of kind, or the one of that kind that shows the text.
  card(kind: CardKind, text?: string): Locator {
    const cards = this.detail.detail.locator(`[data-card="${kind}"]`);
    return text === undefined ? cards : cards.filter({ hasText: text });
  }

  box(kind: CardKind, text?: string): Locator {
    return this.card(kind, text).locator('textarea');
  }

  async expectCards(kind: CardKind, count: number): Promise<void> {
    await expect(this.card(kind)).toHaveCount(count);
  }

  async expectSomeCard(): Promise<void> {
    await expect(this.detail.detail.locator('[data-card]').first()).toBeVisible();
  }

  // expectNoCard looks after the detail has read its task, so that a card
  // that is late does not pass for no card.
  async expectNoCard(): Promise<void> {
    await this.detail.waitDrawn();
    await expect(this.detail.detail.locator('[data-card]')).toHaveCount(0);
  }

  async press(kind: CardKind, button: string, text?: string): Promise<void> {
    await this.card(kind, text).getByRole('button', { name: button }).click();
  }

  // expectButtons checks that the card of kind has the buttons, and no other
  // button, in any order.
  async expectButtons(kind: CardKind, buttons: string[]): Promise<void> {
    await expect(this.card(kind).getByRole('button')).toHaveCount(buttons.length);
    for (const button of buttons) await expect(this.card(kind).getByRole('button', { name: button, exact: true })).toBeVisible();
  }

  async pressMove(move: string): Promise<void> {
    await this.card('status').locator(`[data-act="move"][data-move="${move}"]`).click();
  }

  async expectSign(kind: CardKind, word: string): Promise<void> {
    const button = this.card(kind).getByRole('button', { name: word });
    await expect(button).toBeDisabled();
    await expect(button.locator('.spin')).toBeVisible();
  }

  async expectLongLineFits(kind: CardKind): Promise<void> {
    await expectCheckLineFits(this.card(kind).locator('.hint'));
  }

  async pressWindow(): Promise<void> {
    await this.press('permission', '⧉ go to the window');
  }

  // write types into a box and keeps hold of the box, so that a later step
  // can tell it from another one.
  async write(text: string, kind: CardKind, cardText?: string): Promise<void> {
    const box = this.box(kind, cardText);
    await box.pressSequentially(text);
    this.noted = (await box.elementHandle()) as ElementHandle<HTMLElement>;
  }

  async focusBox(kind: CardKind): Promise<void> {
    await this.box(kind).focus();
  }

  async pressSendKey(): Promise<void> {
    await this.page.keyboard.press('ControlOrMeta+Enter');
  }

  async expectBox(kind: CardKind, text: string): Promise<void> {
    await expect(this.box(kind)).toHaveValue(text);
  }

  async expectSameBoxWithFocus(): Promise<void> {
    expect(await this.noted!.evaluate((box) => box.isConnected && document.activeElement === box)).toBe(true);
  }

  async expectSaid(kind: CardKind, words: string | RegExp): Promise<void> {
    await expect(this.card(kind).getByRole('alert')).toContainText(words);
  }

  // expectDisabledAfterLookingAway presses move on the status card of task.
  // Before the server answers, it opens the detail of other by its address.
  // Then it opens task again, while the page has not heard of the move. The
  // button of the move must be disabled.
  async expectDisabledAfterLookingAway(task: string, other: string, move: string): Promise<void> {
    let answer = () => {};
    const held = new Promise<void>((resolve) => (answer = resolve));
    let hear = () => {};
    const unheard = new Promise<void>((resolve) => (hear = resolve));
    const reads = /\/api\/tasks(\?.*)?$/;
    await this.page.route(reads, async (route) => {
      await unheard;
      await route.fallback();
    });
    await this.page.route(/\/api\/tasks\/[^/]+\/move$/, async (route) => {
      await held;
      await route.fallback();
    });
    await this.pressMove(move);
    await this.detail.visitTask(other);
    await this.detail.expectTask(other);
    const answered = this.page.waitForResponse(/\/move$/);
    answer();
    await answered;
    await this.detail.visitTask(task);
    await this.detail.expectTask(task);
    await expect(this.card('status').locator(`[data-move="${move}"]`)).toBeDisabled();
    hear();
    await this.page.unroute(reads, undefined);
  }

  // pressOnStaleCard presses the button of a card after change, while the page
  // does not hear of the change, and then lets the page hear of it.
  async pressOnStaleCard(change: () => Promise<unknown>, kind: CardKind, button: string): Promise<void> {
    const release = await holdRoute(this.page, /\/api\/tasks(\?.*)?$/, async (route, released) => {
      await released;
      await route.fallback();
    });
    await change();
    await this.press(kind, button);
    await expect(this.card(kind).getByRole('alert')).toBeVisible();
    await release();
  }

  async expectMoves(moves: string[]): Promise<void> {
    await expect(this.card('status').locator('[data-act="move"]')).toHaveText(moves.map((move) => `→ ${move}`));
  }

  // expectNoRefusal checks that the detail shows no alert, which is where a
  // card says that its send was refused.
  async expectNoRefusal(): Promise<void> {
    await expect(this.detail.detail.getByRole('alert')).toHaveCount(0);
  }

  async expectQuestion(text: string): Promise<void> {
    await expect(this.card('question', text)).toHaveCount(1);
  }

  async expectNoFocus(kind: CardKind): Promise<void> {
    await expect(this.box(kind)).not.toBeFocused();
  }

  async expectNoButton(name: RegExp): Promise<void> {
    await expect(this.detail.detail.getByRole('button', { name })).toHaveCount(0);
  }

  private releaseHeldAnswer?: () => Promise<void>;

  // holdAnswer lets the next answer of the page reach the board, and keeps its
  // reply from the page until releaseAnswer.
  async holdAnswer(): Promise<void> {
    this.releaseHeldAnswer = await holdRoute(this.page, /\/api\/tasks\/[^/]+\/answer$/, async (route, released) => {
      const response = await route.fetch();
      await released;
      await route.fulfill({ response });
    });
  }

  async releaseAnswer(): Promise<void> {
    await this.releaseHeldAnswer!();
  }
}
