import { expect, type Locator, type Page } from '@playwright/test';

// DashboardPage holds every selector of the dashboard; a step never names one.
export class DashboardPage {
  constructor(private readonly page: Page) {}

  async open(url: string): Promise<void> {
    await this.page.goto(url);
  }

  private statusBox(status: string): Locator {
    return this.page.locator(`.status-box[data-status="${status}"]`);
  }

  private chip(taskId: string, scope: Locator | Page = this.page): Locator {
    return scope.locator(`.chip[data-chip-id="${taskId}"]`);
  }

  async expectTaskInStatus(taskId: string, status: string): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status))).toBeVisible();
  }

  async select(taskId: string): Promise<void> {
    await this.chip(taskId).click();
  }

  async pressMoveTo(status: string): Promise<void> {
    await this.page.locator(`.move-group[data-status="${status}"] .move-btn`).locator('visible=true').click();
  }
}
