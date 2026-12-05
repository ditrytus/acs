import { chmod, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

// The link of the PR that the fake gh answers for.
export const prLink = 'https://github.com/o/r/pull/7';

// writeFakeGh writes a gh with the script into a folder of the project, and
// returns the folder, to put first on the PATH of what calls gh.
export async function writeFakeGh(projectDir: string, script: string): Promise<string> {
  const bin = join(projectDir, 'fake-gh');
  await mkdir(bin);
  await writeFile(join(bin, 'gh'), script);
  await chmod(join(bin, 'gh'), 0o755);
  return bin;
}
