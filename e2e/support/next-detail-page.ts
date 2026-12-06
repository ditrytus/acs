import { expect, type Locator, type Page } from '@playwright/test';
import { folderAction, recordRedrawnButAges, redrawnButAges, type NextPage } from './next-page.ts';

// NextDetailPage holds every selector of the detail of the new dashboard.
export class NextDetailPage {
  private scrolledTo = 0;
  private chosenWidth = 0;
  private listPlace: unknown;
  private openAsked: { path: string; body: unknown }[] = [];

  constructor(
    private readonly page: Page,
    private readonly lastSequence: () => Promise<number>,
    private readonly list: NextPage,
  ) {}

  get detail(): Locator {
    return this.page.locator('[data-region="detail"]');
  }

  async expectMarksRead(said: string): Promise<void> {
    await this.list.expectMarksRead(this.detail.locator('.mk'), said);
  }

  // expectSessionLines checks the line of the head and that of the Task tab.
  async expectSessionLines(line: RegExp): Promise<void> {
    await expect(this.detail.locator('.d-owner .sline')).toHaveText(line);
    await expect(this.detail.locator('.srow .sline')).toHaveText(line);
  }

  async expectNoWait(): Promise<void> {
    await expect(this.detail).not.toContainText(/permission|waits in|waits for you/);
  }

  async expectNoSessionClaim(taskId: string): Promise<void> {
    await this.expectTask(taskId);
    await expect(this.detail.locator('.d-owner')).toContainText('not known');
    await expect(this.detail).not.toContainText(/no session/i);
  }

  async expectWait(): Promise<void> {
    await expect(this.detail.locator('.d-owner .mk.waiting')).toBeVisible();
  }

  private get handle(): Locator {
    return this.page.locator('.d-resize');
  }

  private get head(): Locator {
    return this.detail.locator('.d-head');
  }

  private section(title: string): Locator {
    return this.detail.getByRole('heading', { name: title });
  }

  async open(taskId: string): Promise<void> {
    await this.list.row(taskId).locator('.task-title').click();
    await this.expectTask(taskId);
  }

  async expectTask(taskId: string): Promise<void> {
    await expect(this.head.locator('.task-id')).toHaveText(taskId);
  }

  async expectTitle(title: string): Promise<void> {
    await expect(this.head.getByRole('heading', { name: title })).toBeVisible();
  }

  async expectStatus(status: string): Promise<void> {
    await expect(this.head.locator('.pill')).toHaveText(status);
  }

  async expectHumanText(text: string): Promise<void> {
    await expect(this.detail.locator('.d-human')).toContainText(text);
  }

  async expectSection(title: string, shown: boolean): Promise<void> {
    // The body has arrived once the block of the text for agents is there.
    await expect(this.detail.getByText('Written for agents')).toBeVisible();
    await expect(this.section(title)).toBeVisible({ visible: shown });
  }

  async openBlock(label: string): Promise<void> {
    await this.detail.locator('summary', { hasText: label }).click();
  }

  async pressMove(move: string): Promise<void> {
    await this.detail.locator(`.d-moves [data-move="${move}"]`).click();
  }

  async scrollDown(): Promise<void> {
    await expect(this.detail.locator('.d-human')).toBeVisible();
    this.scrolledTo = await this.detail.evaluate((detail) => {
      detail.scrollTop = 600;
      return detail.scrollTop;
    });
    expect(this.scrolledTo).toBeGreaterThan(300);
  }

  // waitDrawn returns once the detail has drawn its task as of the last event
  // of the board.
  async waitDrawn(): Promise<void> {
    const last = await this.lastSequence();
    await expect
      .poll(async () => Number(await this.detail.getAttribute('data-sequence')), { message: `the detail has drawn event ${last}` })
      .toBeGreaterThanOrEqual(last);
  }

  async expectNotScrolled(): Promise<void> {
    await this.waitDrawn();
    expect(await this.detail.evaluate((detail) => detail.scrollTop)).toBe(this.scrolledTo);
  }

  // passMinute moves the clock of the page, which the scenario installed, and
  // records each change of the detail that is not an age.
  async passMinute(): Promise<void> {
    await expect(this.detail.locator('.d-human, .d-body dl').first()).toBeVisible();
    await expect(this.detail).toHaveAttribute('data-sequence', /\d/);
    await recordRedrawnButAges(this.detail);
    await this.page.clock.fastForward('01:00');
    await expect(this.head.locator('.d-line').first().locator('.age')).toHaveText('1m');
  }

  async expectOnlyAgesRedrawn(): Promise<void> {
    expect(await redrawnButAges(this.detail)).toEqual([]);
  }

  async expectHeadInView(): Promise<void> {
    const [head, detail] = [await this.head.boundingBox(), await this.detail.boundingBox()];
    expect(head!.y).toBeCloseTo(detail!.y, 0);
  }

  private async width(): Promise<number> {
    return Math.round((await this.detail.boundingBox())!.width);
  }

  // dragEdge drags the edge of the detail across the window, from its place to
  // the place that to gives for it.
  private async dragEdge(to: (from: number) => number): Promise<void> {
    const edge = (await this.handle.boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, edge.y + edge.height / 2];
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(to(x), y, { steps: 4 });
    await this.page.mouse.up();
  }

  async dragWider(): Promise<void> {
    const before = await this.width();
    await this.dragEdge((x) => x - 80);
    this.chosenWidth = await this.width();
    expect(this.chosenWidth).toBe(before + 80);
  }

  // dragNarrowest drags the edge of the detail to the right edge of the window,
  // which leaves the detail its least width.
  async dragNarrowest(): Promise<void> {
    await this.dragEdge(() => this.page.viewportSize()!.width - 1);
    const least = await this.page.evaluate(() => parseFloat(getComputedStyle(document.body).getPropertyValue('--detail-min')));
    expect(await this.width()).toBe(least);
  }

  private get type(): Locator {
    return this.head.locator('.d-type');
  }

  async expectType(type: string): Promise<void> {
    await expect(this.type).toHaveText(type);
    const [id, shown, status] = await Promise.all(
      [this.head.locator('.task-id'), this.type, this.head.locator('.pill')].map(async (part) => (await part.boundingBox())!),
    );
    expect(id.x + id.width).toBeLessThanOrEqual(shown.x);
    expect(shown.x + shown.width).toBeLessThanOrEqual(status.x);
    for (const part of [shown, status]) expect(Math.abs(part.y + part.height / 2 - (id.y + id.height / 2))).toBeLessThan(3);
  }

  async expectTypeTooltip(words: string): Promise<void> {
    await expect(this.type).toHaveAttribute('title', words);
  }

  // expectWholeIdAndStatus checks that neither the id nor the status is cut or
  // covered, and that the close button after them is in the head.
  async expectWholeIdAndStatus(status: string): Promise<void> {
    await this.expectStatus(status);
    const close = this.detail.getByRole('button', { name: 'Close' });
    await expect(close).toBeInViewport({ ratio: 1 });
    const end = (await close.boundingBox())!.x;
    for (const part of [this.head.locator('.task-id'), this.head.locator('.pill')]) {
      expect(await part.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(0);
      const box = (await part.boundingBox())!;
      expect(box.x + box.width).toBeLessThanOrEqual(end);
    }
  }

  async expectTypeCut(): Promise<void> {
    await expect(this.type).toHaveCSS('text-overflow', 'ellipsis');
    expect(await this.type.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeGreaterThan(0);
    expect(await this.head.locator('.d-since').evaluate((element) => element.clientWidth)).toBe(0);
  }

  async expectChosenWidth(): Promise<void> {
    await expect.poll(() => this.width()).toBe(this.chosenWidth);
  }

  async pressWindow(agent: string): Promise<void> {
    await this.detail.locator(`.d-links [data-window="${agent}"]`).click();
  }

  async expectNoDetail(): Promise<void> {
    await expect(this.detail).toBeHidden();
  }

  async close(): Promise<void> {
    await this.detail.getByRole('button', { name: 'Close' }).click();
  }

  // keepOpenRequests answers each request to open a link and keeps it. A
  // scenario must not open a file on the machine.
  async keepOpenRequests(): Promise<void> {
    await this.page.route(/\/api\/tasks\/[^/]+\/open$/, async (route) => {
      this.openAsked.push({ path: new URL(route.request().url()).pathname, body: route.request().postDataJSON() });
      await route.fulfill({ json: { path: '/tmp/page.html' } });
    });
  }

  async pressLink(kind: string): Promise<void> {
    await this.detail.locator(`.d-links [data-link="${kind}"]`).click();
  }

  async expectOpenAsked(taskId: string, kind: string): Promise<void> {
    await expect.poll(() => this.openAsked).toEqual([{ path: `/api/tasks/${taskId}/open`, body: { kind } }]);
  }

  // chooseFolderAction presses the action beside the working folder with the
  // words of label.
  async chooseFolderAction(label: string): Promise<void> {
    const { way, shown } = folderAction(label);
    const action = this.detail.locator(`.d-links [data-folder="${way}"]`);
    await expect(action).toHaveText(shown);
    await action.click();
  }

  async expectNoFolderAction(): Promise<void> {
    await expect(this.detail.locator('.d-links')).toBeVisible();
    await expect(this.detail.locator('[data-folder]')).toHaveCount(0);
  }

  async expectOwnerSession(agent: string): Promise<void> {
    await expect(this.head.locator('.d-owner')).toContainText(agent);
  }

  // expectOwnerWaits checks that the line of the owner's session in the head
  // shows one session, which waits.
  async expectOwnerWaits(agent: string): Promise<void> {
    await this.expectOwnerSession(agent);
    await this.expectWait();
    await expect(this.head.locator('.d-owner .sline')).toContainText('waits for you');
  }

  async expectSameLook(move: string, taskId: string): Promise<void> {
    const look = (button: Locator) =>
      button.evaluate((element) => {
        const { fontSize, fontWeight, color, backgroundColor, borderRadius, padding } = getComputedStyle(element);
        return { fontSize, fontWeight, color, backgroundColor, borderRadius, padding };
      });
    const selector = `[data-act="move"][data-move="${move}"]`;
    await this.list.row(taskId).hover();
    const onRow = await look(this.list.row(taskId).locator(selector));
    await this.page.mouse.move(0, 0);
    expect(await look(this.detail.locator(`.d-moves ${selector}`))).toEqual(onRow);
  }

  async failReads(): Promise<void> {
    await this.page.route(/\/api\/tasks\/[^/?]+$/, (route) => route.fulfill({ status: 500, json: { error: 'broken' } }));
  }

  async expectReadFailed(): Promise<void> {
    await expect(this.detail.getByText('The page could not read the task. It tries again.')).toBeVisible();
  }

  async expectWholeWidth(): Promise<void> {
    await expect
      .poll(async () => {
        const box = await this.detail.boundingBox();
        return box && { left: Math.round(box.x), width: Math.round(box.width) };
      })
      .toEqual({ left: 0, width: this.page.viewportSize()!.width });
  }

  async expectHandleHidden(): Promise<void> {
    await expect(this.handle).toBeHidden();
  }

  // expectBesideList checks that the list has at least its least width and ends
  // where the detail starts.
  async expectBesideList(): Promise<void> {
    const list = this.list.list;
    await expect(list).toBeVisible();
    await expect(this.detail).toBeVisible();
    const [left, right] = [(await list.boundingBox())!, (await this.detail.boundingBox())!];
    expect(left.width).toBeGreaterThanOrEqual(259);
    expect(left.x + left.width).toBeLessThanOrEqual(right.x + 1);
  }

  private get tabs(): Locator {
    return this.detail.getByRole('tab');
  }

  // expectTabsWhole checks that each tab shows all of its label inside the
  // window and that nothing covers it.
  async expectTabsWhole(): Promise<void> {
    await expect(this.tabs).toHaveText(['Task', 'Notes', 'History', 'Map']);
    for (const tab of await this.tabs.all()) {
      await expect(tab).toBeInViewport({ ratio: 1 });
      expect(await tab.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeLessThanOrEqual(0);
      await tab.click({ trial: true });
    }
  }

  async expectTabsOnMoreLines(): Promise<void> {
    await expect.poll(async () => new Set(await this.tabs.evaluateAll((tabs) => tabs.map((tab) => tab.getBoundingClientRect().top))).size).toBeGreaterThan(1);
  }

  // expectBannerAbove checks that the banner of the page ends where the detail
  // starts, and that nothing covers it.
  async expectBannerAbove(): Promise<void> {
    const { banner } = this.list;
    await expect(banner).toBeVisible();
    await banner.click({ trial: true });
    const [top, below] = [(await banner.boundingBox())!, (await this.detail.boundingBox())!];
    expect(top.y + top.height).toBeLessThanOrEqual(below.y + 1);
  }

  async pressNote(): Promise<void> {
    await this.detail.locator('.d-moves [data-act="note"]').click();
  }

  async expectCloseInView(): Promise<void> {
    await expect(this.detail.getByRole('button', { name: 'Close' })).toBeInViewport({ ratio: 1 });
  }

  // expectClosedOnTheDashboard says that the page is still the dashboard and
  // shows no detail.
  async expectClosedOnTheDashboard(): Promise<void> {
    await this.list.expectListShown();
    await this.expectNoDetail();
  }

  async followTaskLink(taskId: string): Promise<void> {
    await this.detail.locator('.d-human a.task-link', { hasText: taskId }).click();
  }

  async goBack(): Promise<void> {
    await this.page.goBack();
  }

  async goForward(): Promise<void> {
    await this.page.goForward();
  }

  async expectLeftDashboard(): Promise<void> {
    await expect.poll(() => new URL(this.page.url()).pathname).not.toContain('/next/');
  }

  // openByAddress loads the page directly with the address of the detail of
  // taskId, with no load of the list's address before it.
  async openByAddress(url: string, taskId: string): Promise<void> {
    await this.page.goto(`${new URL('next/', url)}#task=${taskId}`);
    await this.expectTask(taskId);
  }

  // noteList records the place of the list and the rows it shows.
  async noteList(): Promise<void> {
    this.listPlace = await this.list.listPlace();
  }

  async expectSameList(): Promise<void> {
    await expect.poll(() => this.list.listPlace()).toEqual(this.listPlace);
  }

  async visitTask(taskId: string): Promise<void> {
    await this.page.evaluate((id) => (location.hash = `task=${id}`), taskId);
  }

  async expectNotice(text: string): Promise<void> {
    await expect(this.page.getByRole('status').filter({ hasText: text })).toBeVisible();
  }

  async expectBodyTable(header: string[], rows: number): Promise<void> {
    await this.expectTable(this.detail.locator('.d-rest'), header, rows);
  }

  async expectBodyRow(cells: string[]): Promise<void> {
    await expect(this.detail.locator('.d-rest table tbody tr td')).toHaveText(cells);
  }

  async expectBodyCode(code: string): Promise<void> {
    await expect(this.detail.locator('.d-rest table tbody td code')).toHaveText(code);
  }

  async expectNoteTable(header: string[], rows: number): Promise<void> {
    await this.expectTable(this.detail.locator('.note .n-text'), header, rows);
  }

  private async expectTable(box: Locator, header: string[], rows: number): Promise<void> {
    await expect(box.locator('table thead th')).toHaveText(header);
    await expect(box.locator('table tbody tr')).toHaveCount(rows);
  }

  async expectOnlyTableScrollsSideways(): Promise<void> {
    const table = this.detail.locator('.d-rest table');
    await expect(table).toBeVisible();
    const overflow = (element: Locator) => element.evaluate((e) => e.scrollWidth - e.clientWidth);
    await expect.poll(() => overflow(table)).toBeGreaterThan(0);
    expect(await overflow(this.detail)).toBeLessThanOrEqual(0);
    expect(await overflow(this.detail.locator('.d-body'))).toBeLessThanOrEqual(0);
  }

  // expectInertText checks that tag is shown as written, and that the script in
  // it did not set the global ran.
  async expectInertText(tag: string, ran: string): Promise<void> {
    const body = this.detail.locator('.d-rest');
    await expect(body).toContainText(tag);
    await expect(body.locator('script')).toHaveCount(0);
    expect(await this.page.evaluate((name) => name in window, ran)).toBe(false);
  }

  async expectBodyTaskLink(text: string, target: string): Promise<void> {
    await expect(this.detail.locator('.d-rest a.task-link', { hasText: text })).toHaveAttribute('href', `#task=${target}`);
  }

  // placeOf returns where the first row, the text of the detail and the top bar
  // are, in pixels from the top of the window.
  private async placeOf(): Promise<{ row: number; text: number; bar: number }> {
    return this.page.evaluate(() => {
      const top = (selector: string) => document.querySelector(selector)!.getBoundingClientRect().top;
      return { row: top('[data-region="list"] [data-task]'), text: top('[data-region="detail"] .d-human'), bar: top('#top') };
    });
  }

  private placed = { row: 0, text: 0, bar: 0 };

  async notePlaces(): Promise<void> {
    await expect(this.detail.locator('.d-human')).toBeVisible();
    this.placed = await this.placeOf();
  }

  // scrollOver turns the wheel by pixels over region, and waits until it has
  // scrolled.
  private async scrollOver(region: Locator, pixels: number): Promise<void> {
    await region.hover();
    await this.page.mouse.wheel(0, pixels);
    await expect.poll(() => region.evaluate((e) => e.scrollTop)).toBeGreaterThan(0);
  }

  async scrollListBy(pixels: number): Promise<void> {
    await this.scrollOver(this.list.list, pixels);
  }

  async scrollDetailBy(pixels: number): Promise<void> {
    await this.scrollOver(this.detail, pixels);
  }

  async expectRowsMoved(): Promise<void> {
    expect((await this.placeOf()).row).toBeLessThan(this.placed.row);
  }

  async expectRowsStill(): Promise<void> {
    expect((await this.placeOf()).row).toBe(this.placed.row);
  }

  async expectDetailTextMoved(): Promise<void> {
    expect((await this.placeOf()).text).toBeLessThan(this.placed.text);
  }

  async expectDetailTextStill(): Promise<void> {
    expect((await this.placeOf()).text).toBe(this.placed.text);
  }

  async expectTopBarStill(): Promise<void> {
    expect((await this.placeOf()).bar).toBe(this.placed.bar);
  }

  async expectListScrolls(): Promise<void> {
    const list = this.list.list;
    await expect.poll(() => list.evaluate((e) => e.scrollHeight - e.clientHeight)).toBeGreaterThan(0);
  }

  async expectPageDoesNotScroll(): Promise<void> {
    const scrolled = await this.page.evaluate(() => {
      window.scrollTo(0, 300);
      const root = document.scrollingElement!;
      return { y: window.scrollY, overflow: root.scrollHeight - root.clientHeight };
    });
    expect(scrolled).toEqual({ y: 0, overflow: 0 });
  }

  // expectDetailFillsTheHeight checks that the detail and its handle run from
  // the bottom of the top bar to the bottom of the window.
  async expectDetailFillsTheHeight(): Promise<void> {
    const edges = async (box: Locator) => {
      const { y, height } = (await box.boundingBox())!;
      return [Math.round(y), Math.round(y + height)];
    };
    const bar = await edges(this.page.locator('#top'));
    const window = this.page.viewportSize()!.height;
    expect(await edges(this.detail)).toEqual([bar[1], window]);
    expect(await edges(this.handle)).toEqual([bar[1], window]);
  }

  // dragWiderNearTheBottom drags the edge of the detail by pixels to the left,
  // from a place near the bottom of the window, and returns how much wider
  // the detail is.
  async dragWiderNearTheBottom(pixels: number): Promise<number> {
    const before = await this.width();
    const edge = (await this.handle.boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, edge.y + edge.height - 10];
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(x - pixels, y, { steps: 4 });
    await this.page.mouse.up();
    return (await this.width()) - before;
  }

  async expectSessionRows(lines: string[]): Promise<void> {
    await expect(this.detail.locator('.srow')).toHaveCount(lines.length);
    await expect(this.detail.locator('.srow')).toHaveText(lines.map((line) => new RegExp(line)));
  }
}
