import { Given, When, Then } from '../support/fixtures.ts';

Given(
  'a task {string} in {word} that is blocked by {string}',
  async ({ world }, title: string, status: string, blocker: string) => {
    const id = await world.project.createTask(title, { blockedBy: [world.tasks.get(blocker)!] });
    await world.project.moveToStatus(id, status, { force: true });
    world.remember(title, id);
  },
);

Given('a task {string} in draft that finishes after {string}', async ({ world }, title: string, earlier: string) => {
  world.remember(title, await world.project.createTask(title, { after: [world.tasks.get(earlier)!] }));
});

Given('a task {string} in draft stacked on {string}', async ({ world }, title: string, base: string) => {
  world.remember(title, await world.project.createTask(title, { stackedOn: world.tasks.get(base)! }));
});

Given(
  'a task {string} with the label {word} that is blocked by {string}',
  async ({ world }, title: string, label: string, blocker: string) => {
    world.remember(title, await world.project.createTask(title, { labels: [label], blockedBy: [world.tasks.get(blocker)!] }));
  },
);

When('the human opens the dashboard with view set to {word}', async ({ world }, view: string) => {
  await world.dashboard.open(await world.dashboardUrl(), { view });
});

When('the human switches the view to {word}', async ({ world }, view: string) => {
  await world.dependencyView.switchTo(view);
});

Given('a task {string} in {word} that blocks {string}', async ({ world }, title: string, status: string, blocked: string) => {
  const id = await world.project.createTask(title);
  await world.project.acs('edit', world.tasks.get(blocked)!, '--add-blocker', id);
  world.remember(title, id);
  await world.later(() => world.project.moveToStatus(id, status, { force: true }));
});

When('the human clicks {word} on the finished control', async ({ world }, button: string) => {
  await world.dependencyView.clickFinished(button);
});

When('the human sets the finished control to {int}', async ({ world }, hops: number) => {
  await world.dependencyView.setFinished(hops);
});

When('the human opens the dashboard with finished set to {word}', async ({ world }, finished: string) => {
  await world.dashboard.open(await world.dashboardUrl(), { finished });
});

Then('the finished control shows {word}', async ({ world }, value: string) => {
  await world.dependencyView.expectFinishedShows(value);
});

Then('the address carries finished set to {word}', async ({ world }, value: string) => {
  world.dependencyView.expectAddressFinished(value);
});

Then('the header has the finished control', async ({ world }) => {
  await world.dependencyView.expectFinishedControlOffered(true);
});

Then('the header has no finished control', async ({ world }) => {
  await world.dependencyView.expectFinishedControlOffered(false);
});

Then('the chips of {string} and {string} are shown muted', async ({ world }, a: string, b: string) => {
  await world.dependencyView.expectMuted(world.tasks.get(a)!);
  await world.dependencyView.expectMuted(world.tasks.get(b)!);
});

Then(/^no chip is shown for ("[^"]+"(?:, "[^"]+")* or "[^"]+")$/, async ({ world }, list: string) => {
  for (const [, title] of list.matchAll(/"([^"]+)"/g)) await world.dependencyView.expectNotShown(world.tasks.get(title)!);
});

When('the human filters the labels to {word}', async ({ world }, label: string) => {
  const [name, value] = label.split('=');
  await world.dependencyView.filterLabels(name, value);
});

When('the human creates a task {string} blocked by {string} with the CLI', async ({ world }, title: string, blocker: string) => {
  world.remember(title, await world.project.createTask(title, { blockedBy: [world.tasks.get(blocker)!] }));
});

When('the human releases {string} to new with the CLI', async ({ world }, title: string) => {
  await world.project.acs('move', world.tasks.get(title)!, 'new');
});

Then('the dependency view is shown', async ({ world }) => {
  await world.dependencyView.expectDependencyView();
});

Then('the workflow view is shown', async ({ world }) => {
  await world.dependencyView.expectWorkflowView();
});

Then('no status boxes are drawn', async ({ world }) => {
  await world.dependencyView.expectNoStatusBoxes();
});

Then("the task's chip shows the workflow {string} and the status {string}", async ({ world }, workflow: string, status: string) => {
  await world.dependencyView.expectFlow(world.current, workflow, status);
});

Then('the address carries view set to {word}', async ({ world }, view: string) => {
  world.dependencyView.expectAddressView(view);
});

Then('the chip of {string} is entirely left of the chip of {string}', async ({ world }, left: string, right: string) => {
  await world.dependencyView.expectLeftOf(world.tasks.get(left)!, world.tasks.get(right)!);
});

Then(
  'an arrow leaves the right edge of {string} and lands on the left edge of {string}',
  async ({ world }, from: string, to: string) => {
    await world.dependencyView.expectArrow(world.tasks.get(from)!, 'right', world.tasks.get(to)!, 'left');
  },
);

Then(
  'an arrow leaves the right edge of {string} and lands on the right edge of {string}',
  async ({ world }, from: string, to: string) => {
    await world.dependencyView.expectArrow(world.tasks.get(from)!, 'right', world.tasks.get(to)!, 'right');
  },
);

Then('every arrow is made of horizontal and vertical segments only', async ({ world }) => {
  await world.dependencyView.expectRightAngles();
});

Then('the right edge of {string} is right of the right edge of {string}', async ({ world }, later: string, earlier: string) => {
  await world.dependencyView.expectRightEdgeRightOf(world.tasks.get(later)!, world.tasks.get(earlier)!);
});

Then('the chips of {string}, {string} and {string} are ordered left to right', async ({ world }, a: string, b: string, c: string) => {
  await world.dependencyView.expectOrderedLeftToRight([a, b, c].map((title) => world.tasks.get(title)!));
});

Then('the chip of {string} has the category {word}', async ({ world }, title: string, category: string) => {
  await world.dependencyView.expectCategory(world.tasks.get(title)!, category, false);
});

Then('the chip of {string} has the category {word} and is muted', async ({ world }, title: string, category: string) => {
  await world.dependencyView.expectCategory(world.tasks.get(title)!, category, true);
});

Then('the chip of {string} is shown muted', async ({ world }, title: string) => {
  await world.dependencyView.expectMuted(world.tasks.get(title)!);
});

Then('the chip of {string} is shown', async ({ world }, title: string) => {
  await world.dependencyView.expectShown(world.tasks.get(title)!);
});

Then('no chip is shown for {string}', async ({ world }, title: string) => {
  await world.dependencyView.expectNotShown(world.tasks.get(title)!);
});

Then('no arrow lands on {string}', async ({ world }, title: string) => {
  await world.dependencyView.expectNoArrowTo(world.tasks.get(title)!);
});

Then('no arrow leaves {string}', async ({ world }, title: string) => {
  await world.dependencyView.expectNoArrowFrom(world.tasks.get(title)!);
});

Then("the task's chip shows the status {string} and carries the interrupt badge", async ({ world }, status: string) => {
  await world.dependencyView.expectStatusText(world.current, status, 5000);
  await world.dependencyView.expectInterruptBadge(world.current);
});

Then('the arrow from {string} to {string} is highlighted', async ({ world }, from: string, to: string) => {
  await world.dependencyView.expectArrowHighlighted(world.tasks.get(from)!, world.tasks.get(to)!);
});

Then(
  'within two seconds the chip of {string} is shown right of {string} with an arrow between them',
  async ({ world }, later: string, earlier: string) => {
    await world.dependencyView.expectRightOfWithArrow(world.tasks.get(later)!, world.tasks.get(earlier)!, 2000);
  },
);

Then('within two seconds the chip of {string} shows the status {string}', async ({ world }, title: string, status: string) => {
  await world.dependencyView.expectStatusText(world.tasks.get(title)!, status, 2000);
});

Then("within two seconds the new task's chip is shown", async ({ world }) => {
  await world.dependencyView.expectShown(world.current, 2000);
});

Then('the chip of {string} is still highlighted', async ({ world }, title: string) => {
  await world.dashboard.expectSelected(world.tasks.get(title)!);
});

Then("the graph's scroll position is unchanged", async ({ world }) => {
  await world.dependencyView.expectScrollKept();
});

Then('the header has no {string} toggle', async ({ world }, label: string) => {
  await world.dependencyView.expectToggleOffered(label, false);
});

Then('the header has the {string} toggle', async ({ world }, label: string) => {
  await world.dependencyView.expectToggleOffered(label, true);
});

When('the human clears the finished control', async ({ world }) => {
  await world.dependencyView.clearFinished();
});

When('the human leaves the finished control', async ({ world }) => {
  await world.dependencyView.leaveFinished();
});

When('the task {string} changes on the board', async ({ world }, title: string) => {
  await world.project.acs('edit', world.tasks.get(title)!, '--priority', '1');
  await world.dashboard.expectBadge(world.tasks.get(title)!, 'P1');
});

Then('the finished control is empty', async ({ world }) => {
  await world.dependencyView.expectFinishedShows('');
});
