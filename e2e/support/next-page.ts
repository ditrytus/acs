import { expect, type Locator, type Page, type Response } from '@playwright/test';
import { holdRoute } from './hold.ts';
import { LivePage } from './live-page.ts';
import { scrollbarWidth } from './scrollbars.ts';

// A mutation of the list, by the id of the row and the name of the cell it is
// in; "" is outside every row or cell.
type Redrawn = { rows: string[]; cells: string[] };

// The page draws itself every second. This wait holds one such draw. A draw that
// changes nothing leaves no fact on the page to wait for.
const ONE_TICK_MS = 1_200;

declare global {
  interface Window {
    before?: { rows: [Element, string | null][]; redrawn: Redrawn };
    flashes?: { task: string; cell: string }[];
    timersSet?: number;
    // badgeCalls holds each call of the page for the badge of its app: the
    // count that it set, or null for a clear.
    badgeCalls?: (number | null)[];
    // framesHeard counts the events of the board that the page's stream gave.
    framesHeard?: number;
    // signsHeard counts the signs of life that the page's stream gave.
    signsHeard?: number;
  }
}

// folderAction says how the page opens a working folder for the action that a
// scenario names, and the words that the page shows for it: "Open in Finder"
// reads "Open folder" on a system that is not macOS.
export function folderAction(label: string): { way: string; shown: string } {
  if (label === 'Open in terminal') return { way: 'terminal', shown: label };
  if (label === 'Open in Finder') return { way: 'files', shown: process.platform === 'darwin' ? label : 'Open folder' };
  throw new Error(`no action to open a folder is called ${label}`);
}

// recordRedrawnButAges records, from now on, each change under target that is
// not a change of an age. [redrawnButAges] reads the record.
export async function recordRedrawnButAges(target: Locator): Promise<void> {
  await target.evaluate((element) => {
    const redrawn: string[] = [];
    Object.assign(element, { redrawn });
    new MutationObserver((records) => {
      for (const r of records) {
        const changed = r.target instanceof Element ? r.target : r.target.parentElement;
        if (!changed?.closest('.age')) redrawn.push(`${r.type} in ${changed?.outerHTML}`);
      }
    }).observe(element, { subtree: true, childList: true, attributes: true, characterData: true });
  });
}

export const redrawnButAges = (target: Locator): Promise<string[]> =>
  target.evaluate((element) => (element as unknown as { redrawn: string[] }).redrawn);

// expectInARow checks that parts stand from left to right, none over the next.
async function expectInARow(parts: Locator[]): Promise<void> {
  const boxes = await Promise.all(parts.map(async (part) => (await part.boundingBox())!));
  for (let i = 1; i < boxes.length; i++) expect(boxes[i - 1].x + boxes[i - 1].width).toBeLessThanOrEqual(boxes[i].x);
}

// isCut says if the text of element is wider than its box.
function isCut(element: Locator): Promise<boolean> {
  return element.evaluate((e) => e.scrollWidth > e.clientWidth);
}

// Icon is the answer of the server for an icon.
export interface Icon {
  type: string;
  body: Buffer;
}

// expectCheckLineFits checks that the line under a text field names a check
// and is no wider than its place.
export async function expectCheckLineFits(line: Locator): Promise<void> {
  await expect(line).toContainText('a check runs (checks/verify');
  expect(await line.evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
}

// NextPage holds every selector of the new dashboard; a step never names one.
export class NextPage extends LivePage {
  private placeAtNote?: { x: number; y: number; width: number; height: number };
  // answers holds the answer to each read of the tasks that the page started
  // since noteRows, and drawnAtNote the sequence it had drawn then.
  private answers: Promise<Response>[] = [];
  private drawnAtNote = 0;
  private ageAtNote = '';
  private focusAsked: unknown[] = [];
  private notesSent = 0;
  private release: () => void = () => {};
  private pointer?: { x: number; y: number; task: string };
  private popup?: Page;
  private listWidth?: number;
  private watching = false;
  private badgeMissing = false;
  private errors: string[] = [];
  // asked has the path of each request of the page since countReads.
  private asked?: string[];
  // held maps each path whose reads a step holds to the function that releases
  // them.
  private held = new Map<string, () => Promise<void>>();

  async open(url: string): Promise<void> {
    await this.watchPage();
    await this.goTo(new URL('next/', url));
  }

  // openAddress loads the address path of the dashboard at url, as a bookmark
  // does.
  async openAddress(url: string, path: string): Promise<void> {
    await this.watchPage();
    await this.goTo(new URL(path, url));
  }

  async expectAtPage(): Promise<void> {
    await expect.poll(() => new URL(this.page.url()).pathname).toBe('/next/');
  }

  async request(url: string): Promise<{ status: number }> {
    const answer = await this.page.request.get(url);
    return { status: answer.status() };
  }

  // removeBadgeCalls makes the browser one that has no call for a badge.
  async removeBadgeCalls(): Promise<void> {
    await this.page.addInitScript(() => {
      for (const call of ['setAppBadge', 'clearAppBadge']) delete (Navigator.prototype as never)[call];
    });
    this.badgeMissing = true;
  }

  // watchPage records the errors of the page and, in a browser that has them,
  // its calls for the badge: the browser of the suite is no installed app.
  private async watchPage(): Promise<void> {
    if (this.watching) return;
    this.watching = true;
    this.page.on('pageerror', (err) => this.errors.push(err.message));
    this.page.on('console', (message) => {
      if (message.type() === 'error') this.errors.push(message.text());
    });
    this.page.on('request', (request) => this.asked?.push(new URL(request.url()).pathname));
    await this.page.addInitScript(() => {
      window.framesHeard = 0;
      window.signsHeard = 0;
      window.EventSource = class extends EventSource {
        constructor(url: string | URL) {
          super(url);
          this.addEventListener('message', () => window.framesHeard!++);
          this.addEventListener('alive', () => window.signsHeard!++);
        }
      };
    });
    if (this.badgeMissing) return;
    await this.page.addInitScript(() => {
      window.badgeCalls = [];
      Navigator.prototype.setAppBadge = async (count?: number) => void window.badgeCalls!.push(count ?? NaN);
      Navigator.prototype.clearAppBadge = async () => void window.badgeCalls!.push(null);
    });
  }

  private badgeCalls(): Promise<(number | null)[] | undefined> {
    return this.page.evaluate(() => window.badgeCalls);
  }

  async expectBadge(count: number): Promise<void> {
    await expect.poll(() => this.badgeCalls()).toEqual([count]);
  }

  // expectBadgeCleared checks that the page set the badge to 1 and then cleared
  // it.
  async expectBadgeCleared(): Promise<void> {
    await expect.poll(() => this.badgeCalls()).toEqual([1, null]);
  }

  // expectBadgeStill checks the badge after the page drew itself once more.
  async expectBadgeStill(count: number): Promise<void> {
    await this.waitForBoard();
    await this.page.waitForTimeout(ONE_TICK_MS);
    expect(await this.badgeCalls()).toEqual([count]);
  }

  async expectTitleStart(start: string): Promise<void> {
    await expect.poll(async () => (await this.page.title()).slice(0, start.length)).toBe(start);
  }

  async expectTitle(title: string): Promise<void> {
    await expect(this.page).toHaveTitle(title);
  }

  // expectProjectBeforeRoles checks the name and the emoji of the project,
  // and that they stand in this order between the button of the left column
  // and the roles.
  async expectProjectBeforeRoles(emoji: string, name: string): Promise<void> {
    await expect(this.projectEmoji).toHaveText(emoji);
    await expect(this.projectName).toHaveText(name);
    await expectInARow([this.leftToggle, this.projectEmoji, this.projectName, this.roles]);
  }

  // expectProjectNameAlone checks that an absent emoji leaves no space: the
  // name is as far from the button as the other items of the header are from
  // each other.
  async expectProjectNameAlone(name: string): Promise<void> {
    await expect(this.projectName).toHaveText(name);
    await expect(this.projectEmoji).toBeHidden();
    const button = (await this.leftToggle.boundingBox())!;
    const named = (await this.projectName.boundingBox())!;
    const gap = await this.leftToggle.evaluate((element) => parseFloat(getComputedStyle(element.parentElement!).columnGap));
    expect(named.x - (button.x + button.width)).toBeCloseTo(gap, 0);
  }

  // expectLongNameCut checks that the header keeps its one line with nothing
  // over anything else, that the name is cut while each shown role is whole,
  // and that the cut name has its full text as a tooltip.
  async expectLongNameCut(name: string): Promise<void> {
    await expect(this.projectName).toHaveText(name);
    await expect(this.projectName).toHaveAttribute('title', name);
    await this.expectHeaderFits();
    await expect(this.roles.locator('.more')).toBeVisible();
    await expectInARow([this.leftToggle, this.project, this.roles, this.headerState]);
    expect(await isCut(this.projectName)).toBe(true);
    for (const role of await this.roles.locator('[data-role] .nm').filter({ visible: true }).all()) {
      expect(await isCut(role), await role.innerText()).toBe(false);
    }
  }

  async expectProjectNameWhole(name: string): Promise<void> {
    await expect(this.projectName).toHaveText(name);
    await this.expectHeaderFits();
    expect(await isCut(this.projectName)).toBe(false);
  }

  // expectProjectEmojiWholeOrAbsent checks that the box of the project does
  // not slice its emoji.
  async expectProjectEmojiWholeOrAbsent(): Promise<void> {
    await this.waitForBoard();
    if (!(await this.projectEmoji.isVisible())) return;
    await expect(this.projectEmoji).toBeInViewport({ ratio: 1 });
  }

  // expectProjectNameWholeOrAbsent checks that a name that is cut keeps room
  // for a letter and its ellipsis.
  async expectProjectNameWholeOrAbsent(): Promise<void> {
    await this.waitForBoard();
    if (!(await this.projectName.isVisible())) return;
    const { cut, room } = await this.projectName.evaluate((e) => ({
      cut: e.scrollWidth > e.clientWidth,
      room: e.clientWidth / parseFloat(getComputedStyle(e).fontSize),
    }));
    if (cut) expect(room).toBeGreaterThanOrEqual(2);
  }

  // expectTitleNames checks the end of the title, which can start with the
  // count of what needs the human.
  async expectTitleNames(name: string): Promise<void> {
    await expect(this.page).toHaveTitle(new RegExp(`${name} dashboard$`));
  }

  private get leftToggle(): Locator {
    return this.page.locator('#lefttog');
  }

  private get project(): Locator {
    return this.page.locator('#project');
  }

  private get projectName(): Locator {
    return this.project.locator('.nm');
  }

  private get projectEmoji(): Locator {
    return this.project.locator('.emo');
  }

  // expectNoError gives an error of the page one draw to arrive.
  async expectNoError(): Promise<void> {
    await this.page.waitForTimeout(ONE_TICK_MS);
    expect(this.errors).toEqual([]);
  }

  async expectInstallable(): Promise<void> {
    const href = await this.page.locator('link[rel="manifest"]').getAttribute('href');
    const manifest = await (await this.page.request.get(new URL(href!, this.page.url()).toString())).json();
    expect(manifest.name).toBeTruthy();
    expect(manifest.start_url).toMatch(/^\/next\//);
    expect(manifest.display).toBe('standalone');
    expect(manifest.icons.length).toBeGreaterThan(0);
    // Chrome's own list of what stops it from offering "Install".
    const session = await this.page.context().newCDPSession(this.page);
    const { installabilityErrors } = await session.send('Page.getInstallabilityErrors');
    expect(installabilityErrors.map((e) => e.errorId).filter((id) => id !== 'in-incognito')).toEqual([]);
  }

  // pageIcon reads the picture that the icon link of the page names.
  async pageIcon(): Promise<Icon> {
    const href = await this.page.locator('link[rel="icon"]').getAttribute('href');
    return this.icon(new URL(href!, this.page.url()));
  }

  // manifestIcons reads each picture that the manifest at the dashboard at url
  // names.
  async manifestIcons(url: string): Promise<Icon[]> {
    const manifest = new URL('/next/manifest.webmanifest', url);
    const { icons } = await (await this.page.request.get(manifest.toString())).json();
    return Promise.all(icons.map((icon: { src: string }) => this.icon(new URL(icon.src, manifest))));
  }

  async icon(address: URL): Promise<Icon> {
    const answer = await this.page.request.get(address.toString());
    expect(answer.status()).toBe(200);
    return { type: answer.headers()['content-type'], body: await answer.body() };
  }

  // expectDrawable checks that the browser makes a picture of the icon.
  async expectDrawable({ type, body }: Icon): Promise<void> {
    const width = await this.page.evaluate(async (source) => {
      const image = new Image();
      image.src = source;
      await image.decode();
      return image.naturalWidth;
    }, `data:${type};base64,${body.toString('base64')}`);
    expect(width).toBeGreaterThan(0);
  }

  get list(): Locator {
    return this.page.locator('[data-region="list"]');
  }

  async emojiOf(taskId: string): Promise<string> {
    return (await this.row(taskId).locator('.emo').innerText()).trim();
  }

  row(taskId: string): Locator {
    return this.list.locator(`[data-task="${taskId}"]`);
  }

  private get shownCount(): Locator {
    return this.page.locator('#count');
  }

  get column(): Locator {
    return this.page.locator('[data-region="views"]');
  }

  private block(name: string): Locator {
    return this.column.locator(`[data-facet="${name.toLowerCase()}"]`);
  }

  private value(block: string, value: string): Locator {
    return this.block(block).locator(`[data-value="${value}"]`);
  }

  // blockNamed is the block of the column whose header reads name.
  private blockNamed(name: string): Locator {
    // The header holds the caret, the name and, on a folded block with a
    // filter, "filtered".
    const header = new RegExp(`^[▶▼]${name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}(filtered)?$`);
    return this.column.locator('section[data-facet]').filter({ has: this.page.locator('button.fname', { hasText: header }) });
  }

  // expectValues checks that the block lists these values and no other, in any
  // order.
  async expectValues(block: string, values: string[]): Promise<void> {
    const listed = this.blockNamed(block).locator('[data-value]');
    await expect
      .poll(async () => (await listed.evaluateAll((all) => all.map((v) => v.getAttribute('data-value')!))).sort())
      .toEqual([...values].sort());
  }

  // expectNoBlock checks the column after it drew the tasks of the board.
  async expectNoBlock(name: string): Promise<void> {
    await this.waitForBoard();
    await expect(this.blockNamed('Status').locator('[data-value]').first()).toBeVisible();
    await expect(this.blockNamed(name)).toHaveCount(0);
  }

  // keepView makes the browser hold the saved view before the page runs. The
  // view is not open.
  async keepView(view: { id: string; name: string; filters: Record<string, string[]> }): Promise<void> {
    await this.page.addInitScript((kept) => {
      localStorage.setItem('acs.next.views', JSON.stringify({ views: [kept] }));
    }, view);
  }

  async refuseStorage(): Promise<void> {
    await this.page.addInitScript(() => {
      Object.defineProperty(window, 'localStorage', {
        get() {
          throw new DOMException('refused', 'SecurityError');
        },
      });
    });
  }

  // openBlock opens a block that is folded.
  async openBlock(block: string): Promise<void> {
    const name = this.block(block).getByRole('button', { expanded: false });
    await name.click();
    await expect(this.block(block).getByRole('checkbox').first()).toBeVisible();
  }

  async untick(block: string, value: string): Promise<void> {
    const tick = this.value(block, value).getByRole('checkbox');
    await tick.click();
    await expect(tick).not.toBeChecked();
  }

  async tick(block: string, value: string): Promise<void> {
    const tick = this.value(block, value).getByRole('checkbox');
    await tick.click();
    await expect(tick).toBeChecked();
  }

  async chooseOnly(block: string, value: string): Promise<void> {
    await this.value(block, value).hover();
    await this.value(block, value).getByRole('button', { name: 'only' }).click();
  }

  async chooseOnlyByKeyboard(block: string, value: string): Promise<void> {
    await this.value(block, value).getByRole('checkbox').focus();
    await this.page.keyboard.press('Tab');
    await expect(this.value(block, value).getByRole('button', { name: 'only' })).toBeFocused();
    await this.page.keyboard.press('Enter');
  }

  async chooseAll(block: string): Promise<void> {
    await this.block(block).getByRole('button', { name: 'all', exact: true }).click();
  }

  private header(block: string): Locator {
    return this.block(block).locator('button.fname');
  }

  async clickHeader(block: string): Promise<void> {
    await this.header(block).click();
  }

  private findBox(block: string): Locator {
    return this.block(block).getByRole('textbox', { name: `Find an option of ${block}` });
  }

  async expectFindBox(block: string, present: boolean): Promise<void> {
    await expect(this.block(block).getByRole('checkbox').first()).toBeVisible();
    if (present) await expect(this.findBox(block)).toBeVisible();
    else await expect(this.block(block).getByRole('textbox')).toHaveCount(0);
  }

  async focusFind(block: string): Promise<void> {
    await this.findBox(block).focus();
    await expect(this.findBox(block)).toBeFocused();
  }

  async typeInFind(block: string, text: string): Promise<void> {
    await this.findBox(block).pressSequentially(text);
    await expect(this.findBox(block)).toHaveValue(text);
  }

  // endCompositionWithEscape sends the Escape that a browser sends while it
  // composes input, which Playwright cannot type.
  async endCompositionWithEscape(block: string): Promise<void> {
    await this.findBox(block).dispatchEvent('keydown', { key: 'Escape', isComposing: true, bubbles: true });
  }

  async expectFindText(block: string, text: string): Promise<void> {
    await expect(this.findBox(block)).toHaveValue(text);
  }

  async expectNoteBoxOpen(): Promise<void> {
    await expect(this.box).toHaveCount(1);
  }

  async clearFind(block: string): Promise<void> {
    await this.block(block).getByRole('button', { name: 'Clear the text' }).click();
  }

  async expectFindEmpty(block: string): Promise<void> {
    await expect(this.findBox(block)).toHaveValue('');
    await expect(this.block(block).locator('mark')).toHaveCount(0);
  }

  async expectFindFocused(block: string): Promise<void> {
    await expect(this.findBox(block)).toBeFocused();
  }

  // expectNarrowed checks that the block lists these values and no other, each
  // with text marked.
  async expectNarrowed(block: string, values: string[], text: string): Promise<void> {
    await this.expectValues(block, values);
    await expect(this.block(block).locator('[data-value] mark')).toHaveText(values.map(() => text));
  }

  // expectAlsoTicked checks the values under the rule "also ticked", which the
  // block has only when there are some.
  async expectAlsoTicked(block: string, values: string[]): Promise<void> {
    const rule = this.block(block).getByText('also ticked', { exact: true });
    await expect(rule).toHaveCount(values.length ? 1 : 0);
    const under = this.block(block).locator('.fkept ~ [data-value]');
    await expect(under).toHaveCount(values.length);
    for (const [at, value] of values.entries()) await expect(under.nth(at)).toHaveAttribute('data-value', value);
  }

  async expectNoOption(block: string, text: string): Promise<void> {
    await expect(this.block(block).getByText(`no option has “${text}”`, { exact: true })).toBeVisible();
    await expect(this.block(block).locator('[data-value]')).toHaveCount(0);
  }

  // expectNoOptionEllipsis checks that the line is wider than its box and that
  // the browser can draw the ellipsis, which it does not for the text of a
  // flex box.
  async expectNoOptionEllipsis(block: string): Promise<void> {
    const line = this.block(block).getByText(/^no option has/);
    await expect(line).toHaveCSS('text-overflow', 'ellipsis');
    await expect(line).toHaveCSS('display', 'block');
    expect(await line.evaluate((element) => element.scrollWidth - element.clientWidth)).toBeGreaterThan(0);
  }

  async foldAndOpen(block: string): Promise<void> {
    await this.clickHeader(block);
    await expect(this.block(block).getByRole('checkbox')).toHaveCount(0);
    await this.openBlock(block);
  }

  private get boxOverBlocks(): Locator {
    return this.column.getByRole('textbox', { name: 'Find a filter block or an option' });
  }

  private get blocks(): Locator {
    return this.column.locator('section[data-facet]');
  }

  // valuesOf returns the values that the block lists now, in their order.
  async valuesOf(block: string): Promise<string[]> {
    const listed = this.block(block).locator('[data-value]');
    await expect(listed.first()).toBeVisible();
    return listed.evaluateAll((all) => all.map((v) => v.getAttribute('data-value')!));
  }

  async foldBlock(block: string): Promise<void> {
    await this.clickHeader(block);
    await this.expectBlockFolded(block);
  }

  async expectBlockFolded(block: string): Promise<void> {
    await expect(this.block(block).getByRole('button', { expanded: false })).toBeVisible();
    await expect(this.block(block).getByRole('checkbox')).toHaveCount(0);
  }

  async typeOverBlocks(text: string): Promise<void> {
    await this.boxOverBlocks.pressSequentially(text);
    await expect(this.boxOverBlocks).toHaveValue(text);
  }

  async clearOverBlocks(): Promise<void> {
    await this.column.getByRole('button', { name: 'Clear the text' }).click();
    await expect(this.boxOverBlocks).toHaveValue('');
  }

  async expectOverBlocksEmpty(): Promise<void> {
    await expect(this.boxOverBlocks).toHaveValue('');
    await expect(this.column.locator('mark')).toHaveCount(0);
  }

  async expectOverBlocksFocused(): Promise<void> {
    await expect(this.boxOverBlocks).toBeFocused();
  }

  async pressFindKey(): Promise<void> {
    await this.page.keyboard.press('\\');
  }

  // focusedStop names the line of the filter column that has the focus, such as
  // "box:over", "name:status", "tick:status:new" or "more:status", and is ""
  // when no line of the column has it.
  async focusedStop(): Promise<string> {
    return this.page.evaluate(() => {
      const el = document.activeElement;
      const facet = el?.closest('[data-facet]')?.getAttribute('data-facet');
      if (el?.matches('.find-over input')) return 'box:over';
      if (el?.matches('.find input')) return `box:${facet}`;
      if (el?.matches('.fname')) return `name:${facet}`;
      if (el?.matches('.tick')) return `tick:${facet}:${el.closest('[data-value]')!.getAttribute('data-value')}`;
      if (el?.matches('.fmore')) return `more:${facet}`;
      return '';
    });
  }

  async focusOption(block: string, value: string): Promise<void> {
    const tick = this.value(block, value).getByRole('checkbox');
    await tick.focus();
    await expect(tick).toBeFocused();
  }

  async focusAll(block: string): Promise<void> {
    const all = this.block(block).getByRole('button', { name: 'all', exact: true });
    await all.focus();
    await expect(all).toBeFocused();
  }

  async focusOverBlocks(): Promise<void> {
    await this.boxOverBlocks.focus();
    await this.expectOverBlocksFocused();
  }

  async focusName(block: string): Promise<void> {
    await this.header(block).focus();
    await expect(this.header(block)).toBeFocused();
  }

  private firstTick(block: string): Locator {
    return this.block(block).getByRole('checkbox').first();
  }

  async focusFirstOption(block: string): Promise<void> {
    await this.firstTick(block).focus();
    await expect(this.firstTick(block)).toBeFocused();
  }

  async expectFirstOptionUntickedAndFocused(block: string): Promise<void> {
    await expect(this.firstTick(block)).not.toBeChecked();
    await expect(this.firstTick(block)).toBeFocused();
  }

  // walkDown presses the down arrow until the focus no longer moves. It returns
  // each line that got the focus, and whether the whole line was in view.
  async walkDown(): Promise<{ stop: string; inView: boolean }[]> {
    const walked: { stop: string; inView: boolean }[] = [];
    for (let last = await this.focusedStop(); walked.length < 200; ) {
      await this.page.keyboard.press('ArrowDown');
      const stop = await this.focusedStop();
      if (stop === last) break;
      last = stop;
      const inView = await this.page.evaluate(() => {
        const line = document.activeElement!.getBoundingClientRect();
        const column = document.activeElement!.closest('[data-region]')!.getBoundingClientRect();
        // A browser scrolls by whole pixels, and a line can start between two.
        return line.top >= column.top - 1 && line.bottom <= column.bottom + 1;
      });
      walked.push({ stop, inView });
    }
    return walked;
  }

  // noteArrows records, for each arrow key pressed from now on, whether the page
  // cancelled the browser's own action for it.
  async noteArrows(): Promise<void> {
    await this.page.evaluate(() => {
      const taken: boolean[] = ((window as unknown as { taken: boolean[] }).taken = []);
      window.addEventListener('keydown', (e) => e.key.startsWith('Arrow') && taken.push(e.defaultPrevented));
    });
  }

  async expectArrowLeftToBrowser(): Promise<void> {
    await expect.poll(() => this.page.evaluate(() => (window as unknown as { taken: boolean[] }).taken)).toEqual([false]);
  }

  async expectNoFocusInColumn(): Promise<void> {
    await expect.poll(() => this.column.evaluate((c) => c.contains(document.activeElement))).toBe(false);
  }

  async expectOnlyBlock(block: string): Promise<void> {
    await expect(this.blocks).toHaveCount(1);
    await expect(this.block(block)).toBeVisible();
  }

  async expectMarkedName(block: string, text: string): Promise<void> {
    await expect(this.header(block).locator('mark')).toHaveText(text);
  }

  // expectOpenWith checks that the block is open and lists these values and no
  // other.
  async expectOpenWith(block: string, values: string[]): Promise<void> {
    await expect(this.header(block)).toHaveAttribute('aria-expanded', 'true');
    await this.expectValues(block, values);
  }

  async expectMarkedValue(block: string, value: string, text: string): Promise<void> {
    await expect(this.value(block, value).locator('mark')).toHaveText(text);
  }

  private moreLine(block: string): Locator {
    return this.block(block).getByRole('button', { name: new RegExp(`more in ${block}$`) });
  }

  async expectMore(block: string, count: number): Promise<void> {
    await expect(this.moreLine(block)).toHaveText(`${count} more in ${block}`);
  }

  async showWhole(block: string): Promise<void> {
    await this.moreLine(block).click();
    await expect(this.moreLine(block)).toHaveCount(0);
  }

  async expectNothingFound(text: string): Promise<void> {
    await expect(this.column.getByText(`no block and no option has “${text}”`, { exact: true })).toBeVisible();
    await expect(this.blocks).toHaveCount(0);
  }

  async expectCount(block: string, value: string, count: number): Promise<void> {
    await expect(this.value(block, value).locator('.n')).toHaveText(String(count));
  }

  // expectNeedsLine checks that the block "Needs you" has the saved-state line,
  // with text in it.
  async expectNeedsLine(text: string): Promise<void> {
    await expect(this.column.locator('[data-facet="needs"] [data-line="saved-state"]')).toContainText(text);
  }

  async expectNoNeedsLine(): Promise<void> {
    await this.waitForBoard();
    await expect(this.column.locator('[data-facet="needs"] [data-line]')).toHaveCount(0);
  }

  async expectTicked(block: string, value: string, ticked: boolean): Promise<void> {
    await expect(this.value(block, value).getByRole('checkbox')).toBeChecked({ checked: ticked });
  }

  async expectAllTicked(block: string): Promise<void> {
    const ticks = this.block(block).getByRole('checkbox');
    await expect(ticks.first()).toBeVisible();
    for (const tick of await ticks.all()) await expect(tick).toBeChecked();
  }

  // expectShownCount checks the rows on the screen and the count at the top of
  // the list.
  async expectShownCount(count: number): Promise<void> {
    await expect(this.list.locator('[data-task]:visible')).toHaveCount(count);
    await expect(this.shownCount).toHaveText(`${count} ${count === 1 ? 'task' : 'tasks'}`);
  }

  async expectShownOnly(shown: string[], hidden: string[]): Promise<void> {
    for (const id of shown) await expect(this.row(id)).toBeVisible();
    for (const id of hidden) await expect(this.row(id)).toBeHidden();
    await expect(this.list.locator('[data-task]:visible')).toHaveCount(shown.length);
  }

  async expectSameRow(taskId: string): Promise<void> {
    const same = await this.row(taskId).evaluate(
      (row, id) => (window.before?.rows ?? []).some(([before, beforeId]) => beforeId === id && before === row),
      taskId,
    );
    expect(same).toBe(true);
  }

  async reload(): Promise<void> {
    await this.page.reload();
    await this.expectLive();
  }

  async pressColumnKey(): Promise<void> {
    this.listWidth ??= (await this.list.boundingBox())!.width;
    await this.page.keyboard.press('[');
  }

  private chosenColumn = 0;
  private columnBefore = 0;
  private listBefore = 0;

  private get columnEdge(): Locator {
    return this.page.locator('.l-resize');
  }

  private async columnWidth(): Promise<number> {
    return Math.round((await this.column.boundingBox())!.width);
  }

  // dragColumnEdge drags the edge of the left column from its middle. The
  // function to gets the x of the start and returns the x where the drag ends.
  private async dragColumnEdge(to: (from: number) => number): Promise<void> {
    const edge = (await this.columnEdge.boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, edge.y + edge.height / 2];
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(to(x), y, { steps: 4 });
    await this.page.mouse.up();
  }

  async dragColumnWider(): Promise<void> {
    this.columnBefore = await this.columnWidth();
    this.listBefore = (await this.list.boundingBox())!.width;
    await this.dragColumnEdge((x) => x + 80);
    this.chosenColumn = await this.columnWidth();
  }

  async expectColumnWiderListNarrower(): Promise<void> {
    expect(await this.columnWidth()).toBe(this.columnBefore + 80);
    expect((await this.list.boundingBox())!.width).toBeLessThan(this.listBefore);
  }

  // holdColumnEdgeMoved presses on the edge of the left column and moves it, and
  // keeps the button down.
  async holdColumnEdgeMoved(): Promise<void> {
    const edge = (await this.columnEdge.boundingBox())!;
    const [x, y] = [edge.x + edge.width / 2, edge.y + edge.height / 2];
    await this.page.mouse.move(x, y);
    await this.page.mouse.down();
    await this.page.mouse.move(x + 60, y, { steps: 4 });
  }

  private async edgeLit(handle: Locator): Promise<boolean> {
    const colour = await handle.evaluate((el) => getComputedStyle(el, '::after').backgroundColor);
    return colour !== 'rgba(0, 0, 0, 0)' && colour !== 'transparent';
  }

  async expectColumnEdgeLit(lit: boolean): Promise<void> {
    await expect.poll(() => this.edgeLit(this.columnEdge)).toBe(lit);
  }

  async expectDetailEdgeLit(lit: boolean): Promise<void> {
    await expect.poll(() => this.edgeLit(this.page.locator('.d-resize'))).toBe(lit);
  }

  async dragColumnNarrowest(): Promise<void> {
    await this.dragColumnEdge(() => 0);
  }

  async expectColumnLeastWidth(): Promise<void> {
    expect(await this.columnWidth()).toBe(160);
  }

  async doubleClickColumnEdge(): Promise<void> {
    await this.columnEdge.dblclick();
  }

  async expectColumnChosenWidth(): Promise<void> {
    await expect.poll(() => this.columnWidth()).toBe(this.chosenColumn);
  }

  async expectColumnDefaultWidth(): Promise<void> {
    await expect.poll(() => this.columnWidth()).toBe(224);
  }

  async expectColumnHidden(): Promise<void> {
    await expect(this.column).toBeHidden();
    expect((await this.list.boundingBox())!.width).toBeGreaterThan(this.listWidth!);
  }

  async expectColumnVisible(): Promise<void> {
    await expect(this.column).toBeVisible();
  }

  async expectColumnShown(): Promise<void> {
    await this.expectColumnVisible();
    await expect.poll(async () => (await this.list.boundingBox())!.width).toBe(this.listWidth);
  }

  async expectRow(taskId: string, title: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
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
      const redrawn: Redrawn = { rows: [], cells: [] };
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
      const rows = [...list.querySelectorAll('[data-task]')];
      window.before = { rows: rows.map((row) => [row, row.getAttribute('data-task')]), redrawn };
    });
    await recordRedrawnButAges(this.page.locator('body'));
  }

  // recordRedrawsFromNow drops what was recorded since the page opened, such as
  // what a text typed into a box drew.
  async recordRedrawsFromNow(): Promise<void> {
    await recordRedrawnButAges(this.page.locator('body'));
  }

  async noteAge(taskId: string): Promise<void> {
    this.ageAtNote = await this.age(taskId).innerText();
    expect(this.ageAtNote).toMatch(/^\d+s$/);
  }

  private age(taskId: string): Locator {
    return this.row(taskId).locator('.s-sess .age');
  }

  async expectAge(taskId: string, age: string): Promise<void> {
    await expect(this.age(taskId)).toHaveText(age);
  }

  async expectAgeInsideBox(taskId: string): Promise<void> {
    expect(await this.isWhole(this.age(taskId))).toBe(true);
  }

  // isWhole says whether the screen shows all of an age: its text fits its
  // box, and the box ends inside the line of the session.
  private isWhole(age: Locator): Promise<boolean> {
    return age.evaluate(
      (age) => age.scrollWidth <= age.clientWidth && age.getBoundingClientRect().right <= age.closest('.sessline')!.getBoundingClientRect().right,
    );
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
    expect(await redrawnButAges(this.page.locator('body'))).toEqual([]);
  }

  async expectBasics(taskId: string, emoji: string, title: string, status: string, type: string): Promise<void> {
    await this.expectRow(taskId, title);
    await expect(this.row(taskId).locator('.emo')).toHaveText(emoji);
    await expect(this.row(taskId).locator('.s-status .pill')).toHaveText(status);
    await expect(this.row(taskId).locator('.type')).toHaveText(type);
  }

  private noteCell(taskId: string): Locator {
    return this.row(taskId).locator('[data-cell="note"]');
  }

  async expectNote(title: string, taskId: string, note: string): Promise<void> {
    await expect(this.noteCell(taskId), `the note of ${title}`).toHaveText(note);
  }

  async expectNoNoteBox(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.task-title')).toBeVisible();
    const box = await this.noteCell(taskId).evaluate((note) => {
      const { width, height } = note.getBoundingClientRect();
      return { text: note.textContent, width, height };
    });
    expect(box).toEqual({ text: '', width: 0, height: 0 });
  }

  // expectUnframedNote checks that the note has no box of its own, and that it
  // fits in the height of its line, which cuts what does not.
  async expectUnframedNote(taskId: string, text: string): Promise<void> {
    const note = this.noteCell(taskId);
    await expect(note).toHaveText(text);
    expect(
      await note.evaluate((n) => {
        const own = n.getBoundingClientRect();
        const line = n.parentElement!.getBoundingClientRect();
        return own.top >= line.top && own.bottom <= line.bottom;
      }),
      'the note fits in the height of its line',
    ).toBe(true);
    for (const side of ['top', 'right', 'bottom', 'left']) {
      await expect(note).toHaveCSS(`border-${side}-width`, '0px');
      await expect(note).toHaveCSS(`padding-${side}`, '0px');
      await expect(note).toHaveCSS(`margin-${side}`, '0px');
    }
    await expect(note).toHaveCSS('font-size', '12px');
  }

  // expectNoDetailRuleOutsideDetail checks that no rule of a stylesheet of the
  // detail matches an element of a row or of the filter column.
  async expectNoDetailRuleOutsideDetail(): Promise<void> {
    await expect(this.list.locator('[data-task]').first()).toBeVisible();
    await expect(this.column.locator('.fv').first()).toBeVisible();
    const found = await this.page.evaluate(() => {
      const outside = [...document.querySelectorAll('[data-task], [data-task] *, [data-region="views"], [data-region="views"] *')];
      const matches: string[] = [];
      let rules = 0;
      // A nested rule names its parent with "&", or means a descendant of it.
      const walk = (list: CSSRuleList, parent: string) => {
        for (const rule of list) {
          let inner = parent;
          if (rule instanceof CSSStyleRule) {
            const own = rule.selectorText;
            inner = !parent ? own : own.includes('&') ? own.replaceAll('&', `:is(${parent})`) : `:is(${parent}) ${own}`;
            // A rule for a state or a part of an element counts for the element.
            const selector = inner.replace(/::[a-z-]+|:(hover|focus-visible|focus-within|focus|active)\b/g, '');
            rules++;
            for (const element of outside) {
              if (element.matches(selector)) matches.push(`${own} applies to <${element.tagName.toLowerCase()} class="${element.className}">`);
            }
          }
          if ('cssRules' in rule) walk(rule.cssRules as CSSRuleList, inner);
        }
      };
      for (const sheet of document.styleSheets) {
        if (/\/(detail|cards)\.css$/.test(sheet.href ?? '')) walk(sheet.cssRules, '');
      }
      return { rules, matches: [...new Set(matches)] };
    });
    expect(found.rules).toBeGreaterThan(0);
    expect(found.matches).toEqual([]);
  }

  // expectOrangeEdge checks the colour of the left edge in the light theme.
  async expectOrangeEdge(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toHaveCSS('border-left-color', 'rgb(184, 72, 12)');
  }

  async expectChips(taskId: string, labels: string[]): Promise<void> {
    await expect(this.row(taskId).locator('.chip.need')).toHaveText(labels);
  }

  // expectChip finds a chip of any kind with exactly this text.
  async expectChip(taskId: string, label: string): Promise<void> {
    await expect(this.row(taskId).locator('.chip').filter({ hasText: label })).toHaveText(label);
  }

  // expectChipTooltip checks the tooltip of the one chip of the list with this
  // text.
  async expectChipTooltip(label: string, parts: string[]): Promise<void> {
    const chip = this.page.locator('.chip.need').filter({ hasText: label });
    for (const part of parts) await expect(chip).toHaveAttribute('title', new RegExp(part));
  }

  // expectNoChip checks that the row, which is there, has no chip with this
  // text.
  async expectNoChip(taskId: string, label: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
    await expect(this.row(taskId).locator('.chip.need').filter({ hasText: label })).toHaveCount(0);
  }

  async resizeTo(width: number): Promise<void> {
    await this.page.setViewportSize({ width, height: 800 });
  }

  // expectNoteReadable checks that the note keeps room on the screen: its text
  // is there and its box is wider than a few letters.
  // The note must also end inside its line, and each other chip must show its
  // whole text inside the line.
  async expectNoteReadable(taskId: string, text: string): Promise<void> {
    const row = this.row(taskId);
    const note = this.noteCell(taskId);
    await expect(note).toHaveText(text);
    const shown = await note.evaluate((n) => n.getBoundingClientRect().width);
    expect(shown).toBeGreaterThanOrEqual(60);
    expect(await this.endsInsideLine(note)).toBe(true);
    const others = row.locator('.chip.need:not(.permission)');
    for (const chip of await others.all()) {
      expect(await this.endsInsideLine(chip)).toBe(true);
      expect(await chip.evaluate((c) => c.scrollWidth <= c.clientWidth)).toBe(true);
    }
  }

  async expectPermissionChipCut(taskId: string): Promise<void> {
    expect(await this.isCut(this.row(taskId).locator('.chip.need.permission'))).toBe(true);
  }

  // endsInsideLine says whether the box of target ends inside its line 2.
  private endsInsideLine(target: Locator): Promise<boolean> {
    return target.evaluate((e) => e.getBoundingClientRect().right <= e.closest('.l2')!.getBoundingClientRect().right);
  }

  // isCut says whether the screen shows an ellipsis in place of the end of the
  // text of target.
  private isCut(target: Locator): Promise<boolean> {
    return target.evaluate((e) => getComputedStyle(e).textOverflow === 'ellipsis' && e.scrollWidth > e.clientWidth);
  }

  async expectPermissionTooltip(taskId: string, tool: string): Promise<void> {
    await expect(this.row(taskId).locator('.chip.need.permission')).toHaveAttribute('title', new RegExp(tool));
  }

  async expectNoNeed(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.chip.need')).toHaveCount(0);
    await expect(this.row(taskId)).toHaveCSS('border-left-color', 'rgba(0, 0, 0, 0)');
  }

  private get headerState(): Locator {
    return this.page.locator('#live-status');
  }

  get banner(): Locator {
    return this.page.locator('#banner');
  }

  private notedSeconds = 0;
  private notedStateWidth = 0;
  private streamRefusals = 0;

  // passOutage moves the page's clock while the board does not answer.
  async passOutage(time: string): Promise<void> {
    await this.expectHeaderState(/^No answer for /);
    await this.page.clock.fastForward(time);
  }

  // refuseStreamOnce answers the first request for the stream with 502, after
  // which a browser does not connect again by itself.
  async refuseStreamOnce(): Promise<void> {
    await this.page.route(/\/api\/stream$/, async (route) => {
      if (this.streamRefusals) return route.continue();
      this.streamRefusals++;
      await route.fulfill({ status: 502, body: 'no' });
    });
  }

  expectStreamRefusals(count: number): void {
    expect(this.streamRefusals).toBe(count);
  }

  // passQuietTime waits on an unchanged board for longer than the largest
  // number of seconds that a scenario accepts at the start of "No answer for".
  async passQuietTime(): Promise<void> {
    await this.page.waitForTimeout(12_000);
  }

  async awaitSignOfLife(): Promise<void> {
    const heard = await this.page.evaluate(() => window.signsHeard!);
    await expect.poll(() => this.page.evaluate(() => window.signsHeard!), { timeout: 10_000 }).toBeGreaterThan(heard);
  }

  async expectFirstSecondsUnder(text: string, limit: number): Promise<void> {
    await this.expectHeaderState(new RegExp(`^${text} \\d+s$`));
    expect(await this.seconds()).toBeLessThan(limit);
  }

  async expectNoRowWritten(): Promise<void> {
    await this.page.waitForTimeout(ONE_TICK_MS);
    expect(await this.page.evaluate(() => window.before!.redrawn.rows)).toEqual([]);
  }

  // By default expectHeaderState waits long enough for the browser to connect
  // again, and for the page to call a silent server lost.
  async expectHeaderState(text: string | RegExp, timeout = 20_000): Promise<void> {
    await expect(this.headerState).toHaveText(text, { timeout });
  }

  // expectRelay waits for the words of the header about the relay.
  async expectRelay(text: string): Promise<void> {
    await expect(this.page.locator('#relay')).toHaveText(text, { timeout: 10_000 });
  }

  async expectRoundStateDot(): Promise<void> {
    const dot = await this.headerState.evaluate((el) => {
      const { width, height } = getComputedStyle(el, '::before');
      return { width, height };
    });
    expect(dot).toEqual({ width: '8px', height: '8px' });
  }

  async expectStateInsideHeader(): Promise<void> {
    const fits = await this.headerState.evaluate((el) => {
      const header = el.closest('header')!;
      const words = document.createRange();
      words.selectNodeContents(el);
      const box = words.getBoundingClientRect();
      const outer = header.getBoundingClientRect();
      return box.top >= outer.top && box.bottom <= outer.bottom && header.scrollHeight <= header.clientHeight;
    });
    expect(fits).toBe(true);
  }

  async expectNoAnswer(): Promise<void> {
    await this.expectHeaderState(/^No answer for \d+s$/);
  }

  private async seconds(): Promise<number> {
    return Number((await this.headerState.innerText()).match(/(\d+)s$/)?.[1]);
  }

  async letSecondsPass(): Promise<void> {
    await this.expectNoAnswer();
    this.notedSeconds = await this.seconds();
    await this.page.waitForTimeout(3000);
  }

  async expectMoreSeconds(): Promise<void> {
    await expect.poll(() => this.seconds()).toBeGreaterThan(this.notedSeconds);
  }

  async noteStateWidth(): Promise<void> {
    await expect(this.headerState).toHaveText('Up to date');
    this.notedStateWidth = (await this.headerState.boundingBox())!.width;
  }

  async expectSameStateWidth(): Promise<void> {
    await this.expectNoAnswer();
    expect((await this.headerState.boundingBox())!.width).toBe(this.notedStateWidth);
  }

  async expectNoBanner(): Promise<void> {
    await expect(this.banner).toBeHidden();
  }

  async expectBanner(): Promise<void> {
    await expect(this.banner).toHaveText(/as it was at .*\d{1,2}[:.]\d{2}[:.]\d{2}/);
  }

  async expectMarksRead(marks: Locator, said: string): Promise<void> {
    await expect(marks.first()).toHaveAttribute('title', said);
    for (const mark of await marks.all()) await expect(mark).toHaveAttribute('title', said);
  }

  async expectRowMarksRead(taskId: string, said: string): Promise<void> {
    await this.expectMarksRead(this.row(taskId).locator('.mk'), said);
    await expect(this.row(taskId).locator('.s-sess .sessline')).toHaveText(new RegExp(`^${said} · last \\d+s$`));
  }

  async expectRowNoWait(taskId: string): Promise<void> {
    await expect(this.row(taskId)).not.toContainText(/permission|waits/);
  }

  async expectRowWait(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.chip.permission')).toBeVisible();
    await expect(this.row(taskId).locator('.mk.waiting:visible')).toBeVisible();
  }

  async countReads(): Promise<void> {
    this.asked = [];
  }

  private reads(path: string): number {
    return this.asked!.filter((asked) => asked === path).length;
  }

  async expectReads(path: string, times: number): Promise<void> {
    await expect.poll(() => this.reads(path), { message: `reads of ${path}` }).toBe(times);
  }

  // expectReadAsked waits until the page has asked for path since countReads.
  async expectReadAsked(path: string): Promise<void> {
    await expect.poll(() => this.reads(path), { message: `reads of ${path}` }).toBeGreaterThanOrEqual(1);
  }

  // expectNoMoreReads waits long enough for the page to start another read of
  // path, and then checks that it did not.
  async expectNoMoreReads(path: string, times: number): Promise<void> {
    await this.page.waitForTimeout(ONE_TICK_MS);
    expect(this.reads(path), `reads of ${path}`).toBe(times);
  }

  // expectReadsUpTo checks that the page read path at least once and at most
  // most times. It counts after the page drew the board and had the time to start
  // one more read.
  async expectReadsUpTo(path: string, most: number): Promise<void> {
    await this.waitForBoard();
    await this.page.waitForTimeout(ONE_TICK_MS);
    expect(this.reads(path), `reads of ${path}`).toBeGreaterThanOrEqual(1);
    expect(this.reads(path), `reads of ${path}`).toBeLessThanOrEqual(most);
  }

  async expectOneRead(path: string): Promise<void> {
    await this.expectReads(path, 1);
    await this.expectNoMoreReads(path, 1);
  }

  // holdReads keeps the answer to each read of paths from the page until
  // releaseReads. The server answers at once, so a held answer lacks what the
  // board got later.
  async holdReads(paths: string[]): Promise<void> {
    this.readsHeld = true;
    for (const path of paths) {
      const release = await holdRoute(
        this.page,
        (url) => url.pathname === path,
        async (route, released) => {
          const response = await route.fetch();
          await released;
          await route.fulfill({ response });
        },
      );
      this.held.set(path, release);
    }
  }

  // releaseReads releases the held reads of paths, by default of every held
  // path.
  async releaseReads(paths: string[] = [...this.held.keys()]): Promise<void> {
    for (const path of paths) {
      await this.held.get(path)!();
      this.held.delete(path);
    }
    this.readsHeld = this.held.size > 0;
  }

  // loseOneListAnswer leaves the next read of the list with no answer for good.
  // The page is behind the board until expectReadAgain.
  async loseOneListAnswer(): Promise<void> {
    this.readsHeld = true;
    await this.page.route(
      (url) => url.pathname === '/api/tasks',
      () => {},
      { times: 1 },
    );
  }

  async expectReadAgain(path: string, times: number): Promise<void> {
    await this.expectReads(path, times);
    this.readsHeld = false;
    await this.waitForBoard();
  }

  // timeLimitsFollowClock puts the time limits of requests on the page's clock,
  // so that a step can pass one. Call it before the page opens.
  async timeLimitsFollowClock(): Promise<void> {
    await this.page.addInitScript(() => {
      AbortSignal.timeout = (ms: number) => {
        const limit = new AbortController();
        setTimeout(() => limit.abort(new DOMException('The read took too long.', 'TimeoutError')), ms);
        return limit.signal;
      };
    });
  }

  // passReadLimit moves the page's clock past the limit of a read and stops it
  // there, so that no retry of the page runs by itself.
  async passReadLimit(): Promise<void> {
    const now = await this.page.evaluate(() => Date.now());
    await this.page.clock.pauseAt(now + 31_000);
  }

  framesHeard(): Promise<number> {
    return this.page.evaluate(() => window.framesHeard!);
  }

  async expectFramesHeard(count: number): Promise<void> {
    await expect.poll(() => this.framesHeard()).toBeGreaterThanOrEqual(count);
  }

  async failTaskReads(): Promise<void> {
    this.readsHeld = true;
    await this.page.route(/\/api\/tasks(\?.*)?$/, (route) => route.fulfill({ status: 503, body: 'no' }));
  }

  async answerTaskReads(): Promise<void> {
    this.readsHeld = false;
    await this.page.unroute(/\/api\/tasks(\?.*)?$/);
  }

  async expectFirstBlock(facet: string, name: string): Promise<void> {
    const first = this.column.locator('[data-facet]').first();
    await expect(first).toHaveAttribute('data-facet', facet);
    await expect(first.getByRole('button', { name })).toBeVisible();
  }

  // expectSessionCell checks the text of the session cell of a row.
  async expectSessionCell(taskId: string, text: string): Promise<void> {
    await expect(this.row(taskId).locator('.s-sess [data-cell="session"]')).toHaveText(text);
  }

  async expectSessionCellEmpty(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.s-sess')).toHaveText('');
  }

  async expectSessionCellHas(taskId: string, agent: string, shown: boolean): Promise<void> {
    const cell = expect(this.row(taskId).locator('.s-sess'));
    await (shown ? cell.toContainText(agent) : cell.not.toContainText(agent));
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

  async sessionTooltip(taskId: string): Promise<string> {
    return (await this.row(taskId).locator('.s-sess .sessline').getAttribute('title')) ?? '';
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
    const cut = await this.isCut(line.locator('.tool'));
    const whole = await this.isWhole(line.locator('.age'));
    expect({ cut, whole }).toEqual({ cut: true, whole: true });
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

  // serveFocusableSessions makes every session of a list answer one that the
  // server can show, with the recorded window ref, and keeps each request to
  // show one. refusal, when given, is the server's answer to such a request. A
  // fixture project has no window to show. Call it before the page opens.
  async serveFocusableSessions({ ref = 'window', refusal = '' } = {}): Promise<void> {
    await this.page.route(/\/api\/tasks(\?.*)?$/, async (route) => {
      const response = await route.fetch();
      const answer = await response.json();
      for (const task of Array.isArray(answer) ? answer : answer.tasks) {
        for (const session of task.sessions ?? []) Object.assign(session, { can_focus: true, ref });
      }
      await route.fulfill({ response, json: answer });
    });
    await this.page.route(/\/api\/sessions\/focus$/, async (route) => {
      this.focusAsked.push(route.request().postDataJSON());
      await route.fulfill(refusal ? { status: 409, json: { error: refusal } } : { json: { ok: true } });
    });
  }

  // serveFocusableRoles does as [serveFocusableSessions] for the sessions of
  // the project's roles.
  async serveFocusableRoles(): Promise<void> {
    await this.page.route(/\/api\/project$/, async (route) => {
      const response = await route.fetch();
      const answer = await response.json();
      for (const session of answer.sessions ?? []) Object.assign(session, { can_focus: true, ref: 'window' });
      await route.fulfill({ response, json: answer });
    });
    await this.serveFocusableSessions();
  }

  private get roles(): Locator {
    return this.page.locator('#roles');
  }

  // A role of the header or of the list of the hidden ones.
  private role(name: string): Locator {
    return this.roles.locator(`[data-role="${name}"]`);
  }

  private moreRoles(label: string): Locator {
    return this.roles.getByRole('button', { name: label });
  }

  async expectRoleTooltip(name: string, tooltip: RegExp): Promise<void> {
    await expect(this.role(name)).toHaveAttribute('title', tooltip);
  }

  async expectRoleHasMark(name: string): Promise<void> {
    await expect(this.role(name)).toHaveText(name);
    await expect(this.role(name).locator('.mk')).toBeVisible();
  }

  async expectRoleMark(name: string, kind: string): Promise<void> {
    await expect(this.role(name).locator(`.mk.${kind}`)).toBeVisible();
  }

  async expectRoleMarkRead(name: string, said: string): Promise<void> {
    await this.expectMarksRead(this.role(name).locator('.mk'), said);
  }

  // expectRoleSignAge checks the age that hover on the role gives for its
  // last sign of life.
  async expectRoleSignAge(name: string, age: string): Promise<void> {
    await expect(this.role(name)).toHaveAttribute('title', new RegExp(`\\b${age} ago$`));
  }

  async expectFolded(shown: number, label: string): Promise<void> {
    await expect(this.moreRoles(label)).toBeVisible();
    await expect(this.roles.locator('[data-role]:visible')).toHaveCount(shown);
  }

  async expectMoreMark(label: string, kind: string): Promise<void> {
    await expect(this.moreRoles(label).locator(`.mk.${kind}`)).toBeVisible();
  }

  async pressMoreRoles(label: string): Promise<void> {
    await this.moreRoles(label).click();
  }

  async expectHiddenRoles(count: number): Promise<void> {
    await expect(this.roles.locator('[popover] [data-role]:visible')).toHaveCount(count);
  }

  async pressRole(name: string): Promise<void> {
    await this.role(name).click();
  }

  // expectMoreWhole checks that no edge cuts the item of the hidden roles.
  async expectMoreWhole(label: string): Promise<void> {
    await expect(this.moreRoles(label)).toBeInViewport({ ratio: 1 });
  }

  // expectMoreWords checks that the item of the hidden roles is whole and that
  // its box holds all its words.
  async expectMoreWords(label: string): Promise<void> {
    await this.expectMoreWhole(label);
    expect(await this.moreRoles(label).evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  }

  // expectHeaderItemsApart checks that each item of the header is inside the
  // window and that none lies over another. The state of the board counts by
  // its words.
  async expectHeaderItemsApart(): Promise<void> {
    await expect
      .poll(() =>
        this.page.evaluate(() => {
          const boxes = [...document.querySelectorAll('#lefttog, #project, #searchbox, #search, #roles, #live-status')].map((element) => {
            if (element.id !== 'live-status') return [element.id, element.getBoundingClientRect()] as const;
            const words = document.createRange();
            words.selectNodeContents(element);
            return [element.id, words.getBoundingClientRect()] as const;
          });
          const seen = boxes.filter(([id, box]) => box.width > 0 && !(id === 'search' && getComputedStyle(document.getElementById(id)!).opacity === '0'));
          const wrong = seen.filter(([, box]) => box.left < -0.5 || box.right > window.innerWidth + 0.5).map(([id]) => `${id} leaves the window`);
          for (const [i, [a, one]] of seen.entries()) {
            for (const [b, other] of seen.slice(i + 1)) {
              const nested = a === 'searchbox' && b === 'search';
              if (!nested && Math.min(one.right, other.right) - Math.max(one.left, other.left) > 0.5) wrong.push(`${a} over ${b}`);
            }
          }
          return wrong;
        }),
      )
      .toEqual([]);
  }

  // pressSearch presses the box of the search, which can be too narrow to show
  // the field.
  async pressSearch(): Promise<void> {
    await this.page.locator('#searchbox').click();
  }

  // expectHeaderFits checks that the header keeps its height with the roles in
  // it, and that the state of the board stays inside the window.
  async expectHeaderFits(): Promise<void> {
    await expect(this.roles.locator('[data-role]').first()).toBeVisible();
    const box = await this.page.evaluate(() => {
      const top = document.getElementById('top')!;
      const state = document.getElementById('live-status')!.getBoundingClientRect();
      const header = parseFloat(getComputedStyle(top).getPropertyValue('--header'));
      return { header, height: top.clientHeight, overflow: top.scrollHeight - top.clientHeight, right: state.right, width: window.innerWidth };
    });
    expect(box.height).toBeLessThanOrEqual(box.header);
    expect(box.overflow).toBe(0);
    expect(box.right).toBeLessThanOrEqual(box.width);
  }

  private actions(taskId: string): Locator {
    return this.row(taskId).locator('.s-act');
  }

  private get notice(): Locator {
    return this.page.locator('.act-notice');
  }

  get box(): Locator {
    return this.page.locator('.act-box');
  }

  // selectRow selects a row with the keys, which opens no detail. With a row
  // selected below the one of taskId, it does not get there.
  async selectRow(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
    for (let left = await this.list.locator('[data-task]').count(); left > 0; left--) {
      if ((await this.row(taskId).getAttribute('data-selected')) !== null) break;
      await this.page.keyboard.press('j');
    }
    await this.expectSelected(taskId);
  }

  async clickRow(taskId: string): Promise<void> {
    await this.row(taskId).locator('.task-id').click();
  }

  async clickStatus(taskId: string): Promise<void> {
    await this.row(taskId).locator('[data-cell="status"]').click();
  }

  // clickEmptySpace clicks the row just under its top edge, right of the title,
  // where it draws nothing.
  async clickEmptySpace(taskId: string): Promise<void> {
    const title = (await this.row(taskId).locator('.task-title').boundingBox())!;
    const row = (await this.row(taskId).boundingBox())!;
    await this.page.mouse.click(title.x + title.width + 12, row.y + 3);
  }

  async selectTitleText(taskId: string): Promise<void> {
    const title = (await this.row(taskId).locator('.task-title').boundingBox())!;
    const middle = title.y + title.height / 2;
    await this.page.mouse.move(title.x + 1, middle);
    await this.page.mouse.down();
    await this.page.mouse.move(title.x + title.width - 1, middle, { steps: 5 });
    await this.page.mouse.up();
    expect(await this.page.evaluate(() => String(getSelection()))).not.toBe('');
  }

  // followPR presses the PR link of a row and keeps the page that it opens off
  // the network.
  async followPR(taskId: string): Promise<void> {
    await this.page.context().route('https://example.com/**', (route) => route.fulfill({ body: '' }));
    await this.pointAt(taskId);
    const opened = this.page.waitForEvent('popup');
    await this.actions(taskId).locator('[data-act="pr"]').click();
    this.popup = await opened;
  }

  async expectOpened(url: string): Promise<void> {
    await expect(this.popup!).toHaveURL(url);
  }

  async expectNoActions(taskId: string): Promise<void> {
    await expect(this.actions(taskId)).toBeHidden();
  }

  async expectNoSelection(): Promise<void> {
    await expect(this.list.locator('[data-task][data-selected]')).toHaveCount(0);
  }

  async expectMenuOpen(): Promise<void> {
    await expect(this.page.locator('.act-menu')).toBeVisible();
  }

  async expectSameHeightUnderPointer(taskId: string): Promise<void> {
    const height = async () => (await this.row(taskId).boundingBox())!.height;
    const without = await height();
    await this.pointAt(taskId);
    await this.expectActions(taskId);
    expect(await height()).toBe(without);
  }

  async pointAt(taskId: string): Promise<void> {
    await this.row(taskId).locator('.task-id').hover();
  }

  private async pressAction(taskId: string, selector: string): Promise<void> {
    await this.pointAt(taskId);
    await this.actions(taskId).locator(selector).click();
  }

  async pressMove(taskId: string, move: string): Promise<void> {
    await this.pressAction(taskId, `[data-act="move"][data-move="${move}"]`);
  }

  async pressNote(taskId: string): Promise<void> {
    await this.pressAction(taskId, '[data-act="note"]');
  }

  async pressWindow(taskId: string): Promise<void> {
    await this.pressAction(taskId, '[data-act="window"]');
  }

  async openMenu(taskId: string): Promise<void> {
    await this.pressAction(taskId, '[data-act="more"]');
  }

  async chooseInMenu(label: string): Promise<void> {
    await this.page.locator('.act-menu').getByRole('menuitem', { name: label, exact: true }).click();
  }

  async expectNoMenu(): Promise<void> {
    await expect(this.page.locator('.act-menu')).toHaveCount(0);
  }

  // refuseClipboard makes each later write to the clipboard of the open page
  // fail, as a browser does when it does not allow the page to write.
  async refuseClipboard(): Promise<void> {
    await this.page.evaluate(() => {
      navigator.clipboard.writeText = () => Promise.reject(new DOMException('Write permission denied.', 'NotAllowedError'));
    });
  }

  async expectClipboard(text: string): Promise<void> {
    await expect.poll(() => this.page.evaluate(() => navigator.clipboard.readText())).toBe(text);
  }

  async expectNotice(text: string): Promise<void> {
    await expect(this.notice).toHaveText(text);
  }

  private get focusedFind(): Locator {
    return this.page.locator('.find input:focus');
  }

  // The box that takes text: of a move or a note, or the search box of a
  // block that has the focus.
  private get textBox(): Locator {
    return this.box.locator('textarea').or(this.focusedFind);
  }

  // typeInBox types in the box of a move or a note, or in a search box. A
  // search box gets real key events one by one, so that a scenario sees a key
  // of the page act if the box lets one through.
  async typeInBox(text: string): Promise<void> {
    if (await this.focusedFind.count()) await this.page.keyboard.type(text);
    else await this.textBox.fill(text);
  }

  async sendBox(): Promise<void> {
    await this.box.locator('[data-act="send"]').click();
  }

  // sendForRefusal sends the box and returns the error that the server
  // answers with.
  async sendForRefusal(): Promise<string> {
    const answered = this.page.waitForResponse((response) => response.request().method() === 'POST');
    await this.sendBox();
    const response = await answered;
    expect(response.status()).toBe(409);
    return (await response.json()).error;
  }

  async closeBox(): Promise<void> {
    await this.page.keyboard.press('Escape');
    await this.expectNoBox();
  }

  async expectListHidden(): Promise<void> {
    await expect(this.list).toBeHidden();
    await expect(this.column).toBeHidden();
  }

  async expectNoPicker(): Promise<void> {
    await expect(this.emojiPicker).toBeHidden();
  }

  async expectListShown(): Promise<void> {
    await expect(this.list).toBeVisible();
  }

  // listPlace returns what the human sees of the list: the scroll place, the
  // rows that are shown and the selected row.
  async listPlace(): Promise<{ scrollTop: number; shown: string[]; selected: string[] }> {
    return this.list.evaluate((list) => ({
      scrollTop: list.scrollTop,
      shown: [...list.querySelectorAll('[data-task]:not([hidden])')].map((row) => row.getAttribute('data-task')!),
      selected: [...list.querySelectorAll('[data-task][data-selected]')].map((row) => row.getAttribute('data-task')!),
    }));
  }

  async scrollList(top: number): Promise<void> {
    await this.list.evaluate((list, to) => (list.scrollTop = to), top);
  }

  get topBar(): Locator {
    return this.page.locator('#top');
  }

  private rowsPlace = 0;

  private barPlace = 0;

  private firstRowTop(): Promise<number> {
    return this.list.locator('[data-task]').first().evaluate((e) => e.getBoundingClientRect().top);
  }

  private barTop(): Promise<number> {
    return this.topBar.evaluate((e) => e.getBoundingClientRect().top);
  }

  async noteRowsPlace(): Promise<void> {
    this.rowsPlace = await this.firstRowTop();
    this.barPlace = await this.barTop();
  }

  async scrollListBy(pixels: number): Promise<void> {
    const before = await this.list.evaluate((list) => list.scrollTop);
    await this.list.hover();
    await this.page.mouse.wheel(0, pixels);
    await expect.poll(() => this.list.evaluate((list) => list.scrollTop)).toBeGreaterThan(before);
  }

  async expectRowsMoved(): Promise<void> {
    await expect.poll(() => this.firstRowTop()).toBeLessThan(this.rowsPlace);
  }

  async expectRowsStill(): Promise<void> {
    await expect.poll(() => this.firstRowTop()).toBe(this.rowsPlace);
  }

  async expectTopBarStill(): Promise<void> {
    await expect.poll(() => this.barTop()).toBe(this.barPlace);
  }

  async expectListScrolls(): Promise<void> {
    await expect.poll(() => this.list.evaluate((e) => e.scrollHeight - e.clientHeight)).toBeGreaterThan(0);
  }

  async expectPageDoesNotScroll(): Promise<void> {
    const scrolled = await this.page.evaluate(() => {
      window.scrollTo(0, 300);
      const root = document.scrollingElement!;
      return { y: window.scrollY, overflow: root.scrollHeight - root.clientHeight };
    });
    expect(scrolled).toEqual({ y: 0, overflow: 0 });
  }

  async expectSelected(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toHaveAttribute('data-selected', '');
  }

  async press(key: string): Promise<void> {
    await this.page.keyboard.press(key);
  }

  async type(text: string): Promise<void> {
    await this.page.keyboard.type(text);
  }

  async expectNoBox(): Promise<void> {
    await expect(this.box).toHaveCount(0);
  }

  async expectOneBox(): Promise<void> {
    await expect(this.box).toHaveCount(1);
  }

  async expectActions(taskId: string): Promise<void> {
    await expect(this.actions(taskId)).toBeVisible();
  }

  // expectRowMoves expects the shortcuts of the row to hold these moves, in this
  // order, and no other move.
  async expectRowMoves(taskId: string, moves: string[]): Promise<void> {
    await this.expectActions(taskId);
    await expect
      .poll(() => this.actions(taskId).locator('[data-act="move"]').evaluateAll((all) => all.map((m) => m.getAttribute('data-move'))))
      .toEqual(moves);
  }

  // reachable returns, of the actions of the row, those that lie inside the row
  // with their whole text and that a press at their middle reaches. A move is
  // named by its transition, another action by its kind.
  private async reachable(taskId: string): Promise<string[]> {
    await this.expectActions(taskId);
    return this.row(taskId).evaluate((row) => {
      const edge = row.getBoundingClientRect();
      return [...row.querySelectorAll<HTMLElement>('.s-act [data-act]')]
        .filter((action) => {
          const box = action.getBoundingClientRect();
          const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
          return box.left >= edge.left && box.right <= edge.right && action.scrollWidth <= action.clientWidth && action.contains(hit);
        })
        .map((action) => action.dataset.move ?? action.dataset.act!);
    });
  }

  // expectFirstMovesThatFit expects the row to show some of the first moves of
  // listed, not all of them, and no other move.
  async expectFirstMovesThatFit(taskId: string, listed: string[]): Promise<void> {
    const shown = (await this.reachable(taskId)).filter((name) => listed.includes(name));
    expect(shown.length).toBeGreaterThan(0);
    expect(shown.length).toBeLessThan(listed.length);
    expect(shown).toEqual(listed.slice(0, shown.length));
  }

  // expectWholeMoves expects the row to show these moves and no other, each
  // with its whole name.
  async expectWholeMoves(taskId: string, moves: string[]): Promise<void> {
    await this.expectRowMoves(taskId, moves);
    await expect.poll(() => this.reachable(taskId)).toEqual(expect.arrayContaining(moves));
  }

  async expectOnlyMenu(taskId: string): Promise<void> {
    await this.expectActions(taskId);
    await expect
      .poll(() => this.actions(taskId).locator('[data-act]').filter({ visible: true }).evaluateAll((all) => all.map((a) => a.getAttribute('data-act'))))
      .toEqual(['more']);
  }

  // pointAtRow puts the pointer on a row whose actions can cover its id.
  async pointAtRow(taskId: string): Promise<void> {
    await this.row(taskId).hover();
  }

  async expectOtherActionsInsideRow(taskId: string, kinds: string[]): Promise<void> {
    expect(await this.reachable(taskId)).toEqual(expect.arrayContaining(kinds));
  }

  async expectNoSidewaysScroll(): Promise<void> {
    expect(await this.list.evaluate((list) => list.scrollWidth - list.clientWidth)).toBe(0);
  }

  async expectMenuMoves(moves: string[]): Promise<void> {
    await expect
      .poll(() => this.page.locator('.act-menu [data-move]').evaluateAll((all) => all.map((m) => m.getAttribute('data-move'))))
      .toEqual(moves);
  }

  async expectMoveBox(taskId: string, move: string): Promise<void> {
    await expect(this.box).toHaveAttribute('data-task', taskId);
    await expect(this.box).toHaveAttribute('data-move', move);
    await expect(this.box.locator('textarea')).toBeVisible();
  }

  async expectNoteBox(taskId: string): Promise<void> {
    await expect(this.box).toHaveAttribute('data-task', taskId);
    await expect(this.box).not.toHaveAttribute('data-move');
    await expect(this.box.locator('textarea')).toBeFocused();
  }

  async expectStatus(taskId: string, status: string): Promise<void> {
    await expect(this.row(taskId).locator('.s-status .pill')).toHaveText(status);
  }

  async expectSend(on: boolean): Promise<void> {
    await expect(this.box.locator('[data-act="send"]')).toBeEnabled({ enabled: on });
  }

  async expectBoxText(text: string): Promise<void> {
    await expect(this.textBox).toHaveValue(text);
  }

  async expectRefusal(refusal: string): Promise<void> {
    await expect(this.box.locator('[role="alert"]')).toContainText(refusal);
  }

  async expectMenu(moves: string[], links: string[]): Promise<void> {
    const groups = this.page.locator('.act-menu [role="group"]');
    await expect(groups).toHaveCount(2);
    await expect(groups.nth(0).locator('.mh')).toHaveText(/^Moves from /);
    await expect(groups.nth(1).locator('.mh')).toHaveText('Go to');
    await expect(groups.nth(0).locator('[data-move]')).toHaveCount(moves.length);
    for (const [i, move] of moves.entries()) await expect(groups.nth(0).locator('[data-move]').nth(i)).toHaveAttribute('data-move', move);
    for (const link of links) await expect(groups.nth(1).locator(`[data-link="${link}"]`)).toBeVisible();
  }

  // chooseMenuFolderAction presses the item of the open row menu with the
  // words of label.
  async chooseMenuFolderAction(label: string): Promise<void> {
    const { way, shown } = folderAction(label);
    const item = this.page.locator(`.act-menu [data-folder="${way}"]`);
    await expect(item).toContainText(shown);
    await item.click();
  }

  async expectNoWindowButton(taskId: string): Promise<void> {
    await expect(this.actions(taskId)).toBeVisible();
    await expect(this.actions(taskId).locator('[data-act="window"]')).toHaveCount(0);
  }

  // dragOutOfBox selects text from the note field to a point far from the box.
  async dragOutOfBox(): Promise<void> {
    const field = (await this.box.locator('textarea').boundingBox())!;
    await this.page.mouse.move(field.x + 20, field.y + 10);
    await this.page.mouse.down();
    await this.page.mouse.move(5, 5, { steps: 5 });
    await this.page.mouse.up();
  }

  // holdNotes keeps each note that the page sends from the server until
  // releaseNotes.
  async holdNotes(): Promise<void> {
    const released = new Promise<void>((resolve) => (this.release = resolve));
    await this.page.route(/\/api\/tasks\/[^/]+\/note$/, async (route) => {
      this.notesSent++;
      await released;
      await route.continue();
    });
  }

  async releaseNotes(): Promise<void> {
    this.release();
    await this.expectNoBox();
  }

  async sendByKeys(): Promise<void> {
    await this.page.keyboard.press('Control+Enter');
  }

  // holdWrites keeps each write of the kind from the server for as long as the
  // page is open.
  async holdWrites(kind: string): Promise<void> {
    await this.page.route(new RegExp(`/api/tasks/[^/]+/${kind}$`), () => {});
  }

  private focusHeld = 0;

  // holdFocus keeps each request to show a window from the server for as long
  // as the page is open.
  async holdFocus(): Promise<void> {
    await this.page.route('**/api/sessions/focus', () => {
      this.focusHeld++;
    });
  }

  private detailWindow(agent: string): Locator {
    return this.page.locator(`.d-links [data-window="${agent}"]`);
  }

  async pressDetailWindow(agent: string): Promise<void> {
    await this.detailWindow(agent).press('Enter');
  }

  async expectDetailWindowBusy(agent: string): Promise<void> {
    const button = this.detailWindow(agent);
    await expect(button).toHaveText('Opening…');
    await expect(button).toHaveCSS('opacity', '1');
    await expect(button).toHaveCSS('cursor', 'progress');
    await expect(button).toBeFocused();
    await this.page.keyboard.press('Enter');
    await expect(button).toBeFocused();
    expect(this.focusHeld).toBe(1);
  }

  // nameRunningCheck makes the page hear that each move runs the check name.
  async nameRunningCheck(name: string): Promise<void> {
    await this.page.route('**/api/tasks/*/running', (route) => route.fulfill({ json: { kind: 'check', name } }));
  }

  async expectLongLineFits(): Promise<void> {
    await expectCheckLineFits(this.box.locator('.hint'));
  }

  async preferLessMotion(): Promise<void> {
    await this.page.emulateMedia({ reducedMotion: 'reduce' });
  }

  private get sendButton(): Locator {
    return this.box.locator('[data-act="send"]');
  }

  async expectButtonSign(word: string): Promise<void> {
    await expect(this.sendButton).toHaveText(word);
    await expect(this.sendButton.locator('.spin')).toBeVisible();
  }

  async expectBoxReadOnly(): Promise<void> {
    await expect(this.box.locator('textarea')).toHaveJSProperty('readOnly', true);
    await expect(this.box.locator('textarea')).toHaveCSS('opacity', '0.6');
  }

  // expectElapsed checks that the line of the box matches words, and that the
  // time at its end then grows.
  async expectElapsed(words: RegExp): Promise<void> {
    const hint = this.box.locator('.hint');
    await expect(hint).toHaveText(words);
    const seconds = async () => Number(/(\d+)s$/.exec((await hint.innerText()).trim())?.[1]);
    const first = await seconds();
    await expect.poll(seconds).toBeGreaterThan(first);
  }

  async expectBoxReady(text: string, label: string): Promise<void> {
    await expect(this.box.locator('textarea')).toHaveValue(text);
    await expect(this.box.locator('textarea')).toHaveJSProperty('readOnly', false);
    await expect(this.sendButton).toHaveText(label);
    await expect(this.sendButton).toBeEnabled();
  }

  async expectRowSign(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.spin')).toBeVisible();
  }

  async expectNoRowSign(taskId: string): Promise<void> {
    await expect(this.row(taskId).locator('.spin')).toHaveCount(0);
  }

  async expectStillSign(): Promise<void> {
    await expect(this.sendButton.locator('.spin')).toHaveCSS('animation-name', 'none');
  }

  async expectNotesSent(count: number): Promise<void> {
    expect(this.notesSent).toBe(count);
  }

  // expectPassingNotice checks that the page shows text, takes it away, and
  // then sets almost no more timers. Call installClock before the page opens.
  async expectPassingNotice(text: string): Promise<void> {
    await this.expectNotice(text);
    await this.page.clock.fastForward('00:07');
    await expect(this.notice).toHaveCount(0);
    await this.page.evaluate(() => {
      const set = window.setTimeout;
      window.timersSet = 0;
      window.setTimeout = ((...args: Parameters<typeof set>) => {
        window.timersSet!++;
        return set(...args);
      }) as typeof set;
    });
    await this.page.clock.runFor(1000);
    expect(await this.page.evaluate(() => window.timersSet)).toBeLessThan(10);
  }

  async expectFocusAsked(request: { task?: string; agent: string }): Promise<void> {
    await expect.poll(() => this.focusAsked).toEqual([request]);
  }

  control(name: 'Group by' | 'Order by'): Locator {
    return this.page.getByRole('combobox', { name });
  }

  // choose picks label as a human does: the control has the focus first.
  private async choose(name: 'Group by' | 'Order by', label: string): Promise<void> {
    await this.control(name).focus();
    await this.control(name).selectOption({ label });
  }

  async groupBy(property: string): Promise<void> {
    await this.choose('Group by', property);
  }

  async orderBy(order: string): Promise<void> {
    await this.choose('Order by', order);
  }

  async expectArrangement(property: string, order: string): Promise<void> {
    await expect(this.control('Group by').locator('option:checked')).toHaveText(property);
    await expect(this.control('Order by').locator('option:checked')).toHaveText(order);
  }

  // leaveWithoutChoice leaves the control as a human does who closes its list
  // with no choice: the browser tells the page nothing, and the control keeps
  // the focus.
  async leaveWithoutChoice(name: 'Group by' | 'Order by'): Promise<void> {
    await this.control(name).focus();
    await expect(this.control(name)).toBeFocused();
  }

  async expectNoFocus(name: 'Group by' | 'Order by'): Promise<void> {
    await expect(this.control(name)).not.toBeFocused();
  }

  private groupHeader(value: string): Locator {
    return this.list.locator(`[data-group="${value}"]`);
  }

  async pressGroupHeader(value: string): Promise<void> {
    await this.groupHeader(value).click();
  }

  async expectGroupCount(value: string, count: number): Promise<void> {
    await expect(this.groupHeader(value).locator('.gc')).toHaveText(String(count));
  }

  // expectGroupNeeds checks what the header says about needs: text, or nothing
  // when it is null.
  async expectGroupNeeds(value: string, text: string | null): Promise<void> {
    await expect(this.groupHeader(value).locator('.gc')).toBeVisible();
    const said = this.groupHeader(value).locator('.gn');
    if (text === null) await expect(said).toHaveCount(0);
    else await expect(said).toHaveText(text);
  }

  // expectGroupOneLine checks that no part of the header takes a second line or
  // leaves the header, and that what it says about needs is not cut.
  async expectGroupOneLine(value: string): Promise<void> {
    await expect
      .poll(() =>
        this.groupHeader(value).evaluate((header) => {
          const box = header.getBoundingClientRect();
          return [...header.querySelectorAll('button > *')].every((part) => {
            const { top, bottom, right, height } = part.getBoundingClientRect();
            const cut = part.matches('.gn') && (right > box.right || part.scrollWidth > Math.ceil(part.getBoundingClientRect().width));
            return top >= box.top && bottom <= box.bottom && height < box.height * 0.8 && !cut;
          });
        }),
      )
      .toBe(true);
  }

  async expectGroupFolded(value: string): Promise<void> {
    await expect(this.groupHeader(value).getByRole('button', { expanded: false })).toBeVisible();
  }

  // groupOfRow returns the value of the header above the row.
  private groupOfRow(taskId: string): Promise<string | null> {
    return this.row(taskId).evaluate((row) => {
      let above = row.previousElementSibling;
      while (above && !above.hasAttribute('data-group')) above = above.previousElementSibling;
      return above?.getAttribute('data-group') ?? null;
    });
  }

  async expectUnderGroup(taskId: string, value: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
    await expect.poll(() => this.groupOfRow(taskId)).toBe(value);
  }

  async expectUnderLastGroup(taskId: string): Promise<void> {
    const headers = this.list.locator('[data-group]');
    await expect(headers).toHaveCount(2);
    await this.expectUnderGroup(taskId, (await headers.last().getAttribute('data-group'))!);
  }

  async expectAbove(upper: string, lower: string): Promise<void> {
    await expect
      .poll(async () => (await this.row(upper).boundingBox())!.y - (await this.row(lower).boundingBox())!.y)
      .toBeLessThan(0);
  }

  async lowerWindow(): Promise<void> {
    await this.page.setViewportSize({ width: 1100, height: 260 });
  }

  async expectSelectedBelowHeader(status: string): Promise<void> {
    const header = (await this.groupHeader(status).boundingBox())!;
    const row = (await this.list.locator('[data-task][data-selected]').boundingBox())!;
    expect(row.y).toBeGreaterThanOrEqual(header.y + header.height - 1);
  }

  view(name: string): Locator {
    return this.column.locator('[data-view]').filter({ has: this.page.locator('.vname').getByText(name, { exact: true }) });
  }

  private viewButton(name: string): Locator {
    return this.view(name).locator('.vopen');
  }

  get nameBox(): Locator {
    return this.column.getByRole('textbox', { name: 'Name of the view' });
  }

  viewAction(action: string): Locator {
    return this.column.locator('.viewmod').getByRole('button', { name: action, exact: true });
  }

  async openView(name: string): Promise<void> {
    await this.viewButton(name).click();
    await this.expectViewOpen(name);
  }

  async typeNewViewName(name: string): Promise<void> {
    await this.viewAction('Save as new').click();
    await this.nameBox.fill(name);
  }

  // pressOutsideBox holds the button down on the title above the list.
  private async pressOutsideBox(): Promise<void> {
    await this.page.locator('#view-name').hover();
    await this.page.mouse.down();
  }

  async pressAndLoseRelease(): Promise<void> {
    await this.pressOutsideBox();
    await this.page.evaluate(() => addEventListener('pointerup', (e) => e.stopImmediatePropagation(), { capture: true, once: true }));
    await this.page.mouse.up();
  }

  async pressAndLeaveWindow(): Promise<void> {
    await this.pressOutsideBox();
    await this.page.evaluate(() => void dispatchEvent(new Event('blur')));
  }

  async movePointer(): Promise<void> {
    await this.page.mouse.move(600, 400);
    await this.page.mouse.move(610, 410);
  }

  async saveAsNewView(name: string): Promise<void> {
    await this.typeNewViewName(name);
    await this.nameBox.press('Enter');
    await this.expectViewOpen(name);
  }

  async resetView(): Promise<void> {
    await this.viewAction('Reset').click();
  }

  async doubleClickView(name: string): Promise<void> {
    await this.view(name).locator('.vname').dblclick();
  }

  async doubleClickViewCount(name: string): Promise<void> {
    await this.view(name).locator('.n').dblclick();
  }

  async renameView(name: string, renamed: string): Promise<void> {
    await this.doubleClickView(name);
    await this.nameBox.fill(renamed);
    await this.nameBox.press('Enter');
  }

  async dropName(name: string, typed: string): Promise<void> {
    await this.doubleClickView(name);
    await this.nameBox.fill(typed);
    await this.nameBox.press('Escape');
  }

  async saveView(): Promise<void> {
    await this.viewAction('Save').click();
  }

  menuButton(name: string): Locator {
    return this.view(name).getByRole('button', { name: `Menu of ${name}` });
  }

  async openViewMenu(name: string): Promise<void> {
    await this.menuButton(name).click();
    await expect(this.column.getByRole('menu')).toBeVisible();
  }

  async expectNoViewMenu(): Promise<void> {
    await expect(this.column.getByRole('menu')).toHaveCount(0);
  }

  async expectNameBox(name: string): Promise<void> {
    await expect(this.nameBox).toHaveValue(name);
  }

  async removeView(name: string): Promise<void> {
    await this.openViewMenu(name);
    await this.column.getByRole('menuitem', { name: 'Remove' }).click();
  }

  async expectView(name: string): Promise<void> {
    await expect(this.view(name)).toBeVisible();
  }

  async expectNoView(name: string): Promise<void> {
    await expect(this.view(name)).toHaveCount(0);
  }

  async expectViewCount(name: string, count: number): Promise<void> {
    await expect(this.view(name).locator('.n')).toHaveText(String(count));
  }

  // expectViewCountOrange checks the colour of the count in the light theme.
  async expectViewCountOrange(name: string): Promise<void> {
    await expect(this.view(name).locator('.n')).toHaveCSS('background-color', 'rgb(184, 72, 12)');
  }

  async expectViewOpen(name: string): Promise<void> {
    await expect(this.viewButton(name)).toHaveAttribute('aria-current', 'true');
  }

  private get emojiPicker(): Locator {
    return this.page.getByRole('dialog', { name: /^Emoji for/ });
  }

  emojiButton(view: string): Locator {
    return this.view(view).getByRole('button', { name: `Emoji of ${view}` });
  }

  private viewEmoji(view: string): Locator {
    return this.view(view).locator('.vemo');
  }

  private get viewNames(): Locator {
    return this.column.locator('[data-view] .vname');
  }

  async pressOnPickerEmoji(key: string): Promise<void> {
    await this.page.keyboard.press('Tab');
    await expect(this.emojiPicker.locator('[data-emoji]').first()).toBeFocused();
    await this.page.keyboard.press(key);
    await expect(this.emojiPicker).toBeVisible();
  }

  async pressAfterPickerHeading(key: string): Promise<void> {
    await this.emojiPicker.getByRole('heading').first().click();
    await this.page.keyboard.press(key);
    await expect(this.emojiPicker).toBeVisible();
  }

  async pressOutsideOpenPicker(key: string): Promise<void> {
    await this.page.evaluate(() => (document.activeElement as HTMLElement).blur());
    await this.page.keyboard.press(key);
    await expect(this.emojiPicker).toBeVisible();
  }

  async openEmojiPicker(view: string): Promise<void> {
    await this.emojiButton(view).click();
    await expect(this.emojiPicker.getByRole('button', { name: 'grinning face', exact: true })).toBeAttached();
  }

  // The vertical scrollbar has to take its room, or the check would pass in a
  // browser that cannot show the fault.
  async expectPickerNotSideways(): Promise<void> {
    const list = await this.emojiPicker.locator('.emoji-list').evaluate((e: HTMLElement) => ({
      scrollbar: e.offsetWidth - e.clientWidth,
      sideways: e.scrollWidth - e.clientWidth,
    }));
    expect(list).toEqual({ scrollbar: scrollbarWidth, sideways: 0 });
  }

  async expectPickerRowWhole(): Promise<void> {
    const cut = await this.emojiPicker.locator('.emoji-list').evaluate((e: HTMLElement) => {
      const row = [...e.querySelector('.emoji-grid')!.children].map((b) => b.getBoundingClientRect());
      const first = row.filter((b) => b.top === row[0].top);
      const edge = e.getBoundingClientRect().left + e.clientLeft + e.clientWidth;
      return { columns: first.length, cut: Math.max(0, first.at(-1)!.right - edge) };
    });
    expect(cut).toEqual({ columns: 9, cut: 0 });
  }

  async searchEmoji(words: string): Promise<void> {
    await this.emojiPicker.getByRole('textbox', { name: 'Search emoji' }).fill(words);
  }

  async chooseFirstEmoji(): Promise<void> {
    await this.emojiPicker.locator('[data-emoji]').first().click();
  }

  async expectPickerShows(emoji: string): Promise<void> {
    await expect(this.emojiPicker.locator(`[data-emoji="${emoji}"]`)).toBeVisible();
    await expect(this.emojiPicker.locator('[data-emoji]')).toHaveCount(1);
  }

  async expectNoEmojiPicker(): Promise<void> {
    await expect(this.emojiPicker).toHaveCount(0);
  }

  async expectEmojiDataLoaded(loaded: boolean): Promise<void> {
    const entries = () =>
      this.page.evaluate(() => performance.getEntriesByType('resource').filter((e) => e.name.endsWith('/next/emoji.json')).length);
    if (loaded) await expect.poll(entries).toBe(1);
    else {
      await this.waitForBoard();
      expect(await entries()).toBe(0);
    }
  }

  async expectViewEmoji(view: string, emoji: string): Promise<void> {
    await expect(this.viewEmoji(view)).toHaveText(emoji);
  }

  async expectViewEmojiFixed(view: string): Promise<void> {
    await expect(this.viewEmoji(view)).not.toBeEmpty();
    await expect(this.emojiButton(view)).toHaveCount(0);
  }

  async expectViewOrder(names: string[]): Promise<void> {
    await expect(this.viewNames).toHaveText(names);
  }

  async expectViewAbove(upper: string, lower: string): Promise<void> {
    await expect
      .poll(async () => {
        const names = await this.viewNames.allTextContents();
        return names.includes(upper) && names.indexOf(upper) < names.indexOf(lower);
      })
      .toBe(true);
  }

  async expectFirstView(view: string): Promise<void> {
    await expect(this.viewNames.first()).toHaveText(view);
  }

  // dragViewAbove drops moved on the upper half of target.
  async dragViewAbove(moved: string, target: string): Promise<void> {
    await this.view(moved).dragTo(this.view(target), { targetPosition: { x: 40, y: 3 } });
  }

  async moveViewByKey(view: string, arrow: 'ArrowUp' | 'ArrowDown'): Promise<void> {
    const button = this.viewButton(view);
    // The focus stays on a view that moved, so that the key acts again.
    if (!(await button.evaluate((b) => b === document.activeElement))) await button.focus();
    await button.press(`Alt+${arrow}`);
    await expect(button).toBeFocused();
  }

  async expectViewChanged(name: string, changed: boolean): Promise<void> {
    await expect(this.view(name)).toBeVisible();
    await expect(this.view(name).locator('.dotmod')).toHaveCount(changed ? 1 : 0);
  }

  async expectViewAction(action: string, offered: boolean): Promise<void> {
    await expect(this.viewAction('Reset')).toBeVisible();
    await expect(this.viewAction(action)).toHaveCount(offered ? 1 : 0);
  }

  async expectViewLocked(name: string): Promise<void> {
    await expect(this.view(name).locator('.lock')).toBeVisible();
    await expect(this.view(name).getByRole('button', { name: `Menu of ${name}` })).toHaveCount(0);
  }

  async expectNoNameBox(): Promise<void> {
    await expect(this.nameBox).toHaveCount(0);
  }

  async expectTopOfList(name: string, count: number): Promise<void> {
    await expect(this.page.locator('#view-name')).toHaveText(name);
    await this.expectShownCount(count);
  }

  async expectRowVisible(taskId: string, visible: boolean): Promise<void> {
    await expect(this.row(taskId)).toBeVisible({ visible });
  }

  private relationSwitch(way: string): Locator {
    return this.page.getByRole('group', { name: 'Show relations as' }).getByRole('button', { name: way });
  }

  async showRelationsAs(way: string): Promise<void> {
    await this.relationSwitch(way).click();
  }

  async expectRelationsAs(way: string): Promise<void> {
    await expect(this.relationSwitch(way)).toHaveAttribute('aria-pressed', 'true');
  }

  async expectIndentedUnder(lower: string, upper: string): Promise<void> {
    await this.expectAbove(upper, lower);
    const left = async (taskId: string) => (await this.row(taskId).locator('.task-title').boundingBox())!.x;
    await expect.poll(async () => (await left(lower)) - (await left(upper))).toBeGreaterThan(10);
  }

  async expectRelationChip(taskId: string, text: string): Promise<void> {
    await expect(this.row(taskId).locator('.chip.rel').filter({ hasText: text })).toHaveText(text);
  }

  async expectNoWaitChip(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
    await expect(this.row(taskId).locator('.chip.rel').filter({ hasText: 'waits for' })).toHaveCount(0);
  }

  // The mark of a highlighted row is drawn by the style, under its ID.
  async expectHighlighted(taskId: string, as: 'needed' | 'waiting'): Promise<void> {
    const mark = () => this.row(taskId).locator('.s-id').evaluate((cell) => getComputedStyle(cell, '::after').content);
    await expect.poll(mark).toContain(as);
  }

  async pointOffTheList(): Promise<void> {
    await this.shownCount.hover();
  }

  async expectNotFaint(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toHaveCSS('opacity', '1');
  }

  async expectNoHighlight(): Promise<void> {
    await expect(this.list.locator('[data-rel]')).toHaveCount(0);
  }

  // recordFlashes keeps each flash of a cell from the first drawing on. Call it
  // before the page opens.
  async recordFlashes(): Promise<void> {
    await this.page.addInitScript(() => {
      window.flashes = [];
      document.addEventListener('animationstart', (event) => {
        const target = event.target as Element;
        if (event.animationName !== 'flash') return;
        window.flashes!.push({
          task: target.closest('[data-task]')?.getAttribute('data-task') ?? '',
          cell: target.closest('[data-cell]')?.getAttribute('data-cell') ?? '',
        });
      }, true);
    });
  }

  private flashes(): Promise<{ task: string; cell: string }[]> {
    return this.page.evaluate(() => window.flashes!);
  }

  // expectOneFlash waits for the flash of the cell, then until it is over, and
  // counts.
  async expectOneFlash(taskId: string, cell: string): Promise<void> {
    const count = async () => (await this.flashes()).filter((f) => f.task === taskId && f.cell === cell).length;
    await expect.poll(count).toBe(1);
    await expect(this.row(taskId).locator('[data-flash]')).toHaveCount(0);
    expect(await count()).toBe(1);
  }

  async expectNoFlash(): Promise<void> {
    expect(await this.flashes()).toEqual([]);
  }

  async waitForNewAge(taskId: string): Promise<void> {
    await this.noteAge(taskId);
    await expect(this.age(taskId)).not.toHaveText(this.ageAtNote);
  }

  private get listBox(): Locator {
    return this.page.locator('#listbox');
  }

  private get pill(): Locator {
    return this.page.locator('#held');
  }

  async pointAtList(): Promise<void> {
    await this.listBox.hover();
  }

  async pointAtFirstRow(): Promise<void> {
    const row = this.list.locator('[data-task]').first();
    const { x, y, width, height } = (await row.boundingBox())!;
    this.pointer = { x: x + width / 2, y: y + height / 2, task: (await row.getAttribute('data-task'))! };
    await this.page.mouse.move(this.pointer.x, this.pointer.y);
  }

  async expectSameRowUnderPointer(): Promise<void> {
    const under = await this.page.evaluate(
      ({ x, y }) => document.elementFromPoint(x, y)?.closest('[data-task]')?.getAttribute('data-task') ?? null,
      this.pointer!,
    );
    expect(under).toBe(this.pointer!.task);
  }

  async scrollListToEnd(): Promise<void> {
    await this.scrollList(await this.list.evaluate((list) => list.scrollHeight));
    expect((await this.listPlace()).scrollTop).toBeGreaterThan(0);
  }

  async expectPillInView(): Promise<void> {
    await expect(this.pill).toBeInViewport({ ratio: 1 });
  }

  // pointAway puts the pointer on the header of the page, outside the list.
  async pointAway(): Promise<void> {
    await this.headerState.hover();
  }

  async notePlace(taskId: string): Promise<void> {
    this.placeAtNote = (await this.row(taskId).boundingBox())!;
  }

  async expectSamePlace(taskId: string): Promise<void> {
    expect(await this.row(taskId).boundingBox()).toEqual(this.placeAtNote);
  }

  async expectPill(words: string): Promise<void> {
    await expect(this.pill.locator('.words')).toHaveText(words);
    await expect(this.pill.getByRole('button', { name: 'Show now' })).toBeVisible();
  }

  async expectNoPill(): Promise<void> {
    await expect(this.pill).toBeHidden();
  }

  async pressPillButton(name: string): Promise<void> {
    await this.pill.getByRole('button', { name }).click();
  }

  async expectDimmed(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toBeVisible();
    await expect.poll(() => this.row(taskId).evaluate((row) => Number(getComputedStyle(row).opacity))).toBeLessThan(1);
  }

  async expectNoRow(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toBeHidden();
  }

  async leaveBox(): Promise<void> {
    await this.page.evaluate(() => (document.activeElement as HTMLElement).blur());
  }

  // reloadWithoutStatusOrder loads the page again and keeps the workflows,
  // which order the statuses, from it until releaseStatusOrder.
  async reloadWithoutStatusOrder(): Promise<void> {
    const released = new Promise<void>((resolve) => (this.release = resolve));
    await this.page.route(/\/api\/workflows$/, async (route) => {
      await released;
      await route.continue();
    });
    await this.page.reload();
    await expect(this.list.locator('[data-task]').first()).toBeVisible();
  }

  async releaseStatusOrder(): Promise<void> {
    const answered = this.page.waitForResponse(/\/api\/workflows$/);
    this.release();
    await answered;
  }

  async expectHeaders(values: string[]): Promise<void> {
    await expect
      .poll(() => this.list.locator('[data-group]').evaluateAll((all) => all.map((header) => header.getAttribute('data-group'))))
      .toEqual(values);
  }

  // pauseFlash waits for a flash and stops its clock, so that it cannot end by
  // itself.
  async pauseFlash(): Promise<void> {
    await expect.poll(async () => (await this.flashes()).length).toBeGreaterThan(0);
    await this.page.evaluate(() => document.getAnimations().forEach((a) => (a as CSSAnimation).animationName === 'flash' && a.pause()));
  }

  private get searchField(): Locator {
    return this.page.getByRole('searchbox', { name: 'Find a task' });
  }

  // expectSearchRoom checks that the field shows a phrase of some words.
  async expectSearchRoom(): Promise<void> {
    await expect.poll(async () => (await this.searchField.boundingBox())!.width).toBeGreaterThanOrEqual(150);
  }

  async search(text: string): Promise<void> {
    await this.searchField.fill(text);
  }

  async pressButton(label: string): Promise<void> {
    await this.page.getByRole('button', { name: label, exact: true }).click();
  }

  async searchEveryTask(): Promise<void> {
    await this.pressButton('Search every task');
  }

  async expectFirstRow(taskId: string): Promise<void> {
    await expect(this.list.locator('[data-task]:visible').first()).toHaveAttribute('data-task', taskId);
  }

  async expectOutside(count: number): Promise<void> {
    await expect(this.list.locator('.tail')).toContainText(`${count} more outside this view.`);
  }

  async expectFiltersAside(): Promise<void> {
    await expect(this.column).toContainText('put aside by the search');
  }

  async expectFiltersNotAside(): Promise<void> {
    await expect(this.column).not.toContainText('put aside by the search');
  }

  async expectCursorInSearch(): Promise<void> {
    await expect(this.searchField).toBeFocused();
  }

  async expectSearchText(text: string): Promise<void> {
    await expect(this.searchField).toHaveValue(text);
  }

  async expectNoMatch(text: string): Promise<void> {
    await expect(this.list.locator('.empty')).toHaveText(`No task matches “${text}”.`);
    await expect(this.list.locator('[data-task]:visible')).toHaveCount(0);
  }

  async expectOneSelected(): Promise<void> {
    await expect(this.list.locator('[data-task][data-selected]')).toHaveCount(1);
  }

  // expectOnlyOffered checks whether the button "only" of a value is on show.
  // It is on the page all the time and is seen only when the pointer or the
  // keyboard is on the value.
  async expectOnlyOffered(block: string, value: string, offered: boolean): Promise<void> {
    const only = this.value(block, value).getByRole('button', { name: 'only' });
    await expect(only).toHaveCSS('opacity', offered ? '1' : '0');
    await expect(only).toHaveCSS('pointer-events', offered ? 'auto' : 'none');
  }

  // pointAtValue puts the pointer on a value of a block.
  async pointAtValue(block: string, value: string): Promise<void> {
    await this.value(block, value).hover();
  }

  // untickEvery unticks each value that the block lists.
  async untickEvery(block: string): Promise<void> {
    for (const value of await this.valuesOf(block)) await this.untick(block, value);
  }

  // expectBlocks checks the names of the blocks of the column, top to bottom.
  async expectBlocks(names: string[]): Promise<void> {
    await expect
      .poll(async () => (await this.column.locator('section[data-facet] button.fname').allInnerTexts()).map((name) => name.replace(/^[▶▼]\s*/, '').replace(/filtered$/, '').trim()))
      .toEqual(names);
  }

  // expectNoGroupHeader checks that the list has no header for value, or no header at all when value is null.
  async expectNoGroupHeader(value: string | null): Promise<void> {
    await expect(value === null ? this.list.locator('[data-group]') : this.groupHeader(value)).toHaveCount(0);
  }

  // expectChoices checks the choices of the control, in order.
  async expectChoices(name: 'Group by' | 'Order by', choices: string[]): Promise<void> {
    await expect(this.control(name).locator('option')).toHaveText(choices);
  }

  // expectRowPill checks that the pill of a row has the class category.
  async expectRowPill(taskId: string, category: string): Promise<void> {
    await expect(this.row(taskId).locator('.pill')).toHaveClass(new RegExp(`(^|\\s)${category}(\\s|$)`));
  }

  // expectListScrolledTo checks the scroll place of the list.
  async expectListScrolledTo(top: number): Promise<void> {
    await expect.poll(() => this.list.evaluate((list) => list.scrollTop)).toBe(top);
  }

  // expectGroupTitle checks the title that the header of a group shows.
  async expectGroupTitle(value: string, title: string): Promise<void> {
    await expect(this.groupHeader(value).locator('.gl')).toHaveText(title);
  }

  // expectRowMuted checks that the row is drawn as a row of a finished task.
  async expectRowMuted(taskId: string): Promise<void> {
    await expect(this.row(taskId)).toHaveClass(/(^|\s)isdone(\s|$)/);
  }

  async expectNoneSelected(): Promise<void> {
    await expect(this.list.locator('[data-task][data-selected]')).toHaveCount(0);
  }
}
