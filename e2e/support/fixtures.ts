import { rm } from 'node:fs/promises';
import { test as base, createBdd } from 'playwright-bdd';
import { CheckQueue } from './check-queue.ts';
import { keepDashboardEvidence } from './evidence.ts';
import type { Workflow } from './ci.ts';
import { NextCardsPage } from './next-cards-page.ts';
import { NextDetailPage } from './next-detail-page.ts';
import { NextMapPage } from './next-map-page.ts';
import { NextKeysPage } from './next-keys-page.ts';
import { NextPage } from './next-page.ts';
import type { Icon } from './next-page.ts';
import { NotesHistoryPage } from './notes-history-page.ts';
import { Project, type CliOutcome, type TaskOptions } from './project.ts';
import { classicScrollbars, scrollbarWidth } from './scrollbars.ts';

// World is what one scenario owns: a fixture project in its own temporary
// directory and, for a dashboard scenario, its own dashboard on its own port.
export interface World {
  project: Project;
  next: NextPage;
  nextDetail: NextDetailPage;
  nextCards: NextCardsPage;
  notesHistory: NotesHistoryPage;
  nextMap: NextMapPage;
  nextKeys: NextKeysPage;
  dashboardUrl: () => Promise<string>;
  // stopDashboard stops the dashboard and leaves its open pages with no
  // server; startDashboardAgain serves the project at the same address.
  stopDashboard: () => Promise<void>;
  startDashboardAgain: () => Promise<void>;
  // hangDashboard keeps the dashboard's process and its connections, but the
  // server sends nothing until resumeDashboard.
  hangDashboard: () => Promise<void>;
  resumeDashboard: () => Promise<void>;
  // restartDashboard stops the dashboard and serves the project again at the
  // same address.
  restartDashboard: () => Promise<void>;
  tasks: Map<string, string>;
  // current is the id of the task that "the task" names: the last one a
  // step made or noted.
  current: string;
  // remember records a task by its title and makes it the current one.
  remember: (title: string, id: string) => void;
  // noted holds a value that a step keeps for a later step of its scenario.
  noted: Map<string, string>;
  // manifestIcons are the pictures that the manifest named when a step read it.
  manifestIcons?: Icon[];
  // workflow is the CI workflow that the scenario examines, makefile the text
  // of the Makefile, and checkTargets the targets of its full check.
  workflow?: Workflow;
  makefile?: string;
  checkTargets?: string[];
  // moduleFile is the text of the repository's module file.
  moduleFile?: string;
  // agentGuide is the text of the repository's guide for agents.
  agentGuide?: string;
  // manualPage is the text of the manual page a scenario reads.
  manualPage?: string;
  // manualSection is the section of that page a scenario reads.
  manualSection?: string;
  // manual is the text of each page of the manual, by file name.
  manual?: Record<string, string>;
  // binaryCommands are the commands of the binary with the flags of their usage lines, and manualPages the pages of the manual.
  binaryCommands?: { name: string; flags: string[] }[];
  manualPages?: string;
  // lint holds the worktrees of the lint scenario, and what each run of the
  // lint ended with.
  lint?: { root: string; worktrees: string[]; results: CliOutcome[] };
}

export const test = base.extend<{ world: World; checkQueue: CheckQueue; clones: string[] }>({
  // clones are the folders of the clones that a scenario makes; each is
  // removed when the scenario ends, passed or not.
  clones: async ({}, use) => {
    const clones: string[] = [];
    await use(clones);
    await Promise.all(clones.map((dir) => rm(dir, { recursive: true, force: true })));
  },
  checkQueue: async ({}, use) => {
    const queue = await CheckQueue.create();
    await use(queue);
    await queue.dispose();
  },
  // A scenario tagged @clipboard reads and writes the clipboard of its browser
  // with no question to a human.
  permissions: async ({ $tags, permissions }, use) => {
    await use($tags.includes('@clipboard') ? ['clipboard-read', 'clipboard-write'] : permissions);
  },
  context: async ({ context }, use) => {
    await context.addInitScript(classicScrollbars, scrollbarWidth);
    await use(context);
  },
  world: async ({ page }, use, testInfo) => {
    const project = await Project.create();
    let url: string | undefined;
    const next = new NextPage(page, () => project.lastSequence());
    const nextDetail = new NextDetailPage(page, () => project.lastSequence(), next);
    const nextCards = new NextCardsPage(page, nextDetail);
    const notesHistory = new NotesHistoryPage(nextDetail);
    const world: World = {
      project,
      next,
      nextDetail,
      nextCards,
      notesHistory,
      nextMap: new NextMapPage(page, nextDetail, next),
      nextKeys: new NextKeysPage(page, nextDetail, next, notesHistory, nextCards),
      dashboardUrl: async () => (url ??= await project.startDashboard()),
      stopDashboard: async () => {
        await world.dashboardUrl();
        await project.stopDashboard();
        world.next.serverStopped = true;
      },
      startDashboardAgain: async () => {
        url = await project.startDashboard(Number(new URL(url!).port));
        world.next.serverStopped = false;
      },
      hangDashboard: async () => {
        await world.dashboardUrl();
        project.signalDashboard('SIGSTOP');
        world.next.serverStopped = true;
      },
      resumeDashboard: async () => {
        project.signalDashboard('SIGCONT');
        world.next.serverStopped = false;
      },
      restartDashboard: async () => {
        await world.stopDashboard();
        await world.startDashboardAgain();
      },
      tasks: new Map(),
      current: '',
      remember: (title, id) => {
        world.tasks.set(title, id);
        world.current = id;
      },
      noted: new Map(),
    };
    await use(world);
    try {
      // Before the dashboard stops: afterwards the page says that it lost it.
      if (project.dashboardStarted && testInfo.status !== testInfo.expectedStatus) {
        await keepDashboardEvidence(testInfo, world.next, project);
      }
    } finally {
      await project.dispose();
    }
  },
});

export const { Given, When, Then, BeforeStep } = createBdd(test);

// Every step waits until the page has what was written before it, so that no
// step acts on the page, or looks at it, while it is behind the board. A
// scenario with no page open has nothing to wait for.
BeforeStep(async ({ world }) => {
  await world.next.waitForBoard();
});

// idOf is the id of the task that a step names by its title.
export const idOf = (world: World, title: string) => world.tasks.get(title)!;

// developing makes a task in development and returns its id.
export async function developing(world: World, title: string): Promise<string> {
  await createTaskIn(world, title, 'in-development');
  return world.current;
}

// useProposed adds the proposed status to the profile of a scenario that names
// it, once, so that the other scenarios keep the moves of the e2e profile.
export async function useProposed(world: World): Promise<void> {
  if (world.noted.has('proposed')) return;
  world.noted.set('proposed', 'added');
  await world.project.addProposedStatus();
}

// statusOf returns the status that a scenario means by word: "development" is
// in-development.
export const statusOf = (word: string): string => (word === 'development' ? 'in-development' : word);

// createTaskIn makes a task, moves it to status and makes it the current one.
// With no type in options, the task has the type that the project gives by
// default.
export async function createTaskIn(world: World, title: string, status: string, options: TaskOptions = {}): Promise<void> {
  if (status === 'proposed') await useProposed(world);
  if (status === 'human-review') await world.project.addHumanReviewStatus();
  const id = await world.project.createTask(title, options);
  await world.project.moveToStatus(id, status);
  world.remember(title, id);
}
