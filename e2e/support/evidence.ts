import { execFile } from 'node:child_process';
import { writeFile } from 'node:fs/promises';
import { promisify } from 'node:util';
import type { TestInfo } from '@playwright/test';
import type { LivePage } from './live-page.ts';
import type { Project } from './project.ts';

const execFileAsync = promisify(execFile);

// How long the page has to say how far it has drawn.
const pageAnswerLimit = 2000;

// keepDashboardEvidence writes, beside the trace of a failed scenario, what the
// trace does not hold: whether the page and the server still answered, the
// server's output, the project's log, and the processes of this test worker.
export async function keepDashboardEvidence(testInfo: TestInfo, page: LivePage, project: Project): Promise<void> {
  const [answer, processes, log] = await Promise.all([
    page.streamState(pageAnswerLimit),
    workerProcesses(),
    project.boardLog(),
  ]);
  const files = {
    'state.txt': `page: ${answer}\ndashboard: ${project.dashboardState()}\n`,
    'dashboard.log': project.dashboardOutput,
    'board.log': log,
    'processes.txt': processes,
  };
  for (const [name, content] of Object.entries(files)) {
    const path = testInfo.outputPath(name);
    await writeFile(path, content);
    await testInfo.attach(name, { path, contentType: 'text/plain' });
  }
}

// workerProcesses is the machine's load and the processes under this test
// worker: its browser and the CLI commands that still run. The worker's tests
// share the browser, so a renderer of an earlier page can be in the list. A
// renderer that is runnable (R) and has almost no CPU time did not get a CPU;
// one with much CPU time was busy.
async function workerProcesses(): Promise<string> {
  const [load, list] = await Promise.all([
    output('uptime', []),
    output('ps', ['-axo', 'pid,ppid,state,%cpu,time,rss,command']),
  ]);
  return `${load}\n${underThisProcess(list)}\n`;
}

async function output(command: string, args: string[]): Promise<string> {
  try {
    return (await execFileAsync(command, args, { maxBuffer: 16 * 1024 * 1024 })).stdout;
  } catch (err) {
    return `could not run ${command}: ${(err as Error).message}\n`;
  }
}

// underThisProcess keeps the header of a ps list and the lines of this process
// and its descendants.
function underThisProcess(list: string): string {
  const [header, ...lines] = list.split('\n');
  const rows = lines.map((line) => ({ line, ids: line.trim().split(/\s+/, 2).map(Number) }));
  const own = new Set([process.pid]);
  for (let size = 0; size < own.size; ) {
    size = own.size;
    for (const { ids } of rows) if (own.has(ids[1])) own.add(ids[0]);
  }
  const kept = rows.filter(({ ids }) => own.has(ids[0])).map(({ line }) => line.slice(0, 300));
  return [header, ...kept].join('\n');
}
