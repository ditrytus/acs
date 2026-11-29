import { expect, type Locator, type Page } from '@playwright/test';

// TaskTabPage holds every selector of the task tab in the right column.
export class TaskTabPage {
  constructor(private readonly page: Page) {}

  private get tab(): Locator {
    return this.page.locator('#task-content');
  }

  private get body(): Locator {
    return this.tab.locator('.task-body');
  }

  private get humanBody(): Locator {
    return this.tab.locator('.task-body-human');
  }

  private moveButton(name: string): Locator {
    return this.tab.locator('.move-row button.move-btn', { hasText: new RegExp(`^${name}$`) });
  }

  private moveRow(name: string): Locator {
    return this.tab.locator('.move-row', { has: this.page.locator('button.move-btn', { hasText: new RegExp(`^${name}$`) }) });
  }

  private get noteBoxes(): Locator {
    return this.tab.locator('.note-box');
  }

  async expectHeader(emojiAndId: string, title: string): Promise<void> {
    const id = this.tab.locator('.task-head .task-id');
    const heading = this.tab.locator('.task-head .task-title');
    await expect(id).toHaveText(emojiAndId);
    await expect(heading).toHaveText(title);
    expect((await id.boundingBox())!.y).toBeLessThan((await heading.boundingBox())!.y);
  }

  async expectHumanParagraphFirst(heading: string, paragraph: string): Promise<void> {
    await expect(this.humanBody).toContainText(heading);
    await expect(this.humanBody).toContainText(paragraph);
    await expect(this.body).not.toContainText(paragraph);
    const human = (await this.humanBody.boundingBox())!;
    const rest = (await this.body.boundingBox())!;
    expect(human.y + human.height).toBeLessThanOrEqual(rest.y);
    expect(await this.humanBody.evaluate((el) => getComputedStyle(el).backgroundColor)).not.toBe(
      await this.body.evaluate((el) => getComputedStyle(el).backgroundColor),
    );
  }

  async expectRichBody(parts: { heading: string; items: string[]; code: string; bold: string; block: string }): Promise<void> {
    await expect(this.body.getByRole('heading', { name: parts.heading })).toBeVisible();
    await expect(this.body.locator('ul > li')).toHaveText(parts.items);
    await expect(this.body.locator('p code')).toHaveText(parts.code);
    await expect(this.body.locator('strong')).toHaveText(parts.bold);
    await expect(this.body.locator('pre code')).toContainText(parts.block);
  }

  async expectBodyText(text: string): Promise<void> {
    await expect(this.body).toContainText(text);
  }

  async expectNoBoldElement(): Promise<void> {
    await expect(this.body.locator('b, strong')).toHaveCount(0);
  }

  async expectBodyLink(href: string, name?: string): Promise<void> {
    const link = name ? this.body.getByRole('link', { name, exact: true }) : this.body.locator(`a[href="${href}"]`);
    await expect(link).toHaveAttribute('href', href);
    await expect(link).toHaveAttribute('target', '_blank');
  }

  async expectHistoryEntry(text: RegExp): Promise<void> {
    await expect(this.tab.locator('.history-entry').filter({ hasText: text })).not.toHaveCount(0);
  }

  private creationLine(id: string) {
    return this.tab.locator('.history-entry').filter({ hasText: new RegExp(`human created .*${id}(?!\\d)`) });
  }

  async expectHistoryLineNumberedOnce(id: string, sequence: number): Promise<void> {
    await expect(this.creationLine(id)).toHaveText(new RegExp(`^#${sequence} (?!#)`));
  }

  async expectHistoryLineBoldId(id: string): Promise<void> {
    await expect(this.creationLine(id).locator('strong')).toContainText(id);
    await expect(this.creationLine(id)).not.toContainText('*');
  }

  private get spawnLine() {
    return this.tab.locator('.history-entry').filter({ hasText: "spawned developer's session on" });
  }

  async expectSpawnLineNamesSession(name: string): Promise<void> {
    await expect(this.spawnLine).toContainText(`: ${name} on cmux`);
    // The name in the markup as it is in the text: no element splits it.
    expect(await this.spawnLine.innerHTML()).toContain(`: ${name} on cmux`);
  }

  async expectSpawnLineLinks(id: string, word: string): Promise<void> {
    const link = this.spawnLine.locator('a.task-link');
    await expect(link).toHaveCount(1);
    await expect(link).toContainText(id);
    await expect(this.spawnLine).toContainText(new RegExp(` ${word} \\S+ ${id}: acs-`));
  }

  async expectNoteLineLinks(ids: string[]): Promise<void> {
    const line = this.tab.locator('.history-entry').filter({ hasText: 'human noted on' });
    // The first link is the id of the task that the note is on.
    await expect(line.locator('a.task-link')).toHaveText([ids[0], ...ids].map((id) => new RegExp(` ${id}$`)));
  }

  async expectMoveButtons(names: string[]): Promise<void> {
    await expect(this.tab.locator('.move-row:not(.answer-row) .move-btn')).toHaveText(names);
  }

  async expectNoMoveButtons(): Promise<void> {
    await expect(this.tab.locator('.move-row:not(.answer-row)')).toHaveCount(0);
  }

  async expectMoveDisabled(name: string): Promise<void> {
    await expect(this.moveButton(name)).toBeDisabled();
  }

  async expectMoveReason(name: string, text: string): Promise<void> {
    await expect(this.moveRow(name).locator('.move-reason')).toContainText(text);
  }

  async expectTriggeredMove(text: string): Promise<void> {
    await expect(this.tab.locator('.move-triggered')).toHaveText(text);
    await expect(this.moveButton(text.split(':')[0])).toHaveCount(0);
  }

  async clickMove(name: string): Promise<void> {
    await this.moveButton(name).click();
  }

  async openNoteOnMove(name: string, toggle: string): Promise<void> {
    await this.moveRow(name).getByRole('button', { name: toggle, exact: true }).click();
  }

  async typeNoteOnMove(name: string, text: string): Promise<void> {
    await this.noteBoxOfMove(name).fill(text);
  }

  noteBoxOfMove(name: string): Locator {
    return this.moveRow(name).locator('.note-box textarea');
  }

  async expectNoteBoxUnder(name: string): Promise<void> {
    await expect(this.moveRow(name).locator('.note-box')).toBeVisible();
  }

  async expectNoteBoxOpen(): Promise<void> {
    await expect(this.noteBoxes).toHaveCount(1);
  }

  async sendNoteBox(text: string): Promise<void> {
    const box = this.noteBoxes;
    await box.locator('textarea').fill(text);
    await box.getByRole('button', { name: 'send', exact: true }).click();
  }

  // expectMoveError first waits out the move's request, which runs the check
  // and can take long on a busy machine: until it returns, the buttons of the
  // move read "running…".
  async expectMoveError(name: string, text: string): Promise<void> {
    await expect(this.tab.locator('.move-row button', { hasText: 'running…' })).toHaveCount(0, { timeout: 20000 });
    await expect(this.moveRow(name).locator('.move-error')).toContainText(text);
  }

  async clickForce(name: string): Promise<void> {
    await this.moveRow(name).locator('.force-toggle').click();
  }

  async expectForceNames(text: string): Promise<void> {
    await expect(this.tab.locator('.force-confirm')).toContainText(text);
  }

  async expectForceDoesNotName(text: string): Promise<void> {
    await expect(this.tab.locator('.force-confirm')).not.toContainText(text);
  }

  async confirmForce(): Promise<void> {
    await this.tab.locator('.force-confirm-btn').click();
  }

  async expectOpenMoveNote(name: string): Promise<void> {
    await expect(this.noteBoxOfMove(name)).toBeVisible();
  }

  async expectQuestion(text: string): Promise<void> {
    await expect(this.tab.locator('.history-entry').filter({ hasText: text })).not.toHaveCount(0);
    await expect(this.tab.locator('.answer-row textarea')).toBeVisible();
  }

  // expectNoAnswerBox first waits for the tab of the task: it then shows the
  // task, and the absence means something.
  async expectNoAnswerBox(taskId: string): Promise<void> {
    await expect(this.tab.locator('.task-head .task-id')).toContainText(taskId);
    await expect(this.tab.locator('.answer-row')).toHaveCount(0);
  }

  async expectReturnWaits(reason: string): Promise<void> {
    await expect(this.tab.locator('.return-waits')).toContainText(reason);
  }

  async expectAnswerText(text: string): Promise<void> {
    await expect(this.tab.locator('.answer-row textarea')).toHaveValue(text);
  }

  async expectNoAnswerRow(): Promise<void> {
    await expect(this.tab.locator('.answer-row')).toHaveCount(0);
  }

  async pressSendAnswer(): Promise<void> {
    await this.tab.locator('.answer-row').getByRole('button', { name: 'send answer' }).click();
  }

  async sendAnswer(text: string): Promise<void> {
    const row = this.tab.locator('.answer-row');
    await row.locator('textarea').fill(text);
    await row.getByRole('button', { name: 'send answer' }).click();
  }

  private assumption(text: string): Locator {
    return this.tab.locator('.assumption-row').filter({ hasText: text });
  }

  async expectOpenAssumption(text: string): Promise<void> {
    const row = this.assumption(text);
    await expect(row.getByRole('button', { name: 'acknowledge', exact: true })).toBeVisible();
    await expect(row.getByRole('button', { name: 'reject', exact: true })).toBeVisible();
  }

  async expectNoOpenAssumption(): Promise<void> {
    await expect(this.tab.locator('.assumption-row')).toHaveCount(0);
  }

  // expectNoNeedsYouAssumption first waits for the task's own item under
  // Needs you: the page has then loaded, and the absence means something.
  async expectNoNeedsYouAssumption(taskId: string): Promise<void> {
    const named = new RegExp(`${taskId}(?!\\d)`);
    await expect(this.page.locator('#needs-you-content .needs-item', { hasText: named }).first()).toBeAttached();
    await expect(this.page.locator('#needs-you-content .assumption-group', { hasText: named })).toHaveCount(0);
  }

  async expectWithdrawnAssumption(text: string, reason: string): Promise<void> {
    const row = this.tab.locator('.withdrawn-assumption-row').filter({ hasText: text });
    await expect(row).toContainText(reason);
    await expect(row.getByRole('button')).toHaveCount(0);
    await expect(this.assumption(text)).toHaveCount(0);
  }

  async acknowledge(): Promise<void> {
    await this.tab.getByRole('button', { name: 'acknowledge', exact: true }).click();
  }

  async reject(): Promise<void> {
    await this.tab.getByRole('button', { name: 'reject', exact: true }).click();
  }

  async setPriority(value: number): Promise<void> {
    const box = this.tab.locator('.task-priority');
    await box.locator('input').fill(String(value));
    await box.getByRole('button', { name: 'set', exact: true }).click();
  }

  async clearPriority(): Promise<void> {
    await this.tab.locator('.task-priority').getByRole('button', { name: 'clear', exact: true }).click();
  }

  async postNote(text: string): Promise<void> {
    const box = this.tab.locator('.task-note');
    await box.locator('textarea').fill(text);
    await box.getByRole('button', { name: 'add note' }).click();
  }

  async expectHistoryCodeBlock(code: string): Promise<void> {
    const block = this.tab.locator('.history-entry pre').filter({ hasText: code });
    await expect(block).toHaveCount(1);
    await expect(block.locator('.copy-btn')).toBeVisible();
  }

  async expectNoteText(text: string): Promise<void> {
    await expect(this.tab.locator('.task-note textarea')).toHaveValue(text);
  }

  async expectAnsweredElsewhere(text: string): Promise<void> {
    const box = this.tab.locator('.answered-item');
    await expect(box).toContainText('this question was answered elsewhere; your text was not sent');
    await expect(box.locator('textarea')).toHaveValue(text);
    await expect(box.getByRole('button', { name: 'send answer' })).toHaveCount(0);
  }

  async typeAnswer(text: string): Promise<void> {
    await this.tab.locator('.answer-row textarea').fill(text);
  }

  async expectNoteBoxHolds(text: string): Promise<void> {
    const box = this.tab.locator('.task-note textarea');
    await this.expectNoteText(text);
    await expect(box).toBeFocused();
    expect(await box.evaluate((el: HTMLTextAreaElement) => [el.selectionStart, el.selectionEnd])).toEqual([text.length, text.length]);
  }

  private get sessionLines(): Locator {
    return this.tab.locator('.task-sessions > .session-row, .task-sessions > .session-group > summary');
  }

  async expectSessionLines(lines: string[]): Promise<void> {
    await expect(this.sessionLines).toHaveText(lines.map((line) => new RegExp(`^${line.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( [·—] .*)?$`)));
  }

  async openSessionGroup(line: string): Promise<void> {
    await this.tab.locator('.session-group > summary', { hasText: line }).click();
  }

  // expectGroupRows checks the rows that an open group shows: one for each
  // of sessionIds, in this order, each starting with text and carrying a
  // message.
  async expectGroupRows(sessionIds: string[], text: string): Promise<void> {
    const rows = this.tab.locator('.session-group[open] .session-row');
    await expect(rows).toHaveCount(sessionIds.length);
    for (let i = 0; i < sessionIds.length; i++) {
      await expect(rows.nth(i)).toHaveAttribute('data-session-id', sessionIds[i]);
      await expect(rows.nth(i)).toHaveText(new RegExp(`^${text} — .+`));
    }
  }

  private linkRow(kind: string): Locator {
    return this.tab.locator('.task-links .task-link-row', { has: this.page.locator('a', { hasText: new RegExp(`^${kind}: `) }) });
  }

  async pressOpen(kind: string): Promise<void> {
    await this.linkRow(kind).getByRole('button', { name: 'open', exact: true }).click();
  }

  async expectLinkRefusal(kind: string, text: string): Promise<void> {
    await expect(this.linkRow(kind).locator('.move-error')).toContainText(text);
  }
}
