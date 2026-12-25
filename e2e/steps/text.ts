import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';
import { parseCommandList, readBinaryCommands } from '../support/ci.ts';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import type { CliOutcome } from '../support/project.ts';

const outcomes = new WeakMap<World, CliOutcome>();

// refusable notes where the log ends, then runs a command and keeps its
// outcome.
async function refusable(world: World, run: () => Promise<CliOutcome>): Promise<void> {
  world.noted.set('sequence', String(await world.project.lastSequence()));
  outcomes.set(world, await run());
}

// asAgent runs a command on the task named title as its developer.
async function asAgent(world: World, command: string, title: string, ...args: string[]): Promise<void> {
  const id = world.tasks.get(title)!;
  await refusable(world, () => world.project.acsAsOutcome('developer', id, command, id, ...args));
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

Given('a task {string} that waits for an answer and has an assumption of the developer', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'in-development');
  world.remember(title, id);
  await world.project.acsAs('developer', id, 'assume', id, 'a default');
  await world.project.acsAs('developer', id, 'ask', id, 'which one?');
  const assumed = (await world.project.history(id)).find((event) => event.type.endsWith('item.opened'))!;
  world.noted.set('assumption', assumed.sequence);
});

// dashCommands are the arguments of the commands that the dash outlines run,
// by the name that the feature file gives each one.
const dashCommands: Record<string, (world: World, text: string) => string[]> = {
  'a move with a note': (world, text) => ['move', world.current, 'review', '--note', text],
  'a create with a body': (_, text) => ['create', '--title', 'Another', '--type', 'feature', '--body', text],
  'an edit with a body': (world, text) => ['edit', world.current, '--body', text],
  'an approval with a note': (world, text) => ['approve', world.current, '--note', text],
  'an answer': (world, text) => ['answer', world.current, text],
  'a rejection': (world, text) => ['reject', world.current, world.noted.get('assumption')!, text],
  'a withdrawal': (world, text) => ['withdraw', world.current, world.noted.get('assumption')!, text],
};

When(
  /^(an agent|the developer|the human) runs (a move with a note|a create with a body|an edit with a body|an approval with a note|an answer|a rejection|a withdrawal) with the text "([^"]*)"$/,
  async ({ world }, actor: string, command: string, text: string) => {
    const args = dashCommands[command](world, text);
    await refusable(world, () =>
      actor === 'the human' ? world.project.acsOutcome(...args) : world.project.acsAsOutcome('developer', world.current, ...args),
    );
  },
);

When('an agent moves {string} to {word} with a note that is the lone path of that file', async ({ world }, title: string, status: string) => {
  const id = world.tasks.get(title)!;
  await world.project.acsAs('developer', id, 'move', id, status, '--note', world.noted.get('file')!);
});

Then('the move is recorded with that note', async ({ world }) => {
  const moves = (await world.project.summaries(world.current)).filter((summary) => summary.includes(' moved '));
  expect(moves.at(-1)).toContain(world.noted.get('file')!);
});

Then('the command is refused and says that the text is {string}', async ({ world }, text: string) => {
  const outcome = outcomes.get(world)!;
  expect(outcome.code).not.toBe(0);
  expect(outcome.stderr.trim()).toMatch(new RegExp(`^acs \\w+: the text is "${text}"$`));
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

type Command = Awaited<ReturnType<typeof readBinaryCommands>>[number];

/** commandHelp is the command list as the latest "asks acs for its command list" printed it. */
export const commandHelp = new WeakMap<World, string>();

const commandLists = new WeakMap<World, Command[]>();

function flagsOf(world: World, name: string): string[] {
  const command = commandLists.get(world)!.find((c) => c.name === name);
  expect(command, `acs ${name} in the command list`).toBeDefined();
  return command!.flags.map((flag) => flag.replace(/^-+/, ''));
}

// acceptedFlags asks a command, and each of its sub-commands, for its flags.
async function acceptedFlags(world: World, command: string[]): Promise<string[]> {
  // A hook takes no flag: it records its argument as the name of an event.
  if (command[0] === 'hook') return [];
  const { stderr } = await world.project.acsOutcome(...command, '-h');
  const subcommands = stderr.match(/is not a known sub-command \(known: ([^)]+)\)/)?.[1];
  if (subcommands) {
    const flags = await Promise.all(subcommands.split(', ').map((sub) => acceptedFlags(world, [...command, sub])));
    return flags.flat();
  }
  expect(stderr, `acs ${command.join(' ')} -h`).toContain(`Usage of acs ${command.join(' ')}:`);
  return [...stderr.matchAll(/^ {2}-([\w-]+)/gm)].map((match) => match[1]!);
}

When('the human asks acs for its command list', async ({ world }) => {
  const { stderr } = await world.project.acsOutcome('help');
  commandHelp.set(world, stderr);
  commandLists.set(world, parseCommandList(stderr));
});

Then('the line of {string} names the flag {string}', async ({ world }, command: string, flag: string) => {
  expect(flagsOf(world, command)).toContain(flag);
});

Then(
  'the line of {string} names the flags {string}, {string}, {string} and {string}',
  async ({ world }, command: string, first: string, second: string, third: string, fourth: string) => {
    expect(flagsOf(world, command)).toEqual(expect.arrayContaining([first, second, third, fourth]));
  },
);

Then('the line of {string} says that the command takes several task types', async ({ world }, name: string) => {
  const command = commandLists.get(world)!.find((c) => c.name === name);
  expect(command?.usage, `the line of acs ${name} in the command list`).toBe('[TASK-TYPE...]');
});

Then('the line of each command names every flag that the command accepts', async ({ world }) => {
  const missing: string[] = [];
  for (const { name } of commandLists.get(world)!) {
    const listed = flagsOf(world, name);
    for (const flag of await acceptedFlags(world, [name])) {
      if (!listed.includes(flag)) missing.push(`${name} -${flag}`);
    }
  }
  expect(missing).toEqual([]);
});
