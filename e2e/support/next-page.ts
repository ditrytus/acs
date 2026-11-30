import { expect, type Locator, type Page, type Response } from '@playwright/test';
import { LivePage } from './live-page.ts';

// A mutation of the list, by the id of the row and the name of the cell it is
// in; "" is outside every row or cell. page holds a mutation anywhere on the
// page that is not an age.
type Redrawn = { rows: string[]; cells: string[]; page: string[] };

declare global {
  interface Window {
    before?: { rows: [Element, string | null][]; redrawn: Redrawn };
  }
}

// NextPage holds every selector of the new dashboard; a step never names one.
export class NextPage extends LivePage {
  // answers holds the answer to each read of the tasks that the page started
  // since noteRows, and drawnAtNote the sequence it had drawn then.
  private answers: Promise<Response>[] = [];
  private drawnAtNote = 0;
  private ageAtNote = '';

  async open(url: string): Promise<void> {
    await this.goTo(new URL('next/', url));
  }

  // serveNewestFirst makes each later list of tasks reach the page in the
  // opposite order. The board itself never changes the order of its tasks.
  async serveNewestFirst(): Promise<void> {
    await this.page.route(/\/api\/tasks(\?.*)?$/, async (route) => {
      const url = new URL(route.request().url());
      const since = url.searchParams.has('since');
      url.search = '';
      const response = await route.fetch({ url: url.toString() });
      const tasks: unknown[] = (await response.json()).reverse();
      await route.fulfill({ response, json: since ? { full: true, tasks, gone: [] } : tasks });
    });
  }

  private get list(): Locator {
    return this.page.locator('[data-region="list"]');
  }

  private row(taskId: string): Locator {
    return this.list.locator(`[data-task="${taskId}"]`);
  }

  async expectRow(taskId: string, title: string): Promise<void> {
    await expect(this.row(taskId).locator('.task-id')).toHaveText(taskId);
    await expect(this.row(taskId).locator('.task-title')).toHaveText(title);
  }

  // noteRows keeps the rows of the list as they are now. It then records each
  // later change of the list, but not a change that only adds a row.
  async noteRows(): Promise<void> {
    this.drawnAtNote = await this.drawnSequence();
    this.answers = [];
    this.page.on('request', (request) => {
      if (new URL(request.url()).pathname !== '/api/tasks') return;
      this.answers.push(request.response().then((response) => response!));
    });
    await this.list.evaluate((list) => {
      const redrawn: Redrawn = { rows: [], cells: [], page: [] };
      const elementOf = (node: Node) => (node instanceof Element ? node : node.parentElement);
      const nameOf = (node: Node, attribute: string) =>
        elementOf(node)?.closest(`[${attribute}]`)?.getAttribute(attribute) ?? '';
      new MutationObserver((records) => {
        for (const r of records) {
          const added = [...r.addedNodes].filter((n) => !(n instanceof Element && n.hasAttribute('data-task')));
          if (r.type === 'childList' && r.removedNodes.length === 0 && added.length === 0) continue;
          redrawn.rows.push(nameOf(r.target, 'data-task'));
          redrawn.cells.push(nameOf(r.target, 'data-cell'));
        }
      }).observe(list, { subtree: true, childList: true, attributes: true, characterData: true });
      new MutationObserver((records) => {
        for (const r of records) {
          if (!elementOf(r.target)?.closest('.age')) redrawn.page.push(`${r.type} in ${elementOf(r.target)?.outerHTML}`);
        }
      }).observe(document.body, { subtree: true, childList: true, attributes: true, characterData: true });
      const rows = [...list.querySelectorAll('[data-task]')];
      window.before = { rows: rows.map((row) => [row, row.getAttribute('data-task')]), redrawn };
    });
  }

  async noteAge(taskId: string): Promise<void> {
    this.ageAtNote = await this.age(taskId).innerText();
    expect(this.ageAtNote).toMatch(/^\d+s$/);
  }

  private age(taskId: string): Locator {
    return this.row(taskId).locator('.s-sess .age');
  }

  // installClock gives the page a clock that a step can move. Call it before
  // the page opens.
  async installClock(): Promise<void> {
    await this.page.clock.install();
  }

  async passMinute(taskId: string): Promise<void> {
    await this.noteAge(taskId);
    await this.page.clock.fastForward('01:00');
  }

  async expectAgeMinuteOlder(taskId: string): Promise<void> {
    await expect(this.age(taskId)).toHaveText('1m');
  }

  async expectOnlyAgesRedrawn(): Promise<void> {
    const changes = await this.page.evaluate(() => window.before!.redrawn.page);
    expect(changes).toEqual([]);
  }

  async expectBasics(taskId: string, emoji: string, title: string, status: string, owner: string): Promise<void> {
    await this.expectRow(taskId, title);
    await expect(this.row(taskId).locator('.emo')).toHaveText(emoji);
    await expect(this.row(taskId).locator('.s-status .pill')).toHaveText(status);
    await expect(this.row(taskId).locator('.owner')).toHaveText(owner);
  }

  async expectNote(title: string, taskId: string, note: string): Promise<void> {
    await expect(this.row(taskId).locator('.note'), `the note of ${title}`).toHaveText(note);
  }

  async expectSession(taskId: string, kind: string, line: string | RegExp): Promise<void> {
    await this.expectMark(taskId, kind);
    await this.expectSessionLine(taskId, line);
  }

  async expectMark(taskId: string, kind: string): Promise<void> {
    await expect(this.row(taskId).locator(`.s-sess .mk.${kind}`)).toBeVisible();
  }

  async expectSessionLine(taskId: string, line: string | RegExp): Promise<void> {
    await expect(this.row(taskId).locator('.s-sess .sessline')).toHaveText(line);
  }

  // expectToolRunning checks a line that names tool with a time in seconds.
  async expectToolRunning(taskId: string, tool: string): Promise<void> {
    const line = this.row(taskId).locator('.s-sess .sessline');
    await expect(line.locator('.tool')).toHaveText(tool);
    await expect(line).toHaveText(/ · \d+s$/);
  }

  // expectCutTool checks what the screen shows, not the text of the elements:
  // the name is wider than its room, and the age ends inside the line.
  async expectCutTool(taskId: string, age: string): Promise<void> {
    const line = this.row(taskId).locator('.s-sess .sessline');
    await expect(line.locator('.age')).toHaveText(age);
    const shown = await line.evaluate((line) => {
      const tool = line.querySelector('.tool')!;
      const age = line.querySelector('.age')!;
      return {
        cut: getComputedStyle(tool).textOverflow === 'ellipsis' && tool.scrollWidth > tool.clientWidth,
        whole: age.scrollWidth <= age.clientWidth && age.getBoundingClientRect().right <= line.getBoundingClientRect().right,
      };
    });
    expect(shown).toEqual({ cut: true, whole: true });
  }

  // expectRedrawnOnlySession checks that each change since noteRows is in the
  // session of the task: its column, or its mark in a narrow list.
  async expectRedrawnOnlySession(taskId: string): Promise<void> {
    const redrawn = await this.page.evaluate(() => window.before!.redrawn);
    expect([...new Set(redrawn.rows)]).toEqual([taskId]);
    expect(redrawn.cells.filter((cell) => !['mark', 'session', 'sign'].includes(cell))).toEqual([]);
  }

  async expectEqualHeights(): Promise<void> {
    const rows = this.list.locator('[data-task]');
    await expect(rows).toHaveCount(2);
    const heights = await rows.evaluateAll((all) => all.map((row) => row.getBoundingClientRect().height));
    expect(heights[1]).toBe(heights[0]);
  }

  async expectRedrawnOnlyCell(taskId: string, cell: string): Promise<void> {
    const redrawn = await this.page.evaluate(() => window.before!.redrawn);
    expect([...new Set(redrawn.rows)]).toEqual([taskId]);
    expect([...new Set(redrawn.cells)]).toEqual([cell]);
  }

  // expectAskedForChanges checks that each read since noteRows named a
  // sequence the page had drawn and was answered with changes only, and that
  // one of those answers brought the task.
  async expectAskedForChanges(taskId: string): Promise<void> {
    expect(this.answers.length).toBeGreaterThan(0);
    const brought: string[] = [];
    for (const response of await Promise.all(this.answers)) {
      const url = new URL(response.url());
      expect(Number(url.searchParams.get('since')), url.toString()).toBeGreaterThanOrEqual(this.drawnAtNote);
      const answer: { full: boolean; tasks: { id: string }[] } = await response.json();
      expect(answer.full, `${url} answered with the whole list`).toBe(false);
      brought.push(...answer.tasks.map((task) => task.id));
    }
    expect(brought).toContain(taskId);
  }

  async openDark(url: string): Promise<void> {
    await this.page.emulateMedia({ colorScheme: 'dark' });
    await this.open(url);
  }

  // expectDarkColours checks the dark theme's colour of the page's ground, of
  // the list's surface and of the text.
  async expectDarkColours(): Promise<void> {
    await expect(this.page.locator('body')).toHaveCSS('background-color', 'rgb(21, 20, 19)');
    await expect(this.page.locator('body')).toHaveCSS('color', 'rgb(236, 234, 229)');
    await expect(this.list).toHaveCSS('background-color', 'rgb(29, 28, 26)');
  }

  async expectSameRows(): Promise<void> {
    const same = await this.list.evaluate((list) => {
      const rows = window.before?.rows ?? [];
      const now = new Set(list.querySelectorAll('[data-task]'));
      return rows.length > 0 && rows.every(([row, id]) => now.has(row) && row.getAttribute('data-task') === id);
    });
    expect(same).toBe(true);
  }

  async expectRedrawnOnly(taskId: string): Promise<void> {
    const rows = await this.page.evaluate(() => window.before!.redrawn.rows);
    expect([...new Set(rows)]).toEqual([taskId]);
  }
}
