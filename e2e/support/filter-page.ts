import { expect, type Locator, type Page } from '@playwright/test';

// FilterPage holds the selectors of the label filter bar and its dropdowns; a
// step never names one.
export class FilterPage {
  constructor(private readonly page: Page) {}

  private chipToggle(name: string): Locator {
    return this.page.locator('.label-filter-chip-toggle', { hasText: `${name}:` });
  }

  private row(value: string): Locator {
    return this.page.locator(`.label-filter-dropdown-item[data-value="${value}"]`);
  }

  private rows(): Locator {
    return this.page.locator('.label-filter-dropdown-item');
  }

  private onlyThis(value: string): Locator {
    return this.row(value).locator('.label-filter-only-this');
  }

  async add(name: string): Promise<void> {
    await this.page.locator('#label-filter-add-btn').click();
    await this.page.locator('.label-filter-menu-item', { hasText: new RegExp(`^${name}$`) }).click();
  }

  async openDropdown(name: string): Promise<void> {
    await this.chipToggle(name).click();
    await expect(this.page.locator('.label-filter-dropdown')).toBeVisible();
  }

  async expectDropdownOpen(): Promise<void> {
    await expect(this.page.locator('.label-filter-dropdown')).toBeVisible();
  }

  async hover(value: string): Promise<void> {
    await this.row(value).hover();
  }

  async clickOnlyThis(value: string): Promise<void> {
    await this.row(value).hover();
    await this.onlyThis(value).click();
  }

  async search(text: string): Promise<void> {
    await this.page.locator('.label-filter-dropdown-search').fill(text);
  }

  async clearSearch(): Promise<void> {
    await this.page.locator('.label-filter-dropdown-search').fill('');
  }

  async expectSearchEmpty(): Promise<void> {
    await expect(this.page.locator('.label-filter-dropdown-search')).toHaveValue('');
  }

  async focusCheckbox(value: string): Promise<void> {
    await this.row(value).locator('input[type="checkbox"]').focus();
  }

  async pressTab(): Promise<void> {
    await this.page.keyboard.press('Tab');
  }

  async pressEnter(): Promise<void> {
    await this.page.keyboard.press('Enter');
  }

  async expectOnlyThisShown(value: string, shown: boolean): Promise<void> {
    await expect(this.onlyThis(value)).toHaveCSS('opacity', shown ? '1' : '0');
  }

  async expectNoOnlyThisShown(): Promise<void> {
    for (const button of await this.page.locator('.label-filter-only-this').all()) {
      await expect(button).toHaveCSS('opacity', '0');
    }
  }

  async expectChecked(values: string[], checked: boolean): Promise<void> {
    for (const value of values) {
      const box = this.row(value).locator('input[type="checkbox"]');
      if (checked) await expect(box).toBeChecked();
      else await expect(box).not.toBeChecked();
    }
  }

  async expectOnlyChecked(value: string): Promise<void> {
    await expect(this.rows().first()).toBeVisible();
    for (const row of await this.rows().all()) {
      const box = row.locator('input[type="checkbox"]');
      if ((await row.getAttribute('data-value')) === value) await expect(box).toBeChecked();
      else await expect(box).not.toBeChecked();
    }
  }
}
