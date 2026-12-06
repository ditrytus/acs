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
    await expect(this.detail.locator('.d-owner')).toHaveText('coordinator');
    await expect(this.detail.locator('.d-owner .mk')).toHaveCount(0);
    await expect(this.detail).not.toContainText(/no session/i);
  }

  async expectWait(): Promise<void> {
    await expect(this.detail.locator('.d-owner .mk.waiting')).toBeVisible();
  }

  private get handle(): Locator {
    return this.page.locator('.d-resize');
  }

  get head(): Locator {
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
  // the place that to gives for it. at gives the height to hold the edge at.
  private async dragEdge(to: (from: number) => number, at = (edge: { y: number; height: number }) => edge.y + edge.height / 2): Promise<void> {
    const edge = (await this.handle.boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, at(edge)];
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

  async expectOwnerEmpty(): Promise<void> {
    await expect(this.head.locator('.d-owner')).toHaveText('');
  }

  async expectOwnerSays(words: string): Promise<void> {
    await expect(this.head.locator('.d-owner')).toHaveText(words);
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

  get noteButton(): Locator {
    return this.detail.locator('.d-moves [data-act="note"]');
  }

  async pressNote(): Promise<void> {
    await this.noteButton.click();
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

  private textPlace = 0;

  private textTop(): Promise<number> {
    return this.detail.locator('.d-human').evaluate((e) => e.getBoundingClientRect().top);
  }

  async noteTextPlace(): Promise<void> {
    await expect(this.detail.locator('.d-human')).toBeVisible();
    this.textPlace = await this.textTop();
  }

  async scrollDetailBy(pixels: number): Promise<void> {
    await this.detail.hover();
    await this.page.mouse.wheel(0, pixels);
    await expect.poll(() => this.detail.evaluate((e) => e.scrollTop)).toBeGreaterThan(0);
  }

  async expectTextMoved(): Promise<void> {
    await expect.poll(() => this.textTop()).toBeLessThan(this.textPlace);
  }

  async expectTextStill(): Promise<void> {
    await expect.poll(() => this.textTop()).toBe(this.textPlace);
  }

  // expectDetailFillsTheHeight checks that the detail and its handle run from
  // the bottom of the top bar to the bottom of the window.
  async expectDetailFillsTheHeight(): Promise<void> {
    const edges = async (box: Locator) => {
      const { y, height } = (await box.boundingBox())!;
      return [Math.round(y), Math.round(y + height)];
    };
    const bottom = (await edges(this.list.topBar))[1];
    const window = this.page.viewportSize()!.height;
    expect(await edges(this.detail)).toEqual([bottom, window]);
    expect(await edges(this.handle)).toEqual([bottom, window]);
  }

  // dragWiderNearTheBottom drags the edge of the detail by pixels to the left,
  // from a place near the bottom of the window.
  async dragWiderNearTheBottom(pixels: number): Promise<void> {
    this.widthBefore = await this.width();
    await this.dragEdge((x) => x - pixels, (edge) => edge.y + edge.height - 10);
  }

  private widthBefore = 0;

  async expectWiderBy(pixels: number): Promise<void> {
    expect(await this.width()).toBe(this.widthBefore + pixels);
  }

  // expectEndedSessionRows checks that the Task tab has a line for each of the
  // ended sessions that are over, and one for the session that runs.
  async expectEndedSessionRows(ended: number): Promise<void> {
    const rows = this.detail.locator('.srow');
    await expect(rows).toHaveCount(ended + 1);
    await expect(rows.filter({ hasText: /ended/ })).toHaveCount(ended);
    await expect(rows.filter({ hasNotText: /ended/ })).toHaveCount(1);
  }

  // expectSessionRows checks the lines of the Task tab's sessions, in the order
  // of the board: each pattern reads one line.
  async expectSessionRows(lines: RegExp[]): Promise<void> {
    await expect(this.detail.locator('.srow')).toHaveCount(lines.length);
    await expect(this.detail.locator('.srow')).toHaveText(lines);
  }

  // expectFactTasks checks that the fact called name lists the task.
  async expectFactTasks(name: string, taskId: string): Promise<void> {
    const fact = this.detail.locator('dl.facts dt').filter({ hasText: new RegExp(`^${name}$`) });
    await expect(fact.locator('xpath=following-sibling::dd[1]').getByRole('link', { name: taskId })).toBeVisible();
  }

  // expectHeadOrder checks that the head shows the emoji before the id, and the
  // title under both.
  async expectHeadOrder(emoji: string, id: string, title: string): Promise<void> {
    await expect(this.head.locator('.emo')).toHaveText(emoji);
    await this.expectTask(id);
    const [emo, task, name] = await Promise.all(['.emo', '.task-id', 'h2'].map(async (selector) => (await this.head.locator(selector).boundingBox())!));
    expect(emo.x).toBeLessThan(task.x);
    expect(name.y).toBeGreaterThan(emo.y + emo.height - 1);
    await this.expectTitle(title);
  }

  async expectHumanBeforeAgents(text: string): Promise<void> {
    await this.expectHumanText(text);
    const [human, agents] = await Promise.all(['.d-human', '.d-agents'].map(async (selector) => (await this.detail.locator(selector).boundingBox())!));
    expect(human.y).toBeLessThan(agents.y);
  }

  // expectBodyMarkup checks the open block of text for agents: its heading, the
  // items of its list, its inline code, its bold text and its block of code.
  async expectBodyMarkup(shown: { heading: string; items: string[]; code: string; bold: string; block: string }): Promise<void> {
    const body = this.detail.locator('.d-rest');
    await expect(body.getByRole('heading', { name: shown.heading })).toBeVisible();
    await expect(body.locator('li')).toHaveText(shown.items);
    await expect(body.locator(':not(pre) > code')).toHaveText(shown.code);
    await expect(body.locator('strong')).toHaveText(shown.bold);
    await expect(body.locator('pre code')).toContainText(shown.block);
  }

  async expectHumanLink(url: string, name: string): Promise<void> {
    const link = this.detail.locator('.d-human').getByRole('link', { name, exact: true });
    await expect(link).toHaveAttribute('href', url);
    await expect(link).toHaveAttribute('target', '_blank');
  }

  async expectMoves(moves: string[]): Promise<void> {
    await expect(this.detail.locator('.d-moves [data-move]')).toHaveText(moves.map((move) => `→ ${move}`));
  }
}
