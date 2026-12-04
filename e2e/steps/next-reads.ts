import { Given, When, Then, createTaskIn, idOf } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';

const BURST = 20;

const LIST = '/api/tasks';

async function openDashboard(world: World): Promise<void> {
  await world.next.open(await world.dashboardUrl());
  await world.next.waitForBoard();
}

async function writeNotes(world: World, id: string, count: number): Promise<void> {
  await Promise.all(Array.from({ length: count }, (_, n) => world.project.acs('note', id, `note ${n + 1}`)));
}

// burst writes on the board while the page waits for the answers to its reads
// of paths, and lets them go when the page has heard of every event.
async function burst(world: World, paths: string[], events: number, write: () => Promise<void>): Promise<void> {
  await world.next.countReads();
  await world.next.holdReads(paths);
  const heard = await world.next.framesHeard();
  await write();
  await world.next.expectFramesHeard(heard + events);
  await world.next.releaseReads();
}

Given('the new dashboard is open with a task {string} in new', async ({ world }, title: string) => {
  await world.project.addParkFromNew();
  await createTaskIn(world, title, 'new');
  await openDashboard(world);
});

Given('the new dashboard is open and the answer to the list of tasks is held back', async ({ world }) => {
  await createTaskIn(world, 'Noted', 'new');
  await openDashboard(world);
  await world.next.countReads();
  await world.next.holdReads([LIST]);
  await writeNotes(world, world.current, 1);
  await world.next.expectReads(LIST, 1);
});

Given('the new dashboard is open and one answer to the list of tasks never arrives', async ({ world }) => {
  await createTaskIn(world, 'Noted', 'new');
  await world.next.installClock();
  await world.next.timeLimitsFollowClock();
  await openDashboard(world);
  await world.next.countReads();
  await world.next.loseOneListAnswer();
  await writeNotes(world, world.current, 1);
  await world.next.expectReads(LIST, 1);
});

When('{int} notes are written on the board at once', async ({ world }, count: number) => {
  await createTaskIn(world, 'Noted', 'new');
  await world.next.waitForBoard();
  await burst(world, [LIST], count, () => writeNotes(world, world.current, count));
});

When('{string} gets {int} notes at once, and then moves to parked', async ({ world }, title: string, count: number) => {
  const id = idOf(world, title);
  await burst(world, [LIST], count + 1, async () => {
    await writeNotes(world, id, count);
    await world.project.acs('move', id, 'parked');
  });
});

When('{string} gets {int} notes at once while the answers about it are held back', async ({ world }, title: string, count: number) => {
  const id = idOf(world, title);
  await burst(world, [`${LIST}/${id}`, '/api/needs-you'], count, () => writeNotes(world, id, count));
});

When('a note is written on the board', async ({ world }) => {
  const heard = await world.next.framesHeard();
  await writeNotes(world, world.current, 1);
  await world.next.expectFramesHeard(heard + 1);
});

When('the limit of a read passes', async ({ world }) => {
  await world.next.passReadLimit();
});

When('the limit of a read passes and a note is written on the board', async ({ world }) => {
  await world.next.passReadLimit();
  await world.next.expectState('lost');
  await world.next.expectNoMoreReads(LIST, 1);
  await writeNotes(world, world.current, 1);
});

Then('the page asks for the list of tasks at most {int} times', async ({ world }, times: number) => {
  await world.next.expectReadsUpTo(LIST, times);
});

Then('the page asks for the project at most {int} times', async ({ world }, times: number) => {
  await world.next.expectReadsUpTo('/api/project', times);
});

Then('the page asks for the task {string} at most {int} times', async ({ world }, title: string, times: number) => {
  await world.next.expectReadsUpTo(`${LIST}/${idOf(world, title)}`, times);
});

Then('the page asks for what waits for the human at most {int} times', async ({ world }, times: number) => {
  await world.next.expectReadsUpTo('/api/needs-you', times);
});

Then('the page does not ask for the list of tasks again until the held answer arrives', async ({ world }) => {
  await world.next.expectNoMoreReads(LIST, 1);
  await world.next.releaseReads();
  await world.next.expectReads(LIST, 2);
});

Then('the page asks for the list of tasks again', async ({ world }) => {
  await world.next.expectReadAgain(LIST, 2);
});

Then('the list shows {string} in parked', async ({ world }, title: string) => {
  await world.next.expectStatus(idOf(world, title), 'parked');
});

Given('the new dashboard is open with the tasks {string} and {string}', async ({ world }, first: string, second: string) => {
  for (const title of [first, second]) await createTaskIn(world, title, 'new');
  await openDashboard(world);
});

Given('the human has opened {string}, and the answer about it is held back', async ({ world }, title: string) => {
  const path = `${LIST}/${idOf(world, title)}`;
  await world.next.countReads();
  await world.next.holdReads([path]);
  await world.nextDetail.open(idOf(world, title));
  await world.next.expectReads(path, 1);
});

When('the human opens {string} while the list of tasks is held back', async ({ world }, title: string) => {
  await world.next.holdReads([LIST]);
  await world.nextDetail.open(idOf(world, title));
});

When('the answer about {string} arrives', async ({ world }, title: string) => {
  await world.next.releaseReads([`${LIST}/${idOf(world, title)}`]);
});

Then('the page asks for the task {string} once', async ({ world }, title: string) => {
  await world.next.expectOneRead(`${LIST}/${idOf(world, title)}`);
});

Then('the page does not ask for the list of tasks', async ({ world }) => {
  await world.next.expectNoMoreReads(LIST, 0);
});
