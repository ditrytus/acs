import { chmod, mkdir, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';

// writeScript writes an executable file with the text at path in folder, and
// makes the folders on the way.
export async function writeScript(folder: string, path: string, text: string): Promise<void> {
  const file = join(folder, path);
  await mkdir(dirname(file), { recursive: true });
  await writeFile(file, text);
  await chmod(file, 0o755);
}

// writeRecorder writes an executable file name in folder that appends its
// arguments, one line for each call, to the file calls in folder.
export async function writeRecorder(folder: string, name: string): Promise<void> {
  await writeScript(folder, name, `#!/bin/sh\necho "$@" >> '${join(folder, 'calls')}'\n`);
}
