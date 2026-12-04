import { expect, type Page } from '@playwright/test';

// LivePage is a page of the dashboard that follows the event stream and says
// how far it has drawn the board.
export class LivePage {
  // openedAt is the board's last sequence when the page was last opened.
  openedAt?: number;
  // readsHeld says that a step holds the reads of the tasks.
  protected readsHeld = false;
  // serverStopped says that no server answers the page.
  serverStopped = false;

  constructor(
    protected readonly page: Page,
    protected readonly lastSequence: () => Promise<number>,
  ) {}

  // markLoad leaves a value that only this load of the page holds.
  async markLoad(): Promise<void> {
    await this.page.evaluate(() => Object.assign(window, { loadMark: true }));
  }

  async expectNoReload(): Promise<void> {
    expect(await this.page.evaluate(() => 'loadMark' in window)).toBe(true);
  }

  protected async goTo(url: URL): Promise<void> {
    this.openedAt = await this.lastSequence();
    await this.page.goto(url.toString());
    await this.expectLive();
  }

  // waitForBoard returns once the page has drawn the last event of the board.
  // With no page open, with its reads of the tasks held, or with its server
  // stopped, or after the browser has left the dashboard, there is nothing to
  // wait for.
  async waitForBoard(): Promise<void> {
    if (this.openedAt === undefined || this.readsHeld || this.serverStopped) return;
    if (!/^https?:/.test(this.page.url())) return;
    const last = await this.lastSequence();
    const status = this.page.locator('#live-status');
    await expect
      .poll(async () => Number(await status.getAttribute('data-sequence')), {
        message: `the page has drawn event ${last} of the board`,
        timeout: 10000,
      })
      .toBeGreaterThanOrEqual(last);
  }

  // drawnSequence is the sequence of the board up to which the page says it
  // has drawn.
  async drawnSequence(): Promise<number> {
    return Number(await this.page.locator('#live-status').getAttribute('data-sequence'));
  }

  // streamState is what the page says about its stream and how far it has
  // drawn, or that it gave no answer within limit milliseconds. A page that
  // cannot be asked gives the reason.
  async streamState(limit: number): Promise<string> {
    let timer: NodeJS.Timeout | undefined;
    const silent = new Promise<string>((resolve) => {
      timer = setTimeout(() => resolve(`no answer in ${limit} ms`), limit);
    });
    const answer = this.page
      .locator('#live-status')
      .evaluateAll(([status]) => {
        if (!status) return 'no live status';
        const { state, sequence } = (status as HTMLElement).dataset;
        return `stream ${state}, drawn to event ${sequence}`;
      })
      .catch((err: Error) => `cannot be asked: ${err.message}`);
    try {
      return await Promise.race([answer, silent]);
    } finally {
      clearTimeout(timer);
    }
  }

  // expectLive waits for the event stream, so that a change made after the
  // page opened reaches it.
  async expectLive(timeout?: number): Promise<void> {
    await this.expectState('live', timeout);
  }

  // expectState waits until the page says this about its event stream.
  async expectState(state: 'live' | 'lost', timeout?: number): Promise<void> {
    await expect(this.page.locator('#live-status')).toHaveAttribute('data-state', state, { timeout });
  }
}
