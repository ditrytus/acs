import { execFile } from 'node:child_process';
import { mkdtemp } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { repoRoot } from './paths.ts';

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

// gitIn runs git in dir, with an author of its own.
export async function gitIn(dir: string, ...args: string[]): Promise<string> {
  const author = ['-c', 'user.name=e2e', '-c', 'user.email=e2e@example.invalid', '-c', 'commit.gpgsign=false'];
  const { stdout } = await execFileAsync('git', [...author, ...args], { cwd: dir, env: shellOutsideGit() });
  return stdout;
}

// cloneRepository clones the current commit of this repository into a
// temporary directory.
export async function cloneRepository(): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), 'acs-e2e-clone-'));
  await gitIn(repoRoot, 'clone', '--quiet', repoRoot, dir);
  return dir;
}
