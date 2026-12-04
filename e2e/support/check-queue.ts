import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { chmod, copyFile, mkdir, mkdtemp, readFile, realpath, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { checkQueueBinary, exists, repoRoot } from './paths.ts';

const execFileAsync = promisify(execFile);

// The stand-in for each tool of the Makefile. A tool that runs tests notes
// that it started, with the queue as it sees it, and waits until the
// scenario lets the check of its worktree end. Every other tool does nothing.
const standIn = `#!/bin/sh
case "$(basename "$0") $1" in
"go test") if [ -n "$CLAUDECODE" ]; then stage=claude-code; else stage=unit; fi ;;
"npx playwright") stage=scenarios ;;
*) exit 0 ;;
esac
{ echo "== $STAND_IN_NAME $stage"; "$STAND_IN_QUEUE" show; ls "$ACS_CHECK_QUEUE_DIR"; } >"$STAND_IN_ROOT/$STAND_IN_NAME.$stage"
echo "$STAND_IN_NAME $stage" >>"$STAND_IN_ROOT/tests"
while [ ! -e "$STAND_IN_ROOT/$STAND_IN_NAME.end" ]; do sleep 0.05; done
`;

// Check is a run of make check: its process, what it printed until now, and
// its exit code when it ends.
export interface Check {
  child: ChildProcess;
  output: string;
  ended: Promise<number | null>;
}

// CheckQueue is the queue of one scenario, kept in a folder of its own. Its
// worktrees are folders that hold the repository's own Makefile.
export class CheckQueue {
  readonly checks = new Map<string, Check>();
  answer = '';

  private constructor(readonly root: string) {}

  static async create(): Promise<CheckQueue> {
    const queue = new CheckQueue(await realpath(await mkdtemp(join(tmpdir(), 'acs-e2e-queue-'))));
    await mkdir(join(queue.root, 'tools'));
    for (const tool of ['go', 'gofmt', 'golangci-lint', 'npm', 'npx']) {
      const path = join(queue.root, 'tools', tool);
      await writeFile(path, standIn);
      await chmod(path, 0o755);
    }
    return queue;
  }

  private async worktree(name: string): Promise<string> {
    const dir = join(this.root, name);
    if (await exists(dir)) return dir;
    await mkdir(join(dir, 'bin'), { recursive: true });
    await mkdir(join(dir, 'e2e', 'node_modules'), { recursive: true });
    await copyFile(join(repoRoot, 'Makefile'), join(dir, 'Makefile'));
    await copyFile(checkQueueBinary, join(dir, 'bin', 'checkqueue'));
    await writeFile(join(dir, 'e2e', 'package-lock.json'), '{}');
    await writeFile(join(dir, 'e2e', 'node_modules', '.setup'), '');
    return dir;
  }

  // env is the environment of a shell for the worktree name. It has no
  // variable of the make, the check or the queue that runs the suite.
  private env(name: string): NodeJS.ProcessEnv {
    const env: NodeJS.ProcessEnv = { ...process.env };
    for (const key of Object.keys(env)) {
      if (key.startsWith('ACS_') || key.startsWith('MAKE') || key === 'MFLAGS' || key === 'CLAUDECODE') delete env[key];
    }
    env.PATH = `${join(this.root, 'tools')}:${env.PATH}`;
    env.ACS_CHECK_QUEUE_DIR = join(this.root, 'queue');
    env.ACS_CHECK_QUEUE_EVERY = '200ms';
    env.STAND_IN_ROOT = this.root;
    env.STAND_IN_NAME = name;
    env.STAND_IN_QUEUE = checkQueueBinary;
    return env;
  }

  // start starts make check in the worktree name and does not wait for it.
  async start(name: string): Promise<Check> {
    const dir = await this.worktree(name);
    const child = spawn('make', ['check'], { cwd: dir, env: this.env(name), detached: true, stdio: ['ignore', 'pipe', 'pipe'] });
    const check: Check = { child, output: '', ended: new Promise((resolve) => child.on('close', resolve)) };
    for (const stream of [child.stdout!, child.stderr!]) stream.on('data', (data) => (check.output += data));
    this.checks.set(name, check);
    return check;
  }

  // tests returns one line, "worktree stage", for each run of tests until
  // now, in order.
  async tests(): Promise<string[]> {
    const text = await readFile(join(this.root, 'tests'), 'utf8').catch(() => '');
    return text.split('\n').filter(Boolean);
  }

  // seen returns the queue as the tests of a stage saw it when they started.
  async seen(name: string, stage: string): Promise<string> {
    return readFile(join(this.root, `${name}.${stage}`), 'utf8');
  }

  // release lets the tests of the worktree name end.
  async release(name: string): Promise<void> {
    await writeFile(join(this.root, `${name}.end`), '');
  }

  // kill kills every process of the check of name, as a lost terminal would.
  kill(name: string): void {
    const { child } = this.checks.get(name)!;
    try {
      process.kill(-child.pid!, 'SIGKILL');
    } catch (error) {
      if ((error as NodeJS.ErrnoException).code !== 'ESRCH') throw error;
    }
  }

  // show returns what make check-queue prints in the worktree name.
  async show(name: string): Promise<string> {
    const { stdout } = await execFileAsync('make', ['--no-print-directory', '-s', 'check-queue'], { cwd: await this.worktree(name), env: this.env(name) });
    return stdout;
  }

  // dispose kills each check and removes the folders of the scenario.
  async dispose(): Promise<void> {
    for (const name of this.checks.keys()) this.kill(name);
    await Promise.all([...this.checks.values()].map((check) => check.ended));
    await rm(this.root, { recursive: true, force: true, maxRetries: 5 });
  }
}
