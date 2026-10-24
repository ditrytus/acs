import { expect, type Locator, type Page } from '@playwright/test';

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

const fixedProperties = ['id', 'status', 'category', 'type', 'workflow', 'needs-you', 'priority'];

// propertyKey is the key of the property a step names: a fixed property is
// its own name, and any other name is a label.
const propertyKey = (name: string): string => (fixedProperties.includes(name) ? name : `label:${name}`);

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

  private chip(taskId: string): Locator {
    return this.page.locator(`.chip[data-chip-id="${taskId}"]`);
  }

  private async chipRect(taskId: string): Promise<Rect | null> {
    return this.chip(taskId).boundingBox();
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
    const where = async () => {
      const boxes = await this.boxes();
      return boxes.filter((b) => b.title === title && (parent === null ? b.parent === '' : b.parent === parent));
    };
    await expect
      .poll(async () => (await where()).length, { message: `exactly one box titled "${title}"${parent === null ? ' at the top level' : ' inside that box'}`, timeout: 5000 })
      .toBe(1);
    return (await where())[0];
  }

  private async expectHolds(drawn: DrawnBox, taskIds: string[], directly: boolean): Promise<void> {
    for (const id of taskIds) await expect(this.chip(id)).toBeVisible();
    const boxes = await this.boxes();
    const box = boxes.find((b) => b.id === drawn.id) ?? drawn;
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

  // content returns the rectangles a box pads: the boxes directly in it and
  // the chips that no box inside it holds.
  private async content(box: DrawnBox): Promise<Rect[]> {
    const boxes = await this.boxes();
    const children = boxes.filter((b) => b.parent === box.id);
    const chips = await this.page.locator('#dependency-graph .chip[data-chip-id]').evaluateAll((els) =>
      els.map((el) => {
        const r = el.getBoundingClientRect();
        return { x: r.x, y: r.y, width: r.width, height: r.height };
      }),
    );
    const own = chips.filter((c) => this.inside(c, box) && !children.some((child) => this.inside(c, child)));
    expect(own.length + children.length, `the box "${box.title}" holds something`).toBeGreaterThan(0);
    return [...children, ...own];
  }

  private async gaps(box: DrawnBox): Promise<{ left: number; right: number; bottom: number; contentTop: number }> {
    const items = await this.content(box);
    return {
      left: Math.min(...items.map((r) => r.x)) - box.x,
      right: box.x + box.width - Math.max(...items.map((r) => r.x + r.width)),
      bottom: box.y + box.height - Math.max(...items.map((r) => r.y + r.height)),
      contentTop: Math.min(...items.map((r) => r.y)),
    };
  }

  private async titleRect(box: DrawnBox): Promise<Rect> {
    const rect = await this.page.locator(`#dependency-graph .dep-box[data-box-id="${box.id}"] .dep-box-title`).boundingBox();
    expect(rect, `the title of "${box.title}" is drawn`).not.toBeNull();
    return rect!;
  }

  private async findNested(title: string): Promise<DrawnBox> {
    const found = (await this.boxes()).filter((b) => b.title === title && b.parent !== '');
    expect(found, `exactly one inner box titled "${title}"`).toHaveLength(1);
    return found[0];
  }

  private async expectEqualGaps(box: DrawnBox, withBottom: boolean): Promise<void> {
    const g = await this.gaps(box);
    expect(Math.abs(g.left - g.right), `left gap ${g.left} and right gap ${g.right} of "${box.title}"`).toBeLessThanOrEqual(slack);
    if (withBottom) expect(Math.abs(g.left - g.bottom), `left gap ${g.left} and bottom gap ${g.bottom} of "${box.title}"`).toBeLessThanOrEqual(slack);
  }

  async expectEqualPadding(title: string, nested: boolean): Promise<string> {
    const box = nested ? await this.findNested(title) : await this.find(title, null);
    await this.expectEqualGaps(box, true);
    return box.id;
  }

  async expectTitleAboveContent(id: string): Promise<void> {
    const box = (await this.boxes()).find((b) => b.id === id)!;
    const title = await this.titleRect(box);
    const items = await this.content(box);
    expect(title.y + title.height, 'the title ends above the content').toBeLessThanOrEqual(Math.min(...items.map((r) => r.y)) + slack);
    expect(Math.abs(title.x - Math.min(...items.map((r) => r.x))), 'the title and the content share a left edge').toBeLessThanOrEqual(slack);
  }

  async expectTitleGapNoLargerThanSides(id: string): Promise<void> {
    const box = (await this.boxes()).find((b) => b.id === id)!;
    const title = await this.titleRect(box);
    const g = await this.gaps(box);
    expect(g.contentTop - (title.y + title.height), 'the gap under the title').toBeLessThanOrEqual(Math.min(g.left, g.right, g.bottom) + slack);
  }

  async expectWiderThanTitle(title: string): Promise<string> {
    await expect.poll(async () => (await this.boxes()).some((b) => b.title === title && b.parent === ''), { timeout: 5000 }).toBe(true);
    const box = await this.find(title, null);
    const rect = await this.titleRect(box);
    const scroll = await this.page
      .locator(`#dependency-graph .dep-box[data-box-id="${box.id}"] .dep-box-title`)
      .evaluate((el) => el.scrollWidth);
    expect(box.width).toBeGreaterThanOrEqual(rect.width);
    expect(rect.width).toBeGreaterThanOrEqual(scroll - slack);
    return box.id;
  }

  async expectEqualSideGaps(id: string): Promise<void> {
    await this.expectEqualGaps((await this.boxes()).find((b) => b.id === id)!, false);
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
    await this.page.locator(`#group-control button[data-group-name="${propertyKey(name)}"]`).click();
  }

  async expectControlOrder(name: string, position: number): Promise<void> {
    await expect(this.page.locator(`#group-control button[data-group-name="${propertyKey(name)}"] .group-order`)).toHaveText(String(position));
  }

  async expectControlOffers(names: string[]): Promise<void> {
    const keys = this.page.locator('#group-control button[data-group-name]');
    await expect(keys).toHaveCount(names.length);
    const offered = await keys.evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.groupName!));
    expect(offered).toEqual(names.map(propertyKey));
  }

  async expectControlDoesNotOffer(name: string): Promise<void> {
    await expect(this.page.locator(`#group-control button[data-group-name="${propertyKey(name)}"]`)).toHaveCount(0);
  }

  async expectBoxDoesNotHold(title: string, taskIds: string[]): Promise<void> {
    const box = await this.find(title, null);
    for (const id of taskIds) {
      const rect = await this.chipRect(id);
      expect(rect, `the chip of ${id} is drawn`).not.toBeNull();
      expect(this.inside(rect!, box), `the box "${title}" does not hold the chip of ${id}`).toBe(false);
    }
  }

  expectAddressGroup(value: string): void {
    expect(new URL(this.page.url()).searchParams.get('group')).toBe(value);
  }

  async expectNoControl(): Promise<void> {
    await expect(this.page.locator('#group-control')).toBeHidden();
  }
}
