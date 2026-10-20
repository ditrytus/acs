import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { appendFile, cp, mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { acsBinary, supportDir } from './paths.ts';

const execFileAsync = promisify(execFile);

export interface CliResult {
  stdout: string;
  stderr: string;
}

export const projectName = 'e2e';
export const projectEmoji = '🧭';

// The statuses a scenario can ask for, each with the moves that lead there
// from the initial status of the delivery workflow. A move names the status
// it ends in.
const pathTo: Record<string, string[]> = {
  draft: [],
  new: ['new'],
  'in-development': ['new', 'in-development'],
  review: ['new', 'in-development', 'review'],
  done: ['new', 'in-development', 'review', 'done'],
  parked: ['parked'],
  dropped: ['dropped'],
};

export interface TaskOptions {
  type?: string;
  priority?: number;
  labels?: string[];
  body?: string;
  blockedBy?: string[];
  after?: string[];
  stackedOn?: string;
}

export interface TaskShown {
  status: string;
  priority?: number;
  history?: { summary: string }[];
}

// Project is a fixture project in a temporary directory, driven by the
// development build of acs as the human.
export class Project {
  private dashboardProcess?: ChildProcess;

  private constructor(readonly dir: string) {}

  static async create(): Promise<Project> {
    const dir = await mkdtemp(join(tmpdir(), 'acs-e2e-'));
    const project = new Project(dir);
    await project.acs('init', '--name', projectName, '--prefix', 'E', '--profile', join(supportDir, 'profile.yaml'));
    await cp(join(supportDir, 'profile.yaml'), join(dir, 'profile.yaml'));
    for (const sub of ['checks', 'triggers', 'agents']) {
      await cp(join(supportDir, sub), join(dir, sub), { recursive: true });
    }
    await appendFile(join(dir, 'acs.yaml'), `emoji: ${projectEmoji}\n`);
    return project;
  }

  // env is the shell of a human: no agent, no task, no harness session.
  // An agent is the human's shell plus the actor and the task it works on.
  private env(actor?: { agent: string; task: string }): NodeJS.ProcessEnv {
    const env: NodeJS.ProcessEnv = { ...process.env, ACS_BACKEND: 'none' };
    for (const name of Object.keys(env)) {
      if (name.startsWith('ACS_') && name !== 'ACS_BACKEND') delete env[name];
      if (name === 'CLAUDECODE' || name.startsWith('CLAUDE_CODE_')) delete env[name];
    }
    if (actor) {
      env.ACS_AGENT = actor.agent;
      env.ACS_TASK = actor.task;
    }
    return env;
  }

  async acs(...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env() });
  }

  // acsAs runs acs as an agent of the given type, working on one task.
  async acsAs(agent: string, task: string, ...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env({ agent, task }) });
  }

  // createTask records a task and returns its id.
  async createTask(title: string, options: TaskOptions = {}): Promise<string> {
    const args = ['create', '--title', title, '--type', options.type ?? 'feature'];
    if (options.priority !== undefined) args.push('--priority', String(options.priority));
    for (const label of options.labels ?? []) args.push('--label', label);
    if (options.body !== undefined) args.push('--body', options.body);
    if (options.blockedBy?.length) args.push('--blocked-by', options.blockedBy.join(','));
    if (options.after?.length) args.push('--after', options.after.join(','));
    if (options.stackedOn) args.push('--stacked-on', options.stackedOn);
    const { stdout } = await this.acs(...args);
    return stdout.split(/\s+/)[0];
  }

  // moveToStatus moves a task of the delivery workflow along the shortest
  // path of moves from draft to the status. With force, the moves skip the
  // validators, so that a task can leave draft while its blockers are open.
  async moveToStatus(id: string, status: string, options: { force?: boolean } = {}): Promise<void> {
    const steps = pathTo[status];
    if (!steps) throw new Error(`no path to status ${status}`);
    for (const to of steps) await this.acs('move', id, to, ...(options.force ? ['--force'] : []));
  }

  // show is `acs show` of a task, read as JSON.
  async show(id: string): Promise<TaskShown> {
    const { stdout } = await this.acs('show', id, '-o', 'json');
    return JSON.parse(stdout);
  }

  // summaries are the lines of a task's history, oldest first, as `acs show`
  // prints them.
  async summaries(id: string): Promise<string[]> {
    return ((await this.show(id)).history ?? []).map((entry) => entry.summary);
  }

  // startDashboard serves the project on a free port and returns its URL.
  async startDashboard(): Promise<string> {
    const port = await freePort();
    const child = spawn(acsBinary, ['-C', this.dir, 'dashboard', '--port', String(port), '--no-reexec'], {
      env: this.env(),
      stdio: ['ignore', 'pipe', 'ignore'],
    });
    this.dashboardProcess = child;
    const url = await new Promise<string>((resolve, reject) => {
      child.once('error', reject);
      child.once('exit', (code) => reject(new Error(`acs dashboard exited with ${code}`)));
      child.stdout!.once('data', (chunk: Buffer) => resolve(chunk.toString().trim()));
    });
    return url;
  }

  async dispose(): Promise<void> {
    this.dashboardProcess?.removeAllListeners('exit');
    this.dashboardProcess?.kill();
    await rm(this.dir, { recursive: true, force: true });
  }
}

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as { port: number };
      server.close(() => resolve(port));
    });
  });
}
