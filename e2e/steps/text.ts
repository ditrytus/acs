import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import type { CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// asAgent runs a command on the task named title as its developer, and notes
// where the log ended before the command.
async function asAgent(world: World, command: string, title: string, ...args: string[]): Promise<void> {
  const id = world.tasks.get(title)!;
  world.noted.set('sequence', String(await world.project.lastSequence()));
  outcomes.set(world, await world.project.acsAsOutcome('developer', id, command, id, ...args));
}

const missingPath = (world: World) => join(world.project.dir, 'missing.md');

Given('a file that exists', async ({ world }) => {
  const file = join(world.project.dir, 'note.md');
  await writeFile(file, 'the content of the file\n');
  world.noted.set('file', file);
});

When('an agent runs {word} on {string} with the text {string}', async ({ world }, command: string, title: string, text: string) => {
  await asAgent(world, command, title, text);
});

When('an agent writes a note on {string} whose text is the path of that file', async ({ world }, title: string) => {
  await asAgent(world, 'note', title, world.noted.get('file')!);
});

When('an agent writes a note on {string} from standard input with the text {string}', async ({ world }, title: string, text: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAsWithInput('developer', id, text, 'note', id, '--file', '-');
});

When('an agent writes the note {string} on {string}', async ({ world }, text: string, title: string) => {
  await asAgent(world, 'note', title, text);
  expect(outcomes.get(world)!.stderr).toBe('');
});

When('an agent writes a note on {string} whose text is a path that does not exist', async ({ world }, title: string) => {
  await asAgent(world, 'note', title, missingPath(world));
  expect(outcomes.get(world)!.stderr).toBe('');
});

const expectRefusal = (world: World, message: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr).toContain(message);
};

Then('the command is refused and says how to read standard input', async ({ world }) => {
  expectRefusal(world, 'the text is "-": to read standard input, write --file -');
});

Then("the command is refused and says how to record the file's content", async ({ world }) => {
  expectRefusal(world, "the text is the path of a file: to record the file's content, write --file PATH");
});

Then('the log has no new event', async ({ world }) => {
  expect(String(await world.project.lastSequence())).toBe(world.noted.get('sequence'));
});

Then('acs show says the task has the three notes', async ({ world }) => {
  const notes = (await world.project.summaries(world.current)).filter((summary) => summary.includes(' noted on '));
  expect(notes).toHaveLength(3);
  for (const [index, text] of ['from a pipe', 'a - b', missingPath(world)].entries()) expect(notes[index]).toContain(text);
});
