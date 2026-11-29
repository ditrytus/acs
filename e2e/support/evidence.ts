import { execFile } from 'node:child_process';
import { writeFile } from 'node:fs/promises';
import { promisify } from 'node:util';
import type { Page, TestInfo } from '@playwright/test';
import type { Project } from './project.ts';

const execFileAsync = promisify(execFile);

// How long the page has to say how far it has drawn.
const pageAnswerLimit = 2000;

// keepDashboardEvidence writes, beside the trace of a failed scenario, what the
// trace does not hold: whether the page and the server still answered, the
// server's output, the project's log, and the machine's browser processes.
export async function keepDashboardEvidence(testInfo: TestInfo, page: Page, project: Project): Promise<void> {
  const [answer, machine, log] = await Promise.all([pageAnswer(page), machineState(), project.boardLog()]);
  const files = {
    'state.txt': `page: ${answer}\ndashboard: ${project.dashboardState()}\n`,
    'dashboard.log': project.dashboardOutput,
    'board.log': log,
    'processes.txt': machine,
  };
  for (const [name, content] of Object.entries(files)) {
    const path = testInfo.outputPath(name);
    await writeFile(path, content);
    await testInfo.attach(name, { path, contentType: 'text/plain' });
  }
}

async function pageAnswer(page: Page): Promise<string> {
  let timer: NodeJS.Timeout | undefined;
  const silent = new Promise<string>((resolve) => {
    timer = setTimeout(() => resolve(`no answer in ${pageAnswerLimit} ms`), pageAnswerLimit);
  });
  const answer = page
    .evaluate(() => {
      const status = document.getElementById('live-status');
      if (!status) return 'answers, with no live status';
      return `answers, stream ${status.dataset.state}, drawn to event ${status.dataset.sequence}`;
    })
    .catch((err: Error) => `cannot be asked: ${err.message}`);
  try {
    return await Promise.race([answer, silent]);
  } finally {
    clearTimeout(timer);
  }
}

// The processes are the ones under this test worker: its browser and the CLI
// commands that still run. A page process that is runnable (R) and has almost no
// CPU time did not get a CPU; one with much CPU time was busy.
async function machineState(): Promise<string> {
  const run = async (command: string, args: string[]) => {
    const { stdout } = await execFileAsync(command, args, { maxBuffer: 16 * 1024 * 1024 });
    return stdout;
  };
  try {
    const [header, ...lines] = (await run('ps', ['-axo', 'pid,ppid,state,%cpu,time,rss,command'])).split('\n');
    const own = new Set([process.pid]);
    const rows = lines.map((line) => ({ line, ids: line.trim().split(/\s+/, 2).map(Number) }));
    for (let size = 0; size < own.size; ) {
      size = own.size;
      for (const { ids } of rows) if (own.has(ids[1])) own.add(ids[0]);
    }
    const kept = rows.filter(({ ids }) => own.has(ids[0])).map(({ line }) => line.slice(0, 200));
    return `${await run('uptime', [])}\n${[header, ...kept].join('\n')}\n`;
  } catch (err) {
    return `could not read the processes: ${(err as Error).message}\n`;
  }
}
