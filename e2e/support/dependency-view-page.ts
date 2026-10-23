import { expect, type Locator, type Page } from '@playwright/test';

interface Box {
  x: number;
  y: number;
  width: number;
  height: number;
}

interface Pt {
  x: number;
  y: number;
}

const edgeTolerance = 2;

// DependencyViewPage holds the selectors of the dependency view and of the
// header controls that belong to it; a step never names one.
export class DependencyViewPage {
  private scrolled?: number;

  constructor(private readonly page: Page) {}

  private chip(taskId: string): Locator {
    return this.page.locator(`.chip[data-chip-id="${taskId}"]`);
  }

  private arrows(): Locator {
    return this.page.locator('#dependency-edges path[data-from]');
  }

  private arrow(from: string, to: string): Locator {
    return this.page.locator(`#dependency-edges path[data-from="${from}"][data-to="${to}"]`);
  }

  private async box(taskId: string): Promise<Box> {
    await expect(this.chip(taskId)).toBeVisible();
    return (await this.chip(taskId).boundingBox())!;
  }

  // A layout is settled when the canvas says so; the chips and arrows are in
  // their places only then.
  private async settled(): Promise<void> {
    await expect(this.page.locator('#dependency-graph[data-layout="done"]')).toBeAttached();
  }

  async expectDependencyView(): Promise<void> {
    await expect(this.page.locator('#graphs[data-view="dependencies"]')).toBeVisible();
    await this.settled();
  }

  async expectWorkflowView(): Promise<void> {
    await expect(this.page.locator('#graphs[data-view="workflows"]')).toBeVisible();
    await expect(this.page.locator('.graph').first()).toBeVisible();
  }

  async expectNoStatusBoxes(): Promise<void> {
    await this.settled();
    await expect(this.page.locator('.status-box')).toHaveCount(0);
  }

  async switchTo(view: string): Promise<void> {
    await this.page.locator(`#view-switch button[data-view="${view}"]`).click();
  }

  expectAddressView(view: string): void {
    expect(new URL(this.page.url()).searchParams.get('view')).toBe(view);
  }

  async expectFlow(taskId: string, workflow: string, status: string): Promise<void> {
    await this.settled();
    const flow = this.chip(taskId).locator('.chip-flow');
    await expect(flow.locator('.chip-workflow')).toHaveText(workflow);
    await expect(flow.locator('.chip-status')).toHaveText(status);
  }

  async expectInterruptBadge(taskId: string): Promise<void> {
    await expect(this.chip(taskId).locator('.interrupt-badge')).toBeVisible();
  }

  async expectCategory(taskId: string, category: string, muted: boolean): Promise<void> {
    await this.settled();
    await expect(this.chip(taskId)).toHaveAttribute('data-category', category);
    if (muted) await expect(this.chip(taskId)).toHaveClass(/\bmuted\b/);
    else await expect(this.chip(taskId)).not.toHaveClass(/\bmuted\b/);
  }

  async expectMuted(taskId: string): Promise<void> {
    await this.settled();
    await expect(this.chip(taskId)).toHaveClass(/\bmuted\b/);
  }

  async expectShown(taskId: string, timeout?: number): Promise<void> {
    await expect(this.chip(taskId)).toBeVisible({ timeout });
  }

  async expectNotShown(taskId: string, timeout?: number): Promise<void> {
    if (await this.page.locator('#graphs[data-view="dependencies"]').isVisible()) await this.settled();
    await expect(this.chip(taskId)).toHaveCount(0, { timeout });
  }

  async expectNoChips(): Promise<void> {
    if (await this.page.locator('#graphs[data-view="dependencies"]').isVisible()) await this.settled();
    await expect(this.page.locator('.chip')).toHaveCount(0);
  }

  async clickFinished(button: string): Promise<void> {
    await this.page.locator(`#finished-${button}`).click();
  }

  async setFinished(hops: number): Promise<void> {
    await this.page.locator('#finished-hops').fill(String(hops));
  }

  async clearFinished(): Promise<void> {
    await this.page.locator('#finished-hops').fill('');
  }

  async leaveFinished(): Promise<void> {
    await this.page.locator('#finished-hops').blur();
  }

  async expectFinishedShows(value: string): Promise<void> {
    await expect(this.page.locator('#finished-hops')).toHaveValue(value);
  }

  expectAddressFinished(value: string): void {
    expect(new URL(this.page.url()).searchParams.get('finished')).toBe(value);
  }

  async expectFinishedControlOffered(offered: boolean): Promise<void> {
    const control = this.page.locator('#finished-control');
    if (offered) await expect(control).toBeVisible();
    else await expect(control).toBeHidden();
  }

  async expectToggleOffered(label: string, offered: boolean): Promise<void> {
    const toggle = this.page.getByLabel(label, { exact: true });
    if (offered) await expect(toggle).toBeVisible();
    else await expect(toggle).toBeHidden();
  }

  async expectLeftOf(left: string, right: string): Promise<void> {
    await this.settled();
    const a = await this.box(left);
    const b = await this.box(right);
    expect(a.x + a.width).toBeLessThan(b.x);
  }

  async expectOrderedLeftToRight(ids: string[]): Promise<void> {
    for (let n = 1; n < ids.length; n++) await this.expectLeftOf(ids[n - 1], ids[n]);
  }

  async expectRightEdgeRightOf(later: string, earlier: string): Promise<void> {
    await this.settled();
    const a = await this.box(later);
    const b = await this.box(earlier);
    expect(a.x + a.width).toBeGreaterThan(b.x + b.width);
  }

  // points are the corners of an arrow in the page's own coordinates.
  private async points(arrow: Locator): Promise<Pt[]> {
    await expect(arrow).toHaveCount(1);
    return arrow.evaluate((path) => {
      const svg = (path as unknown as SVGPathElement).ownerSVGElement!.getBoundingClientRect();
      const numbers = path.getAttribute('d')!.match(/-?\d+(\.\d+)?/g)!.map(Number);
      const out: { x: number; y: number }[] = [];
      for (let n = 0; n < numbers.length; n += 2) out.push({ x: svg.left + numbers[n], y: svg.top + numbers[n + 1] });
      return out;
    });
  }

  private onEdge(point: Pt, box: Box, side: 'left' | 'right'): boolean {
    const x = side === 'left' ? box.x : box.x + box.width;
    return Math.abs(point.x - x) <= edgeTolerance && point.y >= box.y && point.y <= box.y + box.height;
  }

  async expectArrow(from: string, fromSide: 'left' | 'right', to: string, toSide: 'left' | 'right'): Promise<void> {
    await this.settled();
    const a = await this.box(from);
    const b = await this.box(to);
    const points = await this.points(this.arrow(from, to));
    expect(this.onEdge(points[0], a, fromSide), `the arrow leaves the ${fromSide} edge of ${from}`).toBe(true);
    expect(this.onEdge(points[points.length - 1], b, toSide), `the arrow lands on the ${toSide} edge of ${to}`).toBe(true);
  }

  async expectRightAngles(): Promise<void> {
    await this.settled();
    await expect(this.arrows().first()).toBeAttached();
    for (const path of await this.arrows().all()) {
      const points = await this.points(path);
      for (let n = 1; n < points.length; n++) {
        const flat = Math.abs(points[n].y - points[n - 1].y) < 0.5 || Math.abs(points[n].x - points[n - 1].x) < 0.5;
        expect(flat, 'every segment is horizontal or vertical').toBe(true);
      }
    }
  }

  async expectNoArrowTo(taskId: string): Promise<void> {
    await this.settled();
    await expect(this.page.locator(`#dependency-edges path[data-to="${taskId}"]`)).toHaveCount(0);
  }

  async expectNoArrowFrom(taskId: string): Promise<void> {
    await this.settled();
    await expect(this.page.locator(`#dependency-edges path[data-from="${taskId}"]`)).toHaveCount(0);
  }

  async expectArrowHighlighted(from: string, to: string): Promise<void> {
    await expect(this.arrow(from, to)).toHaveClass(/\bhighlight\b/);
  }

  async filterLabels(name: string, value: string): Promise<void> {
    await this.page.locator('#label-filter-add-btn').click();
    await this.page.locator('.label-filter-menu-item', { hasText: new RegExp(`^${name}$`) }).click();
    await this.page.locator('.label-filter-chip-toggle', { hasText: name }).click();
    await this.page.getByRole('button', { name: 'deselect all' }).click();
    await this.page.locator(`.label-filter-dropdown-item[data-value="${value}"] input`).check();
  }

  async expectRightOfWithArrow(later: string, earlier: string, timeout: number): Promise<void> {
    await expect(this.chip(later)).toBeVisible({ timeout });
    await expect
      .poll(
        async () => {
          const a = await this.chip(earlier).boundingBox();
          const b = await this.chip(later).boundingBox();
          return a !== null && b !== null && b.x > a.x + a.width && (await this.arrow(earlier, later).count()) === 1;
        },
        { timeout },
      )
      .toBe(true);
  }

  async expectStatusText(taskId: string, status: string, timeout: number): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-status')).toHaveText(status, { timeout });
  }

  // noteScroll waits for a wheel scroll to come to rest, then remembers where.
  async noteScroll(): Promise<void> {
    const top = () => this.page.locator('#graphs').evaluate((el) => el.scrollTop);
    let last = -1;
    await expect
      .poll(async () => {
        const now = await top();
        const rest = now === last;
        last = now;
        return rest;
      })
      .toBe(true);
    this.scrolled = last;
  }

  async expectScrollKept(): Promise<void> {
    expect(this.scrolled).toBeGreaterThan(0);
    await expect.poll(() => this.page.locator('#graphs').evaluate((el) => el.scrollTop)).toBe(this.scrolled);
  }
}
