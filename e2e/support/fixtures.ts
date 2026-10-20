import { test as base, createBdd } from 'playwright-bdd';
import { DashboardPage, type Point } from './dashboard-page.ts';
import { DependencyViewPage } from './dependency-view-page.ts';
import { GroupingPage } from './grouping-page.ts';
import { TaskTabPage } from './task-tab-page.ts';
import { Project } from './project.ts';

// World is what one scenario owns: a fixture project in its own temporary
// directory and, for a dashboard scenario, its own dashboard on its own port.
export interface World {
  project: Project;
  dashboard: DashboardPage;
  taskTab: TaskTabPage;
  dependencyView: DependencyViewPage;
  grouping: GroupingPage;
  dashboardUrl: () => Promise<string>;
  tasks: Map<string, string>;
  // current is the id of the task that "the task" names: the last one a
  // step made or noted.
  current: string;
  // remember records a task by its title and makes it the current one.
  remember: (title: string, id: string) => void;
  // noted holds a value that a step keeps for a later step of its scenario.
  noted: Map<string, string>;
  // positions are the chips' places before a click.
  positions?: Map<string, Point>;
}

export const test = base.extend<{ world: World }>({
  world: async ({ page }, use) => {
    const project = await Project.create();
    let url: string | undefined;
    const world: World = {
      project,
      dashboard: new DashboardPage(page),
      taskTab: new TaskTabPage(page),
      dependencyView: new DependencyViewPage(page),
      grouping: new GroupingPage(page),
      dashboardUrl: async () => (url ??= await project.startDashboard()),
      tasks: new Map(),
      current: '',
      remember: (title, id) => {
        world.tasks.set(title, id);
        world.current = id;
      },
      noted: new Map(),
    };
    await use(world);
    await project.dispose();
  },
});

export const { Given, When, Then } = createBdd(test);
