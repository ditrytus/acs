import { expect, type Locator, type Page } from '@playwright/test';

export interface Point {
  x: number;
  y: number;
}

// DashboardPage holds every selector of the dashboard; a step never names one.
export class DashboardPage {
  constructor(private readonly page: Page) {}

  async open(url: string, params: Record<string, string> = {}): Promise<void> {
    const target = new URL(url);
    for (const [name, value] of Object.entries(params)) target.searchParams.set(name, value);
    await this.page.goto(target.toString());
    await this.expectLive();
  }

  // expectLive waits for the event stream, so that a change made after the
  // page opened reaches it.
  private async expectLive(): Promise<void> {
    await expect(this.page.locator('#live-status')).toHaveAttribute('data-state', 'live');
  }

  async reload(): Promise<void> {
    await this.page.reload();
    await this.expectLive();
  }

  async resizeTo(width: number): Promise<void> {
    await this.page.setViewportSize({ width, height: 800 });
  }

  private graph(workflow: string): Locator {
    return this.page.locator(`.graph[data-workflow="${workflow}"]`);
  }

  private statusBox(status: string, workflow?: string): Locator {
    const scope = workflow ? this.graph(workflow) : this.page;
    return scope.locator(`.status-box[data-status="${status}"]`);
  }

  private chip(taskId: string, scope: Locator | Page = this.page): Locator {
    return scope.locator(`.chip[data-chip-id="${taskId}"]`);
  }

  private get tabStrip(): Locator {
    return this.page.locator('#right-tabs');
  }

  private get needsYouTab(): Locator {
    return this.tabStrip.locator('.right-tab', { hasText: /^Needs you/ });
  }

  async expectTaskInStatus(taskId: string, status: string): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status))).toBeVisible();
  }

  async expectTaskInStatusOf(taskId: string, status: string, workflow: string, timeout?: number): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status, workflow))).toBeVisible({ timeout });
  }

  async expectTaskNotInStatus(taskId: string, status: string, timeout?: number): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status))).toHaveCount(0, { timeout });
  }

  async select(taskId: string): Promise<void> {
    await this.chip(taskId).click();
  }

  async pressMoveTo(status: string): Promise<void> {
    await this.page.locator(`.move-group[data-status="${status}"] .move-btn`).locator('visible=true').click();
  }

  // layers is the statuses of a workflow's graph, one list for each layer
  // from left to right.
  private async layers(workflow: string): Promise<string[][]> {
    return this.graph(workflow)
      .locator('.lanes .layer')
      .evaluateAll((layers) =>
        layers.map((layer) =>
          Array.from(layer.querySelectorAll<HTMLElement>('.status-box')).map((box) => box.dataset.status!),
        ),
      );
  }

  private async layerOf(workflow: string, status: string): Promise<number> {
    const layers = await this.layers(workflow);
    const index = layers.findIndex((layer) => layer.includes(status));
    expect(index, `${status} is in a layer of ${workflow}`).toBeGreaterThanOrEqual(0);
    return index;
  }

  async expectLayerOrder(workflow: string, statuses: string[]): Promise<void> {
    await expect(this.graph(workflow)).toBeVisible();
    let previous = -1;
    for (const status of statuses) {
      const index = await this.layerOf(workflow, status);
      expect(index, `${status} is right of the status before it`).toBeGreaterThan(previous);
      previous = index;
    }
  }

  async expectLaterLayer(workflow: string, status: string, than: string): Promise<void> {
    await expect(this.graph(workflow)).toBeVisible();
    expect(await this.layerOf(workflow, status)).toBeGreaterThan(await this.layerOf(workflow, than));
  }

  async expectOnShelf(workflow: string, status: string): Promise<void> {
    const box = this.graph(workflow).locator('.shelf-row').locator(`.status-box[data-status="${status}"]`);
    await expect(box).toBeVisible();
    const shelf = (await box.boundingBox())!;
    const lanes = (await this.graph(workflow).locator('.lanes').boundingBox())!;
    expect(shelf.y).toBeGreaterThanOrEqual(lanes.y + lanes.height);
  }

  async expectNoStatusBox(status: string): Promise<void> {
    await expect(this.page.locator('.graph').first()).toBeVisible();
    await expect(this.statusBox(status)).toHaveCount(0);
  }

  async expectHeadingBar(workflow: string, counts: string): Promise<void> {
    const bar = this.graph(workflow).locator('.workflow-bar');
    await expect(bar.locator('h2')).toHaveText(workflow);
    await expect(bar.locator('.workflow-bar-counts')).toHaveText(counts);
  }

  async workflowNames(): Promise<string[]> {
    await expect(this.page.locator('.graph').first()).toBeVisible();
    return this.page.locator('.graph').evaluateAll((graphs) => graphs.map((g) => (g as HTMLElement).dataset.workflow!));
  }

  async expectChipFirstLine(taskId: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(new RegExp(`^\\S+ ${taskId}$`));
  }

  async expectChipSecondLine(taskId: string, title: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-title')).toHaveText(title);
  }

  async expectBadges(taskId: string, badges: string[]): Promise<void> {
    const shown = this.chip(taskId).locator('.chip-badges .badge');
    for (const badge of badges) await expect(shown.filter({ hasText: new RegExp(`^${badge}$`) })).toHaveCount(1);
  }

  async expectChipEmoji(taskId: string, emoji: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(`${emoji} ${taskId}`);
  }

  async chipIdText(taskId: string): Promise<string> {
    const id = this.chip(taskId).locator('.chip-id');
    await expect(id).toBeVisible();
    return (await id.textContent())!;
  }

  async expectChipIdText(taskId: string, text: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(text);
  }

  async expectBadge(taskId: string, badge: string): Promise<void> {
    await this.expectBadges(taskId, [badge]);
  }

  async expectNoPriorityBadge(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toBeVisible();
    await expect(this.chip(taskId).locator('.chip-badges .badge').filter({ hasText: /^P\d+$/ })).toHaveCount(0);
  }

  // statusOfChip is the status of the box that holds the task's chip.
  async statusOfChip(taskId: string): Promise<string> {
    const box = this.page.locator('.status-box', { has: this.chip(taskId) });
    return (await box.getAttribute('data-status'))!;
  }

  async expectInterruptBadge(taskId: string): Promise<void> {
    await expect(this.chip(taskId).locator('.interrupt-badge')).toBeVisible();
  }

  async clickChip(taskId: string): Promise<void> {
    await this.chip(taskId).click();
  }

  async expectSelected(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toHaveClass(/\bselected\b/);
  }

  async expectNoneSelected(): Promise<void> {
    await expect(this.page.locator('.chip[data-chip-id]').first()).toBeVisible();
    await expect(this.page.locator('.chip.selected')).toHaveCount(0);
  }

  async expectChipVisible(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toBeVisible();
  }

  async chipPositions(): Promise<Map<string, Point>> {
    const positions = await this.page.locator('.chip[data-chip-id]').evaluateAll((chips) =>
      chips.map((chip) => {
        const box = chip.getBoundingClientRect();
        return [(chip as HTMLElement).dataset.chipId!, { x: box.x + window.scrollX, y: box.y + window.scrollY }] as const;
      }),
    );
    return new Map(positions);
  }

  async expectChipPositions(before: Map<string, Point>): Promise<void> {
    await expect.poll(async () => Object.fromEntries(await this.chipPositions())).toEqual(Object.fromEntries(before));
  }

  async expectTaskTab(taskId: string, emojiAndId?: string): Promise<void> {
    const tab = this.tabStrip.locator('.right-tab', { hasText: taskId });
    await expect(tab).toBeVisible();
    await expect(tab).toHaveClass(/\bactive\b/);
    if (emojiAndId) await expect(tab).toHaveText(emojiAndId);
    await expect(this.tabStrip.locator('.right-tab-close')).toBeVisible();
    await expect(this.page.locator('#task-content')).toBeVisible();
  }

  async expectTaskTabOffered(taskId: string): Promise<void> {
    await expect(this.tabStrip.locator('.right-tab', { hasText: taskId })).toBeVisible();
  }

  async expectNeedsYouTab(): Promise<void> {
    await expect(this.needsYouTab).toHaveClass(/\bactive\b/);
    await expect(this.page.locator('#needs-you-content')).toBeVisible();
  }

  async clickNeedsYouTab(): Promise<void> {
    await this.needsYouTab.click();
  }

  async clickCloseTab(): Promise<void> {
    await this.tabStrip.locator('.right-tab-close').click();
  }

  async expectSelectionNote(text: string): Promise<void> {
    const note = this.page.locator('#selection-note');
    await expect(note).toBeVisible();
    await expect(note).toContainText(text);
    await expect(note.locator('#clear-selection')).toBeVisible();
  }

  async pressKey(key: string): Promise<void> {
    await this.page.keyboard.press(key);
  }

  async typeInNoteBox(text: string): Promise<void> {
    await this.page.locator('#task-content .task-note textarea').fill(text);
  }

  async clickTaskLinkInNote(taskId: string): Promise<void> {
    await this.page.evaluate(() => {
      (window as unknown as { keptAcrossClick: boolean }).keptAcrossClick = true;
    });
    await this.page.locator(`#task-content .task-last-note a.task-link[href="#task=${taskId}"]`).click();
  }

  async expectNoReload(): Promise<void> {
    expect(await this.page.evaluate(() => (window as unknown as { keptAcrossClick?: boolean }).keptAcrossClick)).toBe(true);
  }

  private doneBox(workflow: string, status = 'done'): Locator {
    return this.statusBox(status, workflow);
  }

  async expectDoneCount(workflow: string, count: number): Promise<void> {
    const box = this.doneBox(workflow);
    await expect(box.locator('summary')).toHaveText(String(count));
    await expect(box.locator('.chip')).toHaveCount(0);
  }

  async openDoneList(workflow: string): Promise<void> {
    const box = this.doneBox(workflow);
    if ((await box.locator('details.collapsed-status').getAttribute('open')) === null) {
      await box.locator('summary').click();
    }
    await expect(box.locator('details.collapsed-status')).toHaveAttribute('open', '');
  }

  async expectDoneListOpen(workflow: string): Promise<void> {
    await expect(this.doneBox(workflow).locator('details.collapsed-status')).toHaveAttribute('open', '');
  }

  async expectDoneEntries(workflow: string, tasks: { id: string; title: string }[]): Promise<void> {
    const entries = this.doneBox(workflow).locator('.done-entry');
    await expect(entries).toHaveCount(tasks.length);
    for (const [index, { id, title }] of tasks.entries()) {
      await expect(entries.nth(index)).toHaveText(new RegExp(`^\\S+ ${id} — ${title}$`));
    }
  }

  async clickDoneEntry(workflow: string, taskId: string): Promise<void> {
    await this.doneBox(workflow).locator(`.done-link[data-done-id="${taskId}"]`).click();
  }

  async expectDoneEntrySelected(workflow: string, taskId: string): Promise<void> {
    await expect(this.doneBox(workflow).locator(`.done-link[data-done-id="${taskId}"]`)).toHaveClass(/\bselected\b/);
  }

  async expectHeaderName(emoji: string, name: string): Promise<void> {
    await expect(this.page.locator('#project-name')).toHaveText(`${emoji} ${name}`);
  }

  async expectTheme(theme: 'dark' | 'light'): Promise<void> {
    await expect(this.page.locator('html')).toHaveAttribute('data-theme', theme);
    const darkness = await this.page.locator('body').evaluate((body) => {
      const [r, g, b] = getComputedStyle(body).backgroundColor.match(/\d+(\.\d+)?/g)!.map(Number);
      return (r + g + b) / 3;
    });
    if (theme === 'dark') expect(darkness).toBeLessThan(128);
    else expect(darkness).toBeGreaterThan(128);
  }

  async preferScheme(scheme: 'dark' | 'light'): Promise<void> {
    await this.page.emulateMedia({ colorScheme: scheme });
  }

  async expectRightColumnBelowGraph(): Promise<void> {
    const graphs = (await this.page.locator('#graphs').boundingBox())!;
    const column = (await this.page.locator('#needs-you').boundingBox())!;
    expect(column.y).toBeGreaterThanOrEqual(graphs.y + graphs.height - 1);
  }

  async expectNoResizeHandle(): Promise<void> {
    await expect(this.page.locator('#needs-you-resize-handle')).toBeHidden();
  }
}
