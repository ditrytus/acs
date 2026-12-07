import { expect, type Locator, type Page } from '@playwright/test';
import type { NextDetailPage } from './next-detail-page.ts';
import type { NextPage } from './next-page.ts';

// NextMapPage holds the selectors of the Map tab of the new dashboard's detail,
// and of the row chip that opens it.
export class NextMapPage {
  constructor(
    private readonly page: Page,
    private readonly detail: NextDetailPage,
    private readonly list: NextPage,
  ) {}

  private column(name: string): Locator {
    return this.detail.detail.getByRole('group', { name, exact: true });
  }

  private card(taskId: string): Locator {
    return this.detail.detail.locator(`.map [data-card="${taskId}"]`);
  }

  async pressCard(taskId: string): Promise<void> {
    await this.card(taskId).click();
  }

  async pressChip(taskId: string, chip: string): Promise<void> {
    await this.list.row(taskId).getByRole('button', { name: chip }).click();
  }

  async expectCard(column: string, taskId: string, title: string): Promise<void> {
    const card = this.column(column).locator(`[data-card="${taskId}"]`);
    await expect(card).toContainText(taskId);
    await expect(card).toContainText(title);
  }

  async expectSelfCard(title: string): Promise<void> {
    await expect(this.detail.detail.locator('.map .mc.self')).toContainText(title);
  }

  async expectEmpty(column: string, words: string): Promise<void> {
    await expect(this.column(column)).toContainText(words);
    await expect(this.column(column).locator('[data-card]')).toHaveCount(0);
  }

  async expectMarkRead(taskId: string, said: string): Promise<void> {
    await expect(this.card(taskId).locator('.mk')).toHaveAttribute('title', said);
  }

  async expectMore(taskId: string, words: string): Promise<void> {
    await expect(this.card(taskId).locator('.mx')).toHaveText(words);
  }

  async expectDimmed(taskId: string, status: string): Promise<void> {
    await expect(this.card(taskId).locator('.pill')).toHaveText(status);
    await expect.poll(() => this.card(taskId).evaluate((card) => Number(getComputedStyle(card).opacity))).toBeLessThan(1);
  }

  async expectNoTaskInAddress(): Promise<void> {
    await expect.poll(() => new URL(this.page.url()).hash).toBe('');
  }

  async enterCard(taskId: string): Promise<void> {
    await this.card(taskId).focus();
    await this.page.keyboard.press('Enter');
  }

  async expectFocusedCard(taskId: string): Promise<void> {
    await expect(this.card(taskId)).toBeFocused();
  }
}
