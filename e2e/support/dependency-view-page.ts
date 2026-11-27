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

// A Snapshot is the chips and the arrows of the dependency view at one moment.
interface Snapshot {
  chips: Record<string, Box>;
  // arrows are the corners of each arrow, in the page's own coordinates.
  arrows: { from: string; to: string; points: Pt[] }[];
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

  // snapshot reads the chips and the arrows in one pass of the page, so that
  // no redraw falls between two of the positions. It is null while the layout
  // is not done.
  private async snapshot(): Promise<Snapshot | null> {
    return this.page.evaluate(() => {
      if (!document.querySelector('#dependency-graph[data-layout="done"]')) return null;
      const chips: Snapshot['chips'] = {};
      for (const el of document.querySelectorAll<HTMLElement>('.chip[data-chip-id]')) {
        const r = el.getBoundingClientRect();
        if (r.width > 0 && r.height > 0 && el.checkVisibility({ visibilityProperty: true }))
          chips[el.dataset.chipId!] = { x: r.x, y: r.y, width: r.width, height: r.height };
      }
      const arrows = [...document.querySelectorAll<SVGPathElement>('#dependency-edges path[data-from]')].map((path) => {
        const svg = path.ownerSVGElement!.getBoundingClientRect();
        const numbers = path.getAttribute('d')!.match(/-?\d+(\.\d+)?/g)!.map(Number);
        const points: Pt[] = [];
        for (let n = 0; n < numbers.length; n += 2) points.push({ x: svg.left + numbers[n], y: svg.top + numbers[n + 1] });
        return { from: path.dataset.from!, to: path.dataset.to!, points };
      });
      return { chips, arrows };
    });
  }

  // expectSnapshot retries until one snapshot of the page passes: fault says
  // what is wrong with a snapshot, and "" says that nothing is.
  private async expectSnapshot(fault: (snapshot: Snapshot) => string, timeout = 5000): Promise<void> {
    await expect
      .poll(
        async () => {
          const snapshot = await this.snapshot();
          return snapshot ? fault(snapshot) : 'the layout is not done';
        },
        { timeout },
      )
      .toBe('');
  }

  // expectChips is expectSnapshot for a check of the places of some chips.
  private async expectChips(ids: string[], fault: (boxes: Box[], snapshot: Snapshot) => string): Promise<void> {
    await this.expectSnapshot((snapshot) => {
      const missing = ids.find((id) => !snapshot.chips[id]);
      return missing ? `the chip of ${missing} is not drawn` : fault(ids.map((id) => snapshot.chips[id]), snapshot);
    });
  }

  // A layout is settled when the canvas says so; the chips and arrows are in
  // their places only then.
  private async settled(): Promise<void> {
    await expect(this.page.locator('#dependency-graph[data-layout="done"]')).toBeAttached();
  }

  // redrawWithoutPause loads the page again with a redraw of the graph every
  // 120 ms, so that a position read in two steps meets a replaced chip.
  async redrawWithoutPause(): Promise<void> {
    await this.page.route('**/app.js', async (route) => {
      const response = await route.fetch();
      const body = (await response.text()) + '\nsetInterval(() => { if (state.tasks) redrawGraphArea(); }, 120);\n';
      await route.fulfill({ response, body });
    });
    await this.page.reload();
    await this.settled();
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
    await this.expectChips([left, right], ([a, b]) => (a.x + a.width < b.x ? '' : `${left} is not entirely left of ${right}`));
  }

  async expectOrderedLeftToRight(ids: string[]): Promise<void> {
    for (let n = 1; n < ids.length; n++) await this.expectLeftOf(ids[n - 1], ids[n]);
  }

  async expectRightEdgeRightOf(later: string, earlier: string): Promise<void> {
    await this.expectChips([later, earlier], ([a, b]) =>
      a.x + a.width > b.x + b.width ? '' : `${later} does not end right of ${earlier}`,
    );
  }

  private onEdge(point: Pt, box: Box, side: 'left' | 'right'): boolean {
    const x = side === 'left' ? box.x : box.x + box.width;
    return Math.abs(point.x - x) <= edgeTolerance && point.y >= box.y && point.y <= box.y + box.height;
  }

  async expectArrow(from: string, fromSide: 'left' | 'right', to: string, toSide: 'left' | 'right'): Promise<void> {
    await this.expectChips([from, to], ([a, b], { arrows }) => {
      const found = arrows.filter((arrow) => arrow.from === from && arrow.to === to);
      if (found.length !== 1) return `${found.length} arrows are drawn from ${from} to ${to}`;
      const { points } = found[0];
      if (!this.onEdge(points[0], a, fromSide)) return `the arrow does not leave the ${fromSide} edge of ${from}`;
      return this.onEdge(points[points.length - 1], b, toSide) ? '' : `the arrow does not land on the ${toSide} edge of ${to}`;
    });
  }

  async expectRightAngles(): Promise<void> {
    await this.expectSnapshot(({ arrows }) => {
      if (arrows.length === 0) return 'no arrow is drawn';
      const bent = arrows.some(({ points }) =>
        points.some((p, n) => n > 0 && Math.abs(p.y - points[n - 1].y) >= 0.5 && Math.abs(p.x - points[n - 1].x) >= 0.5),
      );
      return bent ? 'a segment is neither horizontal nor vertical' : '';
    });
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
    await this.expectSnapshot(({ chips, arrows }) => {
      const a = chips[earlier];
      const b = chips[later];
      if (!a || !b) return `the chip of ${a ? later : earlier} is not drawn`;
      if (b.x <= a.x + a.width) return `${later} is not right of ${earlier}`;
      return arrows.filter((arrow) => arrow.from === earlier && arrow.to === later).length === 1 ? '' : 'no arrow joins them';
    }, timeout);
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
