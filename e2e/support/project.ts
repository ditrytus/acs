import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { acsBinary, profilePath } from './paths.ts';

const execFileAsync = promisify(execFile);

export interface CliResult {
  stdout: string;
  stderr: string;
}

// Project is a fixture project in a temporary directory, driven by the
// development build of acs as the human.
export class Project {
  private dashboardProcess?: ChildProcess;

  private constructor(readonly dir: string) {}

  static async create(): Promise<Project> {
    const dir = await mkdtemp(join(tmpdir(), 'acs-e2e-'));
    const project = new Project(dir);
    await project.acs('init', '--name', 'e2e', '--prefix', 'E', '--profile', profilePath);
    return project;
  }

  // env is the shell of a human: no agent, no task, no harness session.
  private env(): NodeJS.ProcessEnv {
    const env: NodeJS.ProcessEnv = { ...process.env, ACS_BACKEND: 'none' };
    for (const name of Object.keys(env)) {
      if (name.startsWith('ACS_') && name !== 'ACS_BACKEND') delete env[name];
      if (name === 'CLAUDECODE' || name.startsWith('CLAUDE_CODE_')) delete env[name];
    }
    return env;
  }

  async acs(...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env() });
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
