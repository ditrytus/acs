import type { World } from '../support/fixtures.ts';

// A sent pointer is the text that was typed into the session of an agent.
export interface Pointer {
  agent: string;
  task: string;
  text: string;
}

// sentPointers is what was typed into each cmux tab, with the agent whose tab
// it was.
export async function sentPointers(world: World): Promise<{ agent: string; text: string }[]> {
  return (await typed(world)).map(({ agent, text }) => ({ agent, text }));
}

async function typed(world: World): Promise<Pointer[]> {
  const sends = (await world.project.cmuxCalls()).filter(([command]) => command === 'send');
  const { workspaces } = await world.project.fakeCmux();
  const out: Pointer[] = [];
  for (const call of sends) {
    const ref = call[call.indexOf('--surface') + 1];
    for (const workspace of workspaces) {
      const surface = workspace.surfaces.find((s) => s.ref === ref);
      if (!surface) continue;
      const task = /[A-Z]+-\d+/.exec(workspace.title)?.[0] ?? '';
      out.push({ agent: surface.title, task, text: call.at(-1)! });
    }
  }
  return out;
}

// confirmingPointers runs command. While it runs, each text that is typed into
// a session starts a turn of that session, as a real session would.
export async function confirmingPointers<T>(world: World, command: () => Promise<T>): Promise<T> {
  let seen = (await typed(world)).length;
  let finished = false;
  const pending = command().finally(() => (finished = true));
  const confirm = async () => {
    while (!finished) {
      const all = await typed(world);
      for (const pointer of all.slice(seen)) await world.project.recordTurnStart(pointer.agent, pointer.task, pointer.text);
      seen = all.length;
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  };
  const [result] = await Promise.all([pending, confirm()]);
  return result;
}
