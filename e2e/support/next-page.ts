import { expect, type Locator, type Page } from '@playwright/test';
import { LivePage } from './live-page.ts';

// A mutation of the list, by the id of the row it is in; "" is outside every row.
type Redrawn = { rows: string[] };

declare global {
  interface Window {
    before?: { rows: [Element, string | null][]; redrawn: Redrawn };
  }
}

// NextPage holds every selector of the new dashboard; a step never names one.
export class NextPage extends LivePage {
  async open(url: string): Promise<void> {
    await this.goTo(new URL('next/', url));
  }

  // serveNewestFirst makes each later list of tasks reach the page in the
  // opposite order. The board itself never changes the order of its tasks.
  async serveNewestFirst(): Promise<void> {
    await this.page.route('**/api/tasks', async (route) => {
      const response = await route.fetch();
      const tasks: unknown[] = await response.json();
      await route.fulfill({ response, json: tasks.reverse() });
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
    await this.list.evaluate((list) => {
      const redrawn: Redrawn = { rows: [] };
      const rowOf = (node: Node) =>
        (node instanceof Element ? node : node.parentElement)?.closest('[data-task]')?.getAttribute('data-task') ?? '';
      new MutationObserver((records) => {
        for (const r of records) {
          const added = [...r.addedNodes].filter((n) => !(n instanceof Element && n.hasAttribute('data-task')));
          if (r.type === 'childList' && r.removedNodes.length === 0 && added.length === 0) continue;
          redrawn.rows.push(rowOf(r.target));
        }
      }).observe(list, { subtree: true, childList: true, attributes: true, characterData: true });
      const rows = [...list.querySelectorAll('[data-task]')];
      window.before = { rows: rows.map((row) => [row, row.getAttribute('data-task')]), redrawn };
    });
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
