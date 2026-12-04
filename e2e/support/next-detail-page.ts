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

  async expectNoWait(): Promise<void> {
    await expect(this.detail).not.toContainText(/permission|waits in|waits for you/);
  }

  async expectWait(): Promise<void> {
    await expect(this.detail.locator('.d-owner .mk.waiting')).toBeVisible();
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

  async dragWider(): Promise<void> {
    const before = await this.width();
    const edge = (await this.page.locator('.d-resize').boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, edge.y + edge.height / 2];
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(x - 80, y, { steps: 4 });
    await this.page.mouse.up();
    this.chosenWidth = await this.width();
    expect(this.chosenWidth).toBe(before + 80);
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
}
