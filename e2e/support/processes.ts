import { execFile, type ChildProcess } from 'node:child_process';
import { setTimeout as sleep } from 'node:timers/promises';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

// projectVariable is set to the folder of a project in the environment of
// every command that the project runs. A process inherits it, so it marks also
// the processes that the suite holds no handle to.
export const projectVariable = 'E2E_PROJECT';

interface Running {
  pid: number;
  ppid: number;
  command: string;
}

// running lists the processes of the machine, each with its command line and,
// where ps can read it, its environment.
async function running(): Promise<Running[]> {
  const { stdout } = await execFileAsync('ps', ['axeww', '-o', 'pid=,ppid=,command='], { maxBuffer: 1 << 28 });
  return [...stdout.matchAll(/^\s*(\d+)\s+(\d+)\s+(.*)$/gm)].map(([, pid, ppid, command]) => ({ pid: Number(pid), ppid: Number(ppid), command }));
}

// processesOf are the processes whose command line or environment names dir,
// those that roots names, and all their descendants. The descendants matter
// because macOS does not show the environment of a system binary such as sh.
async function processesOf(dir: string, roots: number[]): Promise<Running[]> {
  const all = await running();
  const found = new Set(all.filter((p) => roots.includes(p.pid) || p.command.includes(dir)));
  // A set also visits what is added to it during the loop.
  for (const parent of found) {
    for (const p of all) if (p.ppid === parent.pid) found.add(p);
  }
  return [...found];
}

// endProcesses kills every process of the project in dir, with those that held
// names, and waits until none is left. It fails at deadline, a time in
// milliseconds, and names the processes that still run.
export async function endProcesses(dir: string, held: ChildProcess[], deadline: number): Promise<void> {
  for (;;) {
    const roots = held.filter((c) => c.exitCode === null && c.signalCode === null).map((c) => c.pid!);
    const found = await processesOf(dir, roots);
    if (found.length === 0) return;
    if (Date.now() >= deadline) {
      throw new Error(`processes of the project still run:\n${found.map((p) => `${p.pid} ${p.command.slice(0, 200)}`).join('\n')}`);
    }
    for (const { pid } of found) {
      try {
        process.kill(pid, 'SIGKILL');
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error;
      }
    }
    await sleep(20);
  }
}
