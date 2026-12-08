import { execFile } from 'node:child_process';
import { copyFile, mkdtemp, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { exists, repoRoot } from './paths.ts';

const execFileAsync = promisify(execFile);

// shellOutsideGit is the environment without the GIT_ variables, which a git
// hook sets and which would turn a command in a clone back to this repository.
export function shellOutsideGit(base: NodeJS.ProcessEnv = process.env): NodeJS.ProcessEnv {
  return Object.fromEntries(Object.entries(base).filter(([name]) => !name.startsWith('GIT_')));
}

// isolatedGitEnv is base with no GIT_ variable, no git configuration of the
// machine, and an author of its own.
export function isolatedGitEnv(base: NodeJS.ProcessEnv = process.env): NodeJS.ProcessEnv {
  return {
    ...shellOutsideGit(base),
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_AUTHOR_NAME: 'acs e2e',
    GIT_COMMITTER_NAME: 'acs e2e',
    GIT_AUTHOR_EMAIL: 'acs@e2e',
    GIT_COMMITTER_EMAIL: 'acs@e2e',
  };
}

// gitText runs git in dir, with the isolated environment, and returns its
// trimmed output.
export async function gitText(dir: string, ...args: string[]): Promise<string> {
  return (await execFileAsync('git', ['-C', dir, ...args], { env: isolatedGitEnv() })).stdout.trim();
}

// gitIn runs git in dir, with an author of its own.
export async function gitIn(dir: string, ...args: string[]): Promise<string> {
  const author = ['-c', 'user.name=e2e', '-c', 'user.email=e2e@example.invalid', '-c', 'commit.gpgsign=false'];
  const { stdout } = await execFileAsync('git', [...author, ...args], { cwd: dir, env: shellOutsideGit() });
  return stdout;
}

// gitWithInput runs git in dir, with an author of its own, and writes input to
// its standard input. It returns the trimmed output.
export async function gitWithInput(dir: string, input: string, ...args: string[]): Promise<string> {
  const author = ['-c', 'user.name=e2e', '-c', 'user.email=e2e@example.invalid', '-c', 'commit.gpgsign=false'];
  return await new Promise((resolve, reject) => {
    const child = execFile('git', [...author, ...args], { cwd: dir, env: shellOutsideGit() }, (error, stdout) => (error ? reject(error) : resolve(stdout.trim())));
    child.stdin!.end(input);
  });
}

// cloneRepository makes a repository in a temporary directory, with the current
// commit of this repository checked out. It borrows the objects of this
// repository and copies none. It does not use `git clone --shared`, which git
// ignores for a shallow source, such as a CI checkout.
export async function cloneRepository(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), 'acs-e2e-clone-'));
  const [gitDir, head] = (await gitIn(repoRoot, 'rev-parse', '--path-format=absolute', '--git-common-dir', 'HEAD')).split('\n');
  await gitIn(repoRoot, 'init', '--quiet', dir);
  await writeFile(join(dir, '.git', 'objects', 'info', 'alternates'), `${join(gitDir, 'objects')}\n`);
  // A shallow source lists in this file the commits whose parents it lacks.
  if (await exists(join(gitDir, 'shallow'))) {
    await copyFile(join(gitDir, 'shallow'), join(dir, '.git', 'shallow'));
  }
  await gitIn(dir, 'reset', '--quiet', '--hard', head);
  return dir;
}
