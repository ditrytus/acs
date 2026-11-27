import { expect, type Locator, type Page } from '@playwright/test';

// FilterPage holds the selectors of the filter bar and its dropdowns; a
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

  async pressEnterInSearch(): Promise<void> {
    await this.page.locator('.label-filter-dropdown-search').press('Enter');
  }

  async expectSearchNotEmpty(): Promise<void> {
    await expect(this.page.locator('.label-filter-dropdown-search')).not.toHaveValue('');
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

  async openAddMenu(): Promise<void> {
    await this.page.locator('#label-filter-add-btn').click();
  }

  async expectMenuLists(names: string[]): Promise<void> {
    await expect(this.page.locator('.label-filter-menu-item')).toHaveText(names);
  }

  async expectRows(values: string[]): Promise<void> {
    await expect(this.rows()).toHaveText(values.map((value) => new RegExp(`^${value}`)));
  }

  // filterTo makes the chip of a property hold exactly the values, adding the
  // chip first when the filter has none, and closes its dropdown.
  async filterTo(name: string, values: string[]): Promise<void> {
    if ((await this.chipToggle(name).count()) === 0) {
      await this.openAddMenu();
      await this.page.locator('.label-filter-menu-item', { hasText: new RegExp(`^${name}$`) }).click();
    }
    await this.openDropdown(name);
    await this.page.getByRole('button', { name: 'deselect all' }).click();
    for (const value of values) await this.row(value).locator('input').check();
    await this.page.keyboard.press('Escape');
    await expect(this.page.locator('.label-filter-dropdown')).toHaveCount(0);
  }

  async clear(): Promise<void> {
    await this.page.locator('#label-filter-clear').click();
  }

  async clickDeselectAll(): Promise<void> {
    await this.page.getByRole('button', { name: 'deselect all' }).click();
  }

  async paste(text: string): Promise<void> {
    await this.page.locator('.label-filter-dropdown-search').evaluate((box, pasted) => {
      const data = new DataTransfer();
      data.setData('text', pasted);
      box.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
    }, text);
  }

  async type(text: string): Promise<void> {
    await this.page.locator('.label-filter-dropdown-search').fill(text);
  }

  async expectHiddenCount(text: string): Promise<void> {
    await expect(this.page.locator('#label-filter-hidden')).toHaveText(text);
  }

  async expectChipOrder(names: string[]): Promise<void> {
    await expect(this.page.locator('.label-filter-chip-toggle')).toHaveText(names.map((name) => new RegExp(`^${name}:`)));
  }

  async expectChipSummary(name: string, summary: string): Promise<void> {
    await expect(this.chipToggle(name)).toHaveText(`${name}: ${summary} ▾`);
  }

  // expectAddress compares the values a parameter of the address holds, in
  // any order.
  expectAddress(param: string, values: string[]): void {
    const value = new URL(this.page.url()).searchParams.get(param);
    expect(value?.split(',').map(decodeURIComponent).sort()).toEqual([...values].sort());
  }

  expectAddressLabel(value: string): void {
    expect(new URL(this.page.url()).searchParams.getAll('label')).toEqual([value]);
  }

  async expectNeedsYouLists(id: string, listed: boolean): Promise<void> {
    const item = this.page.locator('#needs-you-content .needs-item', { hasText: new RegExp(`${id}(?!\\d)`) });
    await expect(item).toHaveCount(listed ? 1 : 0);
  }

  async expectNeedsYouHidden(count: number): Promise<void> {
    await expect(this.page.locator('.needs-you-hidden')).toContainText(`${count} hidden by the filter`);
  }

  async openEventPanel(): Promise<void> {
    await this.page.locator('#event-bar').click();
    await expect(this.page.locator('#event-panel')).toBeVisible();
  }

  async expectCreationBoldId(id: string): Promise<void> {
    const summary = this.creationRow(id).locator('.event-row-summary');
    await expect(summary.locator('strong')).toContainText(id);
    await expect(summary).toHaveText(/^#\d+ (?!#)/);
    await expect(summary).not.toContainText('*');
  }

  private creationRow(id: string) {
    return this.page.locator('.event-row', { hasText: 'task.created' }).filter({ hasText: new RegExp(`${id}(?!\\d)`) });
  }

  async expectCreationListed(id: string, listed: boolean): Promise<void> {
    const row = this.creationRow(id);
    if (listed) await expect(row.first()).toBeVisible();
    else await expect(row).toHaveCount(0);
  }
}
