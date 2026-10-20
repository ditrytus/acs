import { test as base, createBdd } from 'playwright-bdd';
import { DashboardPage } from './dashboard-page.ts';
import { Project } from './project.ts';

// World is what one scenario owns: a fixture project in its own temporary
// directory and, for a dashboard scenario, its own dashboard on its own port.
export interface World {
  project: Project;
  dashboard: DashboardPage;
  dashboardUrl: () => Promise<string>;
  tasks: Map<string, string>;
}

export const test = base.extend<{ world: World }>({
  world: async ({ page }, use) => {
    const project = await Project.create();
    let url: string | undefined;
    await use({
      project,
      dashboard: new DashboardPage(page),
      dashboardUrl: async () => (url ??= await project.startDashboard()),
      tasks: new Map(),
    });
    await project.dispose();
  },
});

export const { Given, When, Then } = createBdd(test);
