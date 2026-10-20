import { expect, type Page } from '@playwright/test';

interface Rect {
  x: number;
  y: number;
  width: number;
  height: number;
}

interface DrawnBox extends Rect {
  id: string;
  parent: string;
  title: string;
}

const slack = 1;

// GroupingPage holds the selectors of the boxes of the dependency view and of
// the group control; a step never names one.
export class GroupingPage {
  constructor(private readonly page: Page) {}

  private async settled(): Promise<void> {
    await expect(this.page.locator('#dependency-graph[data-layout="done"]')).toBeAttached();
  }

  private async boxes(): Promise<DrawnBox[]> {
    await this.settled();
    return this.page.locator('#dependency-graph .dep-box').evaluateAll((els) =>
      els.map((el) => {
        const r = el.getBoundingClientRect();
        const d = (el as HTMLElement).dataset;
        return { id: d.boxId!, parent: d.boxParent ?? '', title: d.boxTitle!, x: r.x, y: r.y, width: r.width, height: r.height };
      }),
    );
  }

  private async chipRect(taskId: string): Promise<Rect | null> {
    return this.page.locator(`.chip[data-chip-id="${taskId}"]`).boundingBox();
  }

  private inside(inner: Rect, outer: Rect): boolean {
    return (
      inner.x >= outer.x - slack &&
      inner.y >= outer.y - slack &&
      inner.x + inner.width <= outer.x + outer.width + slack &&
      inner.y + inner.height <= outer.y + outer.height + slack
    );
  }

  private async find(title: string, parent: string | null): Promise<DrawnBox> {
    const boxes = await this.boxes();
    const found = boxes.filter((b) => b.title === title && (parent === null ? b.parent === '' : b.parent === parent));
    expect(found, `exactly one box titled "${title}"${parent === null ? ' at the top level' : ' inside that box'}`).toHaveLength(1);
    return found[0];
  }

  private async expectHolds(box: DrawnBox, taskIds: string[], directly: boolean): Promise<void> {
    const boxes = await this.boxes();
    const children = boxes.filter((b) => b.parent === box.id);
    for (const id of taskIds) {
      const rect = await this.chipRect(id);
      expect(rect, `the chip of ${id} is drawn`).not.toBeNull();
      expect(this.inside(rect!, box), `the box "${box.title}" holds the chip of ${id}`).toBe(true);
      if (directly) {
        for (const child of children) expect(this.inside(rect!, child), `the chip of ${id} is not in a box inside "${box.title}"`).toBe(false);
      }
    }
  }

  async open(url: string): Promise<void> {
    await this.page.goto(url);
    await expect(this.page.locator('#graphs[data-view="dependencies"]')).toBeVisible();
    await this.settled();
  }

  async expectNoBox(): Promise<void> {
    await this.settled();
    await expect(this.page.locator('#dependency-graph .dep-box')).toHaveCount(0);
  }

  async expectNoBoxInsideAnother(): Promise<void> {
    const boxes = await this.boxes();
    expect(boxes.length).toBeGreaterThan(0);
    expect(boxes.filter((b) => b.parent !== '')).toHaveLength(0);
  }

  async expectNoBoxTitled(title: string): Promise<void> {
    expect((await this.boxes()).filter((b) => b.title === title)).toHaveLength(0);
  }

  async expectTopBoxHolds(title: string, taskIds: string[], directly: boolean): Promise<string> {
    const box = await this.find(title, null);
    await this.expectHolds(box, taskIds, directly);
    return box.id;
  }

  async expectTopBoxHasChipsOnly(title: string, taskIds: string[]): Promise<void> {
    const box = await this.find(title, null);
    await this.expectHolds(box, taskIds, false);
    const held = await this.page.locator('#dependency-graph .chip[data-chip-id]').evaluateAll(
      (els, rect) =>
        els
          .filter((el) => {
            const r = el.getBoundingClientRect();
            return r.x >= rect.x && r.y >= rect.y && r.x + r.width <= rect.x + rect.width && r.y + r.height <= rect.y + rect.height;
          })
          .map((el) => (el as HTMLElement).dataset.chipId!),
      { x: box.x - slack, y: box.y - slack, width: box.width + 2 * slack, height: box.height + 2 * slack },
    );
    expect(held.sort()).toEqual([...taskIds].sort());
  }

  async expectTopBoxHasNoBox(title: string, taskIds: string[]): Promise<void> {
    const box = await this.find(title, null);
    await this.expectHolds(box, taskIds, false);
    expect((await this.boxes()).filter((b) => b.parent === box.id)).toHaveLength(0);
  }

  async expectInnerBoxHolds(outerId: string, title: string, taskIds: string[]): Promise<void> {
    const box = await this.find(title, outerId);
    await this.expectHolds(box, taskIds, true);
  }

  async expectOutsideEveryBox(taskId: string): Promise<void> {
    const rect = await this.chipRect(taskId);
    expect(rect, `the chip of ${taskId} is drawn`).not.toBeNull();
    for (const box of await this.boxes()) expect(this.inside(rect!, box), `the chip of ${taskId} is outside "${box.title}"`).toBe(false);
  }

  async expectBoxHoldsWithin(title: string, taskIds: string[], timeout: number): Promise<void> {
    await expect
      .poll(
        async () => {
          const box = (await this.boxes()).find((b) => b.title === title && b.parent === '');
          if (!box) return false;
          for (const id of taskIds) {
            const rect = await this.chipRect(id);
            if (!rect || !this.inside(rect, box)) return false;
          }
          return true;
        },
        { timeout },
      )
      .toBe(true);
  }

  async group(...names: string[]): Promise<void> {
    for (const name of names) await this.clickControl(name);
  }

  async clickControl(name: string): Promise<void> {
    await this.page.locator(`#group-control button[data-group-name="${name}"]`).click();
  }

  async expectControlOrder(name: string, position: number): Promise<void> {
    await expect(this.page.locator(`#group-control button[data-group-name="${name}"] .group-order`)).toHaveText(String(position));
  }

  expectAddressGroup(value: string): void {
    expect(new URL(this.page.url()).searchParams.get('group')).toBe(value);
  }

  async expectNoControl(): Promise<void> {
    await expect(this.page.locator('#group-control')).toBeHidden();
  }
}
