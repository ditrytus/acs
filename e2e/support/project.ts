import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { appendFile, chmod, cp, mkdir, mkdtemp, readFile, realpath, rm, writeFile } from 'node:fs/promises';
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

// A FakeCmux is the state and the call log of the fake cmux that a scenario
// puts first on PATH; see fake-cmux.mjs.
export interface FakeCmux {
  workspaces: FakeWorkspace[];
  groups: { ref: string; name: string; members: string[] }[];
}

export interface FakeWorkspace {
  ref: string;
  title: string;
  description: string;
  cwd: string;
  surfaces: { ref: string; title: string; command: string; selected: boolean; screen: string }[];
}

export interface TaskShown {
  status: string;
  emoji?: string;
  priority?: number;
  history?: { summary: string }[];
}

// Project is a fixture project in a temporary directory, driven by the
// development build of acs as the human.
export class Project {
  private dashboardProcess?: ChildProcess;
  private processes: ChildProcess[] = [];
  private cmux?: { bin: string; state: string; log: string };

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
    if (this.cmux) {
      env.ACS_BACKEND = 'cmux';
      env.PATH = `${this.cmux.bin}:${process.env.PATH}`;
      env.CMUX_FAKE_STATE = this.cmux.state;
      env.CMUX_FAKE_LOG = this.cmux.log;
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

  // useFakeCmux makes every later command of this project run on the cmux
  // backend, with the fake cmux first on PATH and a workspace group for the
  // project already in it.
  async useFakeCmux(): Promise<void> {
    const bin = join(this.dir, '.fake-cmux');
    await mkdir(bin);
    const script = join(bin, 'cmux');
    await writeFile(script, `#!/bin/sh\nexec ${join(supportDir, 'fake-cmux.sh')} "$@"\n`);
    await chmod(script, 0o755);
    const state = join(bin, 'state.json');
    const group = { ref: 'workspace_group:900', name: projectName, members: [] };
    await writeFile(state, JSON.stringify({ next: 1, workspaces: [], groups: [group], surfaces: {} }));
    this.cmux = { bin, state, log: join(bin, 'calls.log') };
    await writeFile(this.cmux.log, '');
  }

  // fakeCmux is what the fake cmux holds now.
  async fakeCmux(): Promise<FakeCmux> {
    return JSON.parse(await readFile(this.cmux!.state, 'utf8'));
  }

  // cmuxCalls are the invocations of cmux so far, each as its arguments.
  async cmuxCalls(): Promise<string[][]> {
    const text = await readFile(this.cmux!.log, 'utf8');
    return text.split('\n').filter(Boolean).map((line) => JSON.parse(line));
  }

  // realDir is the directory of the project with its symbolic links resolved,
  // as acs records it.
  realDir(): Promise<string> {
    return realpath(this.dir);
  }

  // recordHook sends a hook event of a harness session of agent on a task,
  // as the harness does. pid is the harness process of the session.
  private async recordHook(kind: string, event: string, agent: string, task: string, pid: number, extra: object = {}): Promise<void> {
    const sessionId = `session-${agent}-${task}`;
    const child = spawn(acsBinary, ['-C', this.dir, 'hook', kind], {
      env: {
        ...this.env({ agent, task }),
        ACS_BOARD: this.dir,
        ACS_HARNESS_PID: String(pid),
        CLAUDECODE: '1',
        CLAUDE_CODE_SESSION_ID: sessionId,
      },
      stdio: ['pipe', 'ignore', 'ignore'],
    });
    child.stdin!.end(JSON.stringify({ session_id: sessionId, hook_event_name: event, ...extra }));
    await new Promise<void>((resolve) => child.once('exit', () => resolve()));
  }

  // recordSessionStart sends the SessionStart hook of a session of agent on
  // a task, whose harness process is pid.
  recordSessionStart(agent: string, task: string, pid: number): Promise<void> {
    return this.recordHook('session-start', 'SessionStart', agent, task, pid, { source: 'startup' });
  }

  // recordTurnStart sends the hook of a turn that the session of agent on a
  // task starts with the text prompt.
  recordTurnStart(agent: string, task: string, prompt: string): Promise<void> {
    return this.recordHook('turn-start', 'UserPromptSubmit', agent, task, 0, { prompt });
  }

  // confirmWake waits for a message that is typed into a cmux tab, and then
  // starts the turn of the session of agent on the task that the message
  // would start. It stops when finished says so.
  async confirmWake(agent: string, task: string, finished: () => boolean): Promise<void> {
    while (!finished()) {
      const sends = (await this.cmuxCalls()).filter(([command]) => command === 'send');
      if (sends.length > 0) {
        await this.recordTurnStart(agent, task, sends[0].at(-1)!.replace(/\\n$/, ''));
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // confirmStart waits for a tab to open in cmux after the first count tabs,
  // and then sends the SessionStart hook of the session of agent on the task
  // that the tab runs. It stops when finished says so.
  async confirmStart(agent: string, task: string, count: number, finished: () => boolean): Promise<void> {
    while (!finished()) {
      const opened = (await this.cmuxCalls()).filter(([command]) => command === 'rename-tab').length;
      if (opened > count) {
        await this.recordSessionStart(agent, task, this.runProcess());
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // tabsOpened is how many tabs acs has opened in cmux so far.
  async tabsOpened(): Promise<number> {
    return (await this.cmuxCalls()).filter(([command]) => command === 'rename-tab').length;
  }

  // editFakeCmux changes what the fake cmux holds, to set up a state that
  // cmux itself would not make.
  async editFakeCmux(change: (state: FakeCmux) => void): Promise<void> {
    const state = await this.fakeCmux();
    change(state);
    await writeFile(this.cmux!.state, JSON.stringify(state));
  }

  // runProcess starts a process that lives until the project is disposed of,
  // or until killProcess ends it, and returns its pid.
  runProcess(): number {
    const child = spawn('sleep', ['3600'], { stdio: 'ignore' });
    this.processes.push(child);
    return child.pid!;
  }

  // killProcess ends the process with pid, and waits until it is gone.
  async killProcess(pid: number): Promise<void> {
    const child = this.processes.find((c) => c.pid === pid)!;
    const exited = new Promise<void>((resolve) => child.once('exit', () => resolve()));
    child.kill('SIGKILL');
    await exited;
  }

  // createTask records a task and returns its id.
  async createTask(title: string, options: TaskOptions = {}): Promise<string> {
    const args = ['create', '--title', title, '--type', options.type ?? (this.cmux ? 'session' : 'feature')];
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
    let current = (await this.show(id)).status;
    for (const to of steps) {
      if (to === current) continue;
      await this.acs('move', id, to, ...(options.force ? ['--force'] : []));
      current = to;
    }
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
    for (const child of this.processes) child.kill('SIGKILL');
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
