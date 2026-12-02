import { execFile, type ChildProcess } from 'node:child_process';
import { setTimeout as sleep } from 'node:timers/promises';
import { promisify } from 'node:util';

const execFileAsync = promisify(execFile);

// projectVariable is set to the folder of a project in the environment of
// every command that the project runs. A process inherits it, so it marks also
// the processes that the suite holds no handle to.
export const projectVariable = 'E2E_PROJECT';

export interface Running {
  pid: number;
  ppid: number;
  command: string;
}

// psTable is the output of ps for the columns, with a header and one line for
// each process of the machine. With environment, the command column ends with
// the environment of the process, where ps can read it.
export async function psTable(columns: string, environment = false): Promise<string> {
  const { stdout } = await execFileAsync('ps', [environment ? 'axeww' : 'axww', '-o', columns], { maxBuffer: 1 << 28 });
  return stdout;
}

// descendants are the rows whose pid is in roots, or whose parent is such a
// row, or the parent of that one, and so on.
export function descendants<T extends { pid: number; ppid: number }>(rows: T[], roots: Iterable<number>): T[] {
  const found = new Set(roots);
  for (let size = 0; size < found.size; ) {
    size = found.size;
    for (const row of rows) if (found.has(row.ppid)) found.add(row.pid);
  }
  return rows.filter((row) => found.has(row.pid));
}

// processesOf are the processes of the project in dir: those whose environment
// holds the project's marker, those whose pid is in roots, and their
// descendants. The descendants matter because macOS does not show the
// environment of a system binary such as sh.
export async function processesOf(dir: string, roots: number[]): Promise<Running[]> {
  const rows = [...(await psTable('pid=,ppid=,command=', true)).matchAll(/^\s*(\d+)\s+(\d+)\s+(.*)$/gm)].map(
    ([, pid, ppid, command]): Running => ({ pid: Number(pid), ppid: Number(ppid), command }),
  );
  const marker = new RegExp(`(^| )${projectVariable}=${dir.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}( |$)`);
  const marked = rows.filter((row) => roots.includes(row.pid) || marker.test(row.command));
  return descendants(rows, marked.map((row) => row.pid)).filter((row) => row.pid !== process.pid);
}

function ended(child: ChildProcess): boolean {
  return child.exitCode !== null || child.signalCode !== null;
}

// endProcesses kills every process of the project in dir, including the
// processes in held, and waits until none is left. It returns the processes
// that still run when the time deadline, in milliseconds, has passed.
export async function endProcesses(dir: string, held: ChildProcess[], deadline: number): Promise<Running[]> {
  for (;;) {
    const roots = held.filter((child) => !ended(child));
    const found = await processesOf(dir, roots.map((child) => child.pid!));
    if (found.length === 0) return [];
    if (Date.now() >= deadline) return found;
    for (const { pid } of found) {
      try {
        process.kill(pid, 'SIGKILL');
      } catch {
        // The process ended, or it is not ours to end: the next pass says which.
      }
    }
    const exits = roots.map((child) => new Promise<void>((resolve) => (ended(child) ? resolve() : child.once('exit', () => resolve()))));
    await Promise.race([Promise.all(exits), sleep(Math.max(0, deadline - Date.now()))]);
    // Nothing else can have started under a held process that had no child.
    if (found.every((row) => roots.some((child) => child.pid === row.pid)) && roots.every(ended)) return [];
    await sleep(20);
  }
}
