import { expect, type Locator } from '@playwright/test';
import type { NextDetailPage } from './next-detail-page.ts';

// NotesHistoryPage holds every selector of the Notes and History tabs of the
// detail of the new dashboard.
export class NotesHistoryPage {
  private lastLineAt = 0;
  private lineAt = 0;

  constructor(private readonly detail: NextDetailPage) {}

  private get body(): Locator {
    return this.detail.detail.locator('.d-body');
  }

  private get items(): Locator {
    return this.body.locator('[data-seq]');
  }

  private get note(): Locator {
    return this.body.locator('.note').filter({ hasText: 'line 1' });
  }

  private item(kind: string, text: string): Locator {
    return this.body.locator(`.note[data-kind="${kind}"]`).filter({ has: this.body.page().locator('.n-text', { hasText: text }) });
  }

  async expectFrame(text: string): Promise<void> {
    const note = this.body.locator('.note').filter({ hasText: text });
    await expect(note).toHaveCSS('border-top-width', '1px');
    await expect(note).toHaveCSS('border-top-style', 'solid');
    await expect(note).toHaveCSS('border-top-left-radius', '8px');
    await expect(note).toHaveCSS('padding', '10px 12px');
  }

  private tab(name: string): Locator {
    return this.detail.detail.getByRole('tab', { name });
  }

  async openTab(name: string): Promise<void> {
    await this.tab(name).click();
    await this.expectTabOpen(name);
  }

  async expectTabOpen(name: string): Promise<void> {
    await expect(this.tab(name)).toHaveAttribute('aria-selected', 'true');
  }

  async expectAbove(above: string, below: string): Promise<void> {
    await expect
      .poll(async () => {
        const texts = await this.items.allInnerTexts();
        const [first, second] = [above, below].map((part) => texts.findIndex((text) => text.includes(part)));
        return first >= 0 && second > first;
      })
      .toBe(true);
  }

  async expectFirst(text: string): Promise<void> {
    await expect(this.items.first()).toContainText(text);
  }

  async expectList(items: string[]): Promise<void> {
    await expect(this.body.locator('.note .n-text li')).toHaveText(items);
  }

  async expectAnswer(answer: string, question: string): Promise<void> {
    await expect(this.item('answer', answer).locator('.n-asks')).toContainText(question);
  }

  async expectState(kind: string, text: string, state: string, note = ''): Promise<void> {
    const item = this.item(kind, text);
    await expect(item.locator('.n-state')).toHaveText(state);
    if (note) await expect(item.locator('.n-why')).toContainText(note);
  }

  async expectMove(actor: string, move: string, note: string): Promise<void> {
    const item = this.item('move', note);
    await expect(item.locator('.nh b')).toHaveText(actor);
    await expect(item.locator('.n-move')).toHaveText(move);
  }

  // expectNoMove first waits until the tab shows the task from the server.
  async expectNoMove(): Promise<void> {
    await expect(this.body).toContainText('No note yet.');
    await expect(this.body.locator('.note[data-kind="move"]')).toHaveCount(0);
  }

  private async hidden(): Promise<number> {
    return this.note.locator('.n-text').evaluate((text) => text.scrollHeight - text.clientHeight);
  }

  async expectClipped(): Promise<void> {
    await expect(this.note.getByRole('button', { name: 'Show all' })).toBeVisible();
    expect(await this.hidden()).toBeGreaterThan(0);
  }

  async expectWhole(lastLine: string): Promise<void> {
    await expect(this.note.locator('.n-text')).toContainText(lastLine);
    await expect.poll(() => this.hidden()).toBe(0);
  }

  async pressOnNote(label: string): Promise<void> {
    await this.note.getByRole('button', { name: label }).click();
  }

  // endOfNote returns the vertical position in the window of the end of the
  // text of the long note.
  private async endOfNote(): Promise<number> {
    return this.note.locator('.n-text').evaluate((text) => Math.round(text.getBoundingClientRect().bottom));
  }

  async scrollToEndOfNote(lastLine: string): Promise<void> {
    await this.expectWhole(lastLine);
    await this.note.locator('.n-text').evaluate((text) => text.scrollIntoView({ block: 'end' }));
    this.lastLineAt = await this.endOfNote();
  }

  async expectSamePlace(lastLine: string): Promise<void> {
    await this.detail.waitDrawn();
    await this.expectWhole(lastLine);
    // A scroll can land a part of a pixel off.
    expect(Math.abs((await this.endOfNote()) - this.lastLineAt)).toBeLessThanOrEqual(1);
  }

  private async topOfLine(text: string): Promise<number> {
    const line = this.body.locator('.hrow .hs').filter({ hasText: new RegExp(`${text}$`) });
    return line.evaluate((element) => Math.round(element.getBoundingClientRect().top));
  }

  async scrollToLine(text: string): Promise<void> {
    const line = this.body.locator('.hrow .hs').filter({ hasText: new RegExp(`${text}$`) });
    await line.evaluate((element) => element.scrollIntoView({ block: 'center' }));
    this.lineAt = await this.topOfLine(text);
  }

  async expectLineInPlace(text: string): Promise<void> {
    await this.detail.waitDrawn();
    // A scroll can land a part of a pixel off.
    expect(Math.abs((await this.topOfLine(text)) - this.lineAt)).toBeLessThanOrEqual(1);
  }

  // expectAnswerLine returns once the card of the question is gone too, since
  // the page reads the two apart.
  async expectAnswerLine(): Promise<void> {
    await expect(this.body.locator('.hrow[data-type="task"] .hs', { hasText: 'answered' })).toBeAttached();
    await expect(this.detail.detail.locator('[data-card="question"]')).toHaveCount(0);
  }

  async turnOn(label: string): Promise<void> {
    await this.body.getByRole('checkbox', { name: label }).check();
  }

  async expectSessionStart(shown: boolean): Promise<void> {
    await expect(this.body.locator('.hrow').first()).toBeVisible();
    await expect(this.body.locator('.hrow').filter({ hasText: 'started a session' })).toHaveCount(shown ? 1 : 0);
  }

  private line(word: string): Locator {
    return this.body.locator('.hrow .hs').filter({ hasText: word });
  }

  async expectHistoryLine(actor: string, word: string): Promise<void> {
    await expect(this.body.locator('.hrow').filter({ hasText: word }).locator('.ha', { hasText: actor })).toHaveCount(1);
  }

  // expectLineLinks checks that the line with word links the tasks of ids, and
  // nothing else.
  async expectLineLinks(word: string, ids: string[]): Promise<void> {
    await expect(this.line(word).locator('a')).toHaveCount(ids.length);
    for (const [at, id] of ids.entries()) await expect(this.line(word).locator('a').nth(at)).toHaveAttribute('href', `#task=${id}`);
  }

  // expectSpawnLineWithoutLink checks that the line that records a session
  // spawn shows the session name as plain text, not as a task link.
  async expectSpawnLineWithoutLink(): Promise<void> {
    const line = this.line('spawned');
    await expect(line).toContainText(/-developer/);
    await expect(line.locator('a', { hasText: 'developer' })).toHaveCount(0);
  }

  async expectLineWith(text: string): Promise<void> {
    await expect(this.line(text)).toHaveCount(1);
  }
}
