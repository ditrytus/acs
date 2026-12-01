import { expect, type Locator, type Page } from '@playwright/test';
import { LivePage } from './live-page.ts';

export interface Point {
  x: number;
  y: number;
}

// DashboardPage holds every selector of the dashboard; a step never names one.
export class DashboardPage extends LivePage {
  private tops?: Record<Part, number>;
  private columnWidth?: number;

  async open(url: string, params: Record<string, string> = {}): Promise<void> {
    const target = new URL(url);
    for (const [name, value] of Object.entries(params)) target.searchParams.set(name, value);
    await this.goTo(target);
  }

  // markLoad leaves a value that only this load of the page holds.
  async markLoad(): Promise<void> {
    await this.page.evaluate(() => Object.assign(window, { loadMark: true }));
  }

  async expectNoReload(): Promise<void> {
    expect(await this.page.evaluate(() => 'loadMark' in window)).toBe(true);
  }

  async reload(): Promise<void> {
    this.openedAt = await this.lastSequence();
    await this.page.reload();
    await this.expectLive();
  }

  async resizeTo(width: number): Promise<void> {
    await this.page.setViewportSize({ width, height: 800 });
  }

  private graph(workflow: string): Locator {
    return this.page.locator(`.graph[data-workflow="${workflow}"]`);
  }

  private statusBox(status: string, workflow?: string): Locator {
    const scope = workflow ? this.graph(workflow) : this.page;
    return scope.locator(`.status-box[data-status="${status}"]`);
  }

  private chip(taskId: string, scope: Locator | Page = this.page): Locator {
    return scope.locator(`.chip[data-chip-id="${taskId}"]`);
  }

  private get tabStrip(): Locator {
    return this.page.locator('#right-tabs');
  }

  private get needsYouTab(): Locator {
    return this.tabStrip.locator('.right-tab', { hasText: /^Needs you/ });
  }

  private limitPill(name: string): Locator {
    return this.page.locator(`#counts .count-pill[data-limit="${name}"]`);
  }

  async expectLimit(name: string, count: number, max: number, full: boolean): Promise<void> {
    await this.waitForBoard();
    const pill = this.limitPill(name);
    await expect(pill).toHaveText(`${name} ${count} of ${max}`);
    await expect(pill).toHaveClass(full ? /\blimit-full\b/ : /^(?!.*\blimit-full\b)/);
  }

  async expectLimitTasks(name: string, ids: string[]): Promise<void> {
    await expect(this.limitPill(name)).toHaveAttribute('title', ids.join(', '));
  }

  async expectTaskInStatus(taskId: string, status: string): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status))).toBeVisible();
  }

  async expectTaskInStatusOf(taskId: string, status: string, workflow: string, timeout?: number): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status, workflow))).toBeVisible({ timeout });
  }

  async expectTaskNotInStatus(taskId: string, status: string, timeout?: number): Promise<void> {
    await expect(this.chip(taskId, this.statusBox(status))).toHaveCount(0, { timeout });
  }

  async select(taskId: string): Promise<void> {
    await this.chip(taskId).click();
  }

  async pressMoveTo(status: string): Promise<void> {
    await this.page.locator(`.move-group[data-status="${status}"] .move-btn`).locator('visible=true').click();
  }

  // layers is the statuses of a workflow's graph, one list for each layer
  // from left to right.
  private async layers(workflow: string): Promise<string[][]> {
    return this.graph(workflow)
      .locator('.lanes .layer')
      .evaluateAll((layers) =>
        layers.map((layer) =>
          Array.from(layer.querySelectorAll<HTMLElement>('.status-box')).map((box) => box.dataset.status!),
        ),
      );
  }

  private async layerOf(workflow: string, status: string): Promise<number> {
    const layers = await this.layers(workflow);
    const index = layers.findIndex((layer) => layer.includes(status));
    expect(index, `${status} is in a layer of ${workflow}`).toBeGreaterThanOrEqual(0);
    return index;
  }

  async expectLayerOrder(workflow: string, statuses: string[]): Promise<void> {
    await expect(this.graph(workflow)).toBeVisible();
    let previous = -1;
    for (const status of statuses) {
      const index = await this.layerOf(workflow, status);
      expect(index, `${status} is right of the status before it`).toBeGreaterThan(previous);
      previous = index;
    }
  }

  async expectLaterLayer(workflow: string, status: string, than: string): Promise<void> {
    await expect(this.graph(workflow)).toBeVisible();
    expect(await this.layerOf(workflow, status)).toBeGreaterThan(await this.layerOf(workflow, than));
  }

  async expectOnShelf(workflow: string, status: string): Promise<void> {
    const box = this.graph(workflow).locator('.shelf-row').locator(`.status-box[data-status="${status}"]`);
    await expect(box).toBeVisible();
    const shelf = (await box.boundingBox())!;
    const lanes = (await this.graph(workflow).locator('.lanes').boundingBox())!;
    expect(shelf.y).toBeGreaterThanOrEqual(lanes.y + lanes.height);
  }

  async expectNoStatusBox(status: string): Promise<void> {
    await expect(this.page.locator('.graph').first()).toBeVisible();
    await expect(this.statusBox(status)).toHaveCount(0);
  }

  async expectHeadingBar(workflow: string, counts: string): Promise<void> {
    const bar = this.graph(workflow).locator('.workflow-bar');
    await expect(bar.locator('h2')).toHaveText(workflow);
    await expect(bar.locator('.workflow-bar-counts')).toHaveText(counts);
  }

  async workflowNames(): Promise<string[]> {
    await expect(this.page.locator('.graph').first()).toBeVisible();
    return this.page.locator('.graph').evaluateAll((graphs) => graphs.map((g) => (g as HTMLElement).dataset.workflow!));
  }

  // expectChipSessionLines checks the session lines of a chip: exactly these,
  // in this order. A running line also carries the age of its last activity,
  // so each line only has to start with its text.
  async expectChipSessionLines(taskId: string, lines: string[]): Promise<void> {
    const shown = this.chip(taskId).locator('.chip-session-text');
    await expect(shown).toHaveText(lines.map((line) => new RegExp(`^${line.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( · .*)?$`)));
  }

  // expectChipSessionText checks the whole text of a chip's one session line.
  async expectChipSessionText(taskId: string, text: RegExp): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-session-text')).toHaveText([text]);
  }

  // expectChipInTool checks that the one session line of a chip says that the
  // developer is in tool.
  async expectChipInTool(taskId: string, tool: string): Promise<void> {
    await this.expectChipSessionText(taskId, new RegExp(`^developer · in ${tool} for \\d+s$`));
  }

  // expectToolNameInView checks that the one session line of a chip shows the
  // whole name of the running tool.
  async expectToolNameInView(taskId: string, tool: string): Promise<void> {
    await this.expectInView(taskId, '.chip-session-tool', tool);
  }

  // expectToolTimeInView checks that the one session line of a chip shows the
  // whole time of the running tool.
  async expectToolTimeInView(taskId: string): Promise<void> {
    await this.expectInView(taskId, '.session-age', /for \d+s$/);
  }

  // expectInView checks that a part of the one session line of a chip, which
  // can jump to a window, reads text and shows in full: neither it nor the
  // line cuts it off.
  private async expectInView(taskId: string, part: string, text: string | RegExp): Promise<void> {
    const line = this.chip(taskId).locator('.chip-session-line');
    await expect(line.locator('.focus-btn')).toBeVisible();
    await expect(line.locator(part)).toHaveText(text, { useInnerText: false });
    const cut = await line.locator(part).evaluate((el) => {
      const whole = el.closest('.chip-session-text')!;
      return el.scrollWidth > el.clientWidth + 1 || el.getBoundingClientRect().right > whole.getBoundingClientRect().right + 0.5;
    });
    expect(cut, `${part} is cut off`).toBe(false);
  }

  async expectChipFirstLine(taskId: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(new RegExp(`^\\S+ ${taskId}$`));
  }

  async expectChipSecondLine(taskId: string, title: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-title')).toHaveText(title);
  }

  async expectBadges(taskId: string, badges: string[]): Promise<void> {
    const shown = this.chip(taskId).locator('.chip-badges .badge');
    for (const badge of badges) await expect(shown.filter({ hasText: new RegExp(`^${badge}$`) })).toHaveCount(1);
  }

  async expectChipEmoji(taskId: string, emoji: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(`${emoji} ${taskId}`);
  }

  async chipIdText(taskId: string): Promise<string> {
    const id = this.chip(taskId).locator('.chip-id');
    await expect(id).toBeVisible();
    return (await id.textContent())!;
  }

  async expectChipIdText(taskId: string, text: string): Promise<void> {
    await expect(this.chip(taskId).locator('.chip-id')).toHaveText(text);
  }

  async expectBadge(taskId: string, badge: string): Promise<void> {
    await this.expectBadges(taskId, [badge]);
  }

  async expectNoPriorityBadge(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toBeVisible();
    await expect(this.chip(taskId).locator('.chip-badges .badge').filter({ hasText: /^P\d+$/ })).toHaveCount(0);
  }

  // statusOfChip is the status of the box that holds the task's chip.
  async statusOfChip(taskId: string): Promise<string> {
    const box = this.page.locator('.status-box', { has: this.chip(taskId) });
    return (await box.getAttribute('data-status'))!;
  }

  async expectInterruptBadge(taskId: string): Promise<void> {
    await expect(this.chip(taskId).locator('.interrupt-badge')).toBeVisible();
  }

  async clickChip(taskId: string): Promise<void> {
    await this.chip(taskId).click();
  }

  async expectSelected(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toHaveClass(/\bselected\b/);
  }

  async expectNoneSelected(): Promise<void> {
    await expect(this.page.locator('.chip[data-chip-id]').first()).toBeVisible();
    await expect(this.page.locator('.chip.selected')).toHaveCount(0);
  }

  async expectChipVisible(taskId: string): Promise<void> {
    await expect(this.chip(taskId)).toBeVisible();
  }

  async chipPositions(): Promise<Map<string, Point>> {
    const positions = await this.page.locator('.chip[data-chip-id]').evaluateAll((chips) =>
      chips.map((chip) => {
        const box = chip.getBoundingClientRect();
        return [(chip as HTMLElement).dataset.chipId!, { x: box.x + window.scrollX, y: box.y + window.scrollY }] as const;
      }),
    );
    return new Map(positions);
  }

  async expectChipPositions(before: Map<string, Point>): Promise<void> {
    await expect.poll(async () => Object.fromEntries(await this.chipPositions())).toEqual(Object.fromEntries(before));
  }

  private taskTabButton(taskId: string): Locator {
    return this.tabStrip.locator('.right-tab', { hasText: taskId });
  }

  async expectTaskTab(taskId: string, emojiAndId?: string): Promise<void> {
    const tab = this.taskTabButton(taskId);
    await expect(tab).toBeVisible();
    await expect(tab).toHaveClass(/\bactive\b/);
    if (emojiAndId) await expect(tab).toHaveText(emojiAndId);
    await expect(this.tabStrip.locator('.right-tab-close')).toBeVisible();
    await expect(this.page.locator('#task-content')).toBeVisible();
  }

  async expectTaskTabOffered(taskId: string): Promise<void> {
    await expect(this.taskTabButton(taskId)).toBeVisible();
  }

  async expectNeedsYouTab(): Promise<void> {
    await expect(this.needsYouTab).toHaveClass(/\bactive\b/);
    await expect(this.page.locator('#needs-you-content')).toBeVisible();
  }

  async clickNeedsYouTab(): Promise<void> {
    await this.needsYouTab.click();
  }

  async clickCloseTab(): Promise<void> {
    await this.tabStrip.locator('.right-tab-close').click();
  }

  async expectSelectionNote(text: string): Promise<void> {
    const note = this.page.locator('#selection-note');
    await expect(note).toBeVisible();
    await expect(note).toContainText(text);
    await expect(note.locator('#clear-selection')).toBeVisible();
  }

  async pressKey(key: string): Promise<void> {
    await this.page.keyboard.press(key);
  }

  private needsYouWaitingItem(taskId: string): Locator {
    return this.page.locator('#needs-you-content .waiting-item', {
      has: this.page.locator('.needs-task-link', { hasText: new RegExp(`${taskId} `) }),
    });
  }

  async expectWaitingRowText(taskId: string, text: string): Promise<void> {
    await expect(this.needsYouWaitingItem(taskId)).toContainText(text);
  }

  async expectWaitingRowWithoutFocusButton(taskId: string): Promise<void> {
    await expect(this.needsYouWaitingItem(taskId)).toHaveCount(1);
    await expect(this.needsYouWaitingItem(taskId).getByRole('button', { name: 'jump to window' })).toHaveCount(0);
  }

  private needsYouTaskItem(taskId: string): Locator {
    return this.page.locator('#needs-you-content .task-item', {
      has: this.page.locator('.needs-task-link', { hasText: new RegExp(`${taskId} `) }),
    });
  }

  async pressNeedsYouMove(taskId: string, move: string): Promise<void> {
    await this.needsYouTaskItem(taskId).getByRole('button', { name: move, exact: true }).click();
  }

  needsYouNoteBox(taskId: string): Locator {
    return this.needsYouTaskItem(taskId).locator('.note-box textarea');
  }

  async sendNeedsYouNote(taskId: string): Promise<void> {
    await this.needsYouTaskItem(taskId).locator('.note-box').getByRole('button', { name: 'send', exact: true }).click();
  }

  async clickTaskTabOf(taskId: string): Promise<void> {
    await this.taskTabButton(taskId).click();
  }

  private needsYouQuestion(taskId: string): Locator {
    return this.page.locator('#needs-you-content .question-item', {
      has: this.page.locator('.needs-task-link', { hasText: new RegExp(`${taskId}$`) }),
    });
  }

  async typeNeedsYouAnswer(taskId: string, text: string): Promise<void> {
    await this.needsYouQuestion(taskId).locator('textarea').fill(text);
  }

  async sendNeedsYouAnswer(taskId: string): Promise<void> {
    await this.needsYouQuestion(taskId).getByRole('button', { name: 'answer', exact: true }).click();
  }

  // redrawAnswerBox runs write and returns when the page has rebuilt the
  // answer box that shows: a check of a box before that rebuild proves
  // nothing.
  async redrawAnswerBox(write: () => Promise<unknown>): Promise<void> {
    const shown = '#needs-you-content:not([hidden]) .question-item textarea, #task-content:not([hidden]) .answer-row textarea';
    const box = (await this.page.locator(shown).first().elementHandle())!;
    await write();
    await expect.poll(() => box.evaluate((el) => el.isConnected)).toBe(false);
  }

  private release: () => void = () => {};

  // tasksReads is how often the page has asked for the list of tasks since
  // the last [DashboardPage.countTasksReadsOf] began.
  tasksReads = 0;

  // countTasksReadsOf counts the page's reads of the list of tasks from now
  // on, in tasksReads. No such read gets an answer until write has run and the
  // page shows lastEvent, so that each event of write reaches a page whose
  // load has not ended.
  async countTasksReadsOf(write: () => Promise<unknown>, lastEvent: string): Promise<void> {
    this.tasksReads = 0;
    const gate = new Promise<void>((resolve) => (this.releaseReads = resolve));
    this.readsHeld = true;
    await this.page.route('**/api/tasks', async (route) => {
      this.tasksReads++;
      await gate;
      await route.continue();
    });
    await write();
    await expect(this.page.locator('#event-bar-latest')).toContainText(lastEvent);
    this.releaseReads();
    this.readsHeld = false;
  }

  // holdNextTasksRead keeps the answer to the page's next read of the tasks
  // from the page until releaseTasksRead. write causes that read. The page
  // reads nothing newer in that time, so the wait before each step, for the
  // page to catch up, is off.
  async holdNextTasksRead(write: () => Promise<unknown>): Promise<void> {
    const gate = new Promise<void>((resolve) => (this.releaseReads = resolve));
    this.readsHeld = true;
    let fetched!: () => void;
    const held = new Promise<void>((resolve) => (fetched = resolve));
    await this.page.route(
      '**/api/tasks',
      async (route) => {
        const response = await route.fetch();
        fetched();
        await gate;
        await route.fulfill({ response });
      },
      { times: 1 },
    );
    await write();
    await held;
  }

  // releaseTasksRead returns when the page has taken in the held read.
  async releaseTasksRead(): Promise<void> {
    const response = this.page.waitForResponse('**/api/tasks');
    this.releaseReads();
    await (await response).finished();
    this.readsHeld = false;
  }

  private releaseReads: () => void = () => {};

  // holdTasksReads keeps every later read of the tasks from the board until
  // the end of the scenario, so the page cannot redraw.
  async holdTasksReads(): Promise<void> {
    const gate = new Promise<void>((resolve) => (this.releaseReads = resolve));
    this.readsHeld = true;
    await this.page.route('**/api/tasks', async (route) => {
      await gate;
      await route.continue();
    });
  }

  // dispose lets the held reads go, however the scenario ended.
  async dispose(): Promise<void> {
    if (!this.readsHeld) return;
    this.releaseReads();
    await this.page.unrouteAll({ behavior: 'ignoreErrors' });
  }

  // pressAnswerOfBoxWith presses the answer button of the box under Needs you
  // that holds text, and returns when the page has the board's response.
  async pressAnswerOfBoxWith(text: string): Promise<void> {
    const box = this.page.locator('#needs-you-content .question-item');
    await expect(box.locator('textarea')).toHaveValue(text);
    const response = this.page.waitForResponse('**/api/tasks/*/answer');
    await box.getByRole('button', { name: 'answer', exact: true }).click();
    await (await response).finished();
  }

  // holdNextAnswer keeps the page's next answer waiting until releaseAnswer:
  // either its request from the board, or the board's response from the page.
  async holdNextAnswer(held: 'request' | 'response'): Promise<void> {
    const gate = new Promise<void>((resolve) => (this.release = resolve));
    await this.page.route(
      '**/api/tasks/*/answer',
      async (route) => {
        if (held === 'request') {
          await gate;
          await route.continue();
          return;
        }
        const response = await route.fetch();
        await gate;
        await route.fulfill({ response });
      },
      { times: 1 },
    );
  }

  async releaseAnswer(): Promise<void> {
    const response = this.page.waitForResponse('**/api/tasks/*/answer');
    this.release();
    await (await response).finished();
  }

  // expectQuestionClosed returns when the page no longer offers to answer the
  // question of the task.
  async expectQuestionClosed(taskId: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId).getByRole('button', { name: 'answer', exact: true })).toHaveCount(0);
  }

  async expectNoNeedsYouQuestion(taskId: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId)).toHaveCount(0);
  }

  async expectAnsweredElsewhereRefusal(words?: string): Promise<void> {
    const refusal = this.answeredElsewhere.locator('.move-error');
    if (words) await expect(refusal).toHaveText(words);
    else await expect(refusal).not.toBeEmpty();
  }

  private get answeredElsewhere(): Locator {
    return this.page.locator('#needs-you-content .answered-item');
  }

  async expectNoneAnsweredElsewhere(): Promise<void> {
    await expect(this.answeredElsewhere).toHaveCount(0);
  }

  async expectAnsweredElsewhere(text: string): Promise<void> {
    await expect(this.answeredElsewhere).toContainText('this question was answered elsewhere; your text was not sent');
    await expect(this.answeredElsewhere.locator('textarea')).toHaveValue(text);
  }

  async expectAnsweredElsewhereFocusedWithoutSend(): Promise<void> {
    await expect(this.answeredElsewhere.locator('textarea')).toBeFocused();
    await expect(this.answeredElsewhere.getByRole('button', { name: 'answer', exact: true })).toHaveCount(0);
  }

  async discardAnsweredElsewhere(text: string): Promise<void> {
    await this.expectAnsweredElsewhere(text);
    await this.answeredElsewhere.getByRole('button', { name: 'discard', exact: true }).click();
  }

  async expectOnlyOpenAnswerBox(taskId: string): Promise<void> {
    await expect(this.answeredElsewhere).toHaveCount(0);
    await expect(this.needsYouQuestion(taskId).locator('textarea')).toHaveCount(1);
  }

  async focusNeedsYouAnswer(taskId: string): Promise<void> {
    await this.needsYouQuestion(taskId).locator('textarea').focus();
  }

  async expectNeedsYouAnswerFocused(taskId: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId).locator('textarea')).toBeFocused();
  }

  async expectNeedsYouAnswerNotFocused(taskId: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId).locator('textarea')).not.toBeFocused();
  }

  async expectNeedsYouQuestion(taskId: string, question: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId)).toContainText(question);
  }

  async expectNeedsYouAnswer(taskId: string, text: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId).locator('textarea')).toHaveValue(text);
  }

  async expectNeedsYouAnswerDisabled(taskId: string): Promise<void> {
    await expect(this.needsYouQuestion(taskId).getByRole('button', { name: 'answer', exact: true })).toBeDisabled();
  }

  async typeInNoteBox(text: string): Promise<void> {
    await this.page.locator('#task-content .task-note textarea').fill(text);
  }

  async clickTaskLinkInNote(taskId: string): Promise<void> {
    await this.markLoad();
    await this.page.locator(`#task-content .task-last-note a.task-link[href="#task=${taskId}"]`).click();
  }

  private doneBox(workflow: string, status = 'done'): Locator {
    return this.statusBox(status, workflow);
  }

  async expectDoneCount(workflow: string, count: number): Promise<void> {
    const box = this.doneBox(workflow);
    await expect(box.locator('summary')).toHaveText(String(count));
    await expect(box.locator('.chip')).toHaveCount(0);
  }

  async openDoneList(workflow: string): Promise<void> {
    const box = this.doneBox(workflow);
    if ((await box.locator('details.collapsed-status').getAttribute('open')) === null) {
      await box.locator('summary').click();
    }
    await expect(box.locator('details.collapsed-status')).toHaveAttribute('open', '');
  }

  async expectDoneListOpen(workflow: string): Promise<void> {
    await expect(this.doneBox(workflow).locator('details.collapsed-status')).toHaveAttribute('open', '');
  }

  async expectDoneEntries(workflow: string, tasks: { id: string; title: string }[]): Promise<void> {
    const entries = this.doneBox(workflow).locator('.done-entry');
    await expect(entries).toHaveCount(tasks.length);
    for (const [index, { id, title }] of tasks.entries()) {
      await expect(entries.nth(index)).toHaveText(new RegExp(`^\\S+ ${id} — ${title}$`));
    }
  }

  async clickDoneEntry(workflow: string, taskId: string): Promise<void> {
    await this.doneBox(workflow).locator(`.done-link[data-done-id="${taskId}"]`).click();
  }

  async expectDoneEntrySelected(workflow: string, taskId: string): Promise<void> {
    await expect(this.doneBox(workflow).locator(`.done-link[data-done-id="${taskId}"]`)).toHaveClass(/\bselected\b/);
  }

  async expectHeaderName(emoji: string, name: string): Promise<void> {
    await expect(this.page.locator('#project-name')).toHaveText(`${emoji} ${name}`);
  }

  async expectTheme(theme: 'dark' | 'light'): Promise<void> {
    await expect(this.page.locator('html')).toHaveAttribute('data-theme', theme);
    const darkness = await this.page.locator('body').evaluate((body) => {
      const [r, g, b] = getComputedStyle(body).backgroundColor.match(/\d+(\.\d+)?/g)!.map(Number);
      return (r + g + b) / 3;
    });
    if (theme === 'dark') expect(darkness).toBeLessThan(128);
    else expect(darkness).toBeGreaterThan(128);
  }

  async preferScheme(scheme: 'dark' | 'light'): Promise<void> {
    await this.page.emulateMedia({ colorScheme: scheme });
  }

  async expectRightColumnBelowGraph(): Promise<void> {
    const graphs = (await this.page.locator('#graphs').boundingBox())!;
    const column = (await this.page.locator('#needs-you').boundingBox())!;
    expect(column.y).toBeGreaterThanOrEqual(graphs.y + graphs.height - 1);
  }

  async expectNoResizeHandle(): Promise<void> {
    await expect(this.page.locator('#needs-you-resize-handle')).toBeHidden();
  }

  private async top(part: Part): Promise<number> {
    return this.page.locator(partSelector[part]).evaluate((el) => el.getBoundingClientRect().top - el.scrollTop);
  }

  private async snapshot(): Promise<void> {
    this.tops = {
      graph: await this.top('graph'),
      column: await this.top('column'),
      header: await this.top('header'),
    };
  }

  async expectGraphScrolls(): Promise<void> {
    const graphs = this.page.locator('#graphs');
    await expect.poll(() => graphs.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
  }

  async expectPageDoesNotScroll(): Promise<void> {
    const overflow = await this.page.evaluate(
      () => document.documentElement.scrollHeight - document.documentElement.clientHeight,
    );
    expect(overflow).toBeLessThanOrEqual(0);
  }

  async expectPageScrolls(): Promise<void> {
    const overflow = await this.page.evaluate(
      () => document.documentElement.scrollHeight - document.documentElement.clientHeight,
    );
    expect(overflow).toBeGreaterThan(0);
  }

  private async scrollWithWheel(target: Locator, pixels: number): Promise<void> {
    await this.snapshot();
    const box = (await target.boundingBox())!;
    await this.page.mouse.move(box.x + box.width / 2, box.y + Math.min(box.height / 2, 200));
    await this.page.mouse.wheel(0, pixels);
    await expect.poll(() => target.evaluate((el) => el.scrollTop)).toBeGreaterThan(0);
  }

  async scrollGraph(pixels: number): Promise<void> {
    await this.expectGraphScrolls();
    await this.scrollWithWheel(this.page.locator('#graphs'), pixels);
  }

  async scrollRightColumn(pixels: number): Promise<void> {
    await expect(this.page.locator('#task-content .task-body-human, #task-content .task-body').first()).toBeVisible();
    await this.expectColumnScrolls();
    await this.scrollWithWheel(this.page.locator(partSelector.column), pixels);
  }

  private async expectColumnScrolls(): Promise<void> {
    const column = this.page.locator(partSelector.column);
    await expect.poll(() => column.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true);
  }

  async expectMoved(part: Part): Promise<void> {
    await expect.poll(() => this.top(part)).toBeLessThan(this.tops![part] - 1);
  }

  async expectStill(part: Part): Promise<void> {
    expect(await this.top(part)).toBeCloseTo(this.tops![part], 0);
  }

  async expectColumnReachesEventBar(): Promise<void> {
    const column = (await this.page.locator('#needs-you').boundingBox())!;
    const bar = (await this.page.locator('#event-bar').boundingBox())!;
    expect(column.y + column.height).toBeCloseTo(bar.y, 0);
  }

  async expectColumnStartsBelowHeader(): Promise<void> {
    const column = (await this.page.locator('#needs-you').boundingBox())!;
    const header = (await this.page.locator('#header').boundingBox())!;
    expect(column.y).toBeCloseTo(header.y + header.height, 0);
  }

  async expectHandleSpansColumn(): Promise<void> {
    const column = (await this.page.locator('#needs-you').boundingBox())!;
    const handle = (await this.page.locator('#needs-you-resize-handle').boundingBox())!;
    expect(handle.height).toBeCloseTo(column.height, 0);
  }

  async dragHandleLeft(pixels: number): Promise<void> {
    const column = this.page.locator('#needs-you');
    this.columnWidth = (await column.boundingBox())!.width;
    const handle = (await this.page.locator('#needs-you-resize-handle').boundingBox())!;
    const x = handle.x + handle.width / 2;
    const y = handle.y + handle.height - 10;
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(x - pixels, y, { steps: 5 });
    await this.page.mouse.up();
  }

  async expectColumnWiderBy(pixels: number): Promise<void> {
    const column = this.page.locator('#needs-you');
    await expect.poll(async () => Math.round((await column.boundingBox())!.width)).toBe(
      Math.round(this.columnWidth! + pixels),
    );
  }

  async expectChipInGraphView(taskId: string): Promise<void> {
    const graphs = this.page.locator('#graphs');
    await expect
      .poll(async () => {
        const pane = (await graphs.boundingBox())!;
        const chip = await this.chip(taskId).boundingBox();
        return chip !== null && chip.y >= pane.y - 1 && chip.y + chip.height <= pane.y + pane.height + 1;
      })
      .toBe(true);
  }

  async expectDependencyLineAtChip(taskId: string): Promise<void> {
    const chip = this.chip(taskId);
    await expect
      .poll(async () => {
        const box = (await chip.boundingBox())!;
        const start = await this.page.evaluate(() => {
          const path = document.querySelector('#dependency-overlay > path')!;
          const svg = document.getElementById('dependency-overlay')!.getBoundingClientRect();
          const [x, y] = path.getAttribute('d')!.slice(1).split(' ')[0].split(',').map(Number);
          return { x: svg.left + x, y: svg.top + y };
        });
        return Math.abs(start.x - (box.x + box.width)) < 3 && Math.abs(start.y - (box.y + box.height / 2)) < 3;
      })
      .toBe(true);
  }
}

type Part = 'graph' | 'column' | 'header';

const partSelector: Record<Part, string> = {
  graph: '#graphs .graph[data-workflow="delivery"], #dependency-graph',
  column: '#needs-you-content:not([hidden]), #task-content:not([hidden])',
  header: '#header',
};
