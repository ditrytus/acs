import { chmod, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

// writeAcceptCheck makes script the check of the human's move accept, in the
// project at dir.
export async function writeAcceptCheck(dir: string, script: string): Promise<void> {
  const path = join(dir, 'checks', 'pass.sh');
  await writeFile(path, `#!/bin/sh\n${script}\n`);
  await chmod(path, 0o755);
}

// releaseFile is the file whose presence ends a [slowScript].
export const releaseFile = (dir: string): string => join(dir, 'release');

// slowScript is a check that ends when a step writes the release file. It ends
// by itself too, after 90 seconds or when the project is gone, so that a
// scenario leaves no process.
export const slowScript = (dir: string): string =>
  `i=0; while [ -d '${dir}' ] && [ ! -e '${releaseFile(dir)}' ] && [ $i -lt 900 ]; do sleep 0.1; i=$((i+1)); done`;
