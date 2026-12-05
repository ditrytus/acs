import { access } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));

export const repoRoot = join(here, '..', '..');
export const acsBinary = join(repoRoot, 'bin', 'acs');
export const supportDir = here;
export const checkQueueBinary = join(repoRoot, 'bin', 'checkqueue');
// A second development build that differs only in its version, to replace the first.
export const nextAcsBinary = join(repoRoot, 'bin', 'acs-next');
export const nextAcsVersion = 'e2e-next-build';
export const fakeOtlpBinary = join(repoRoot, 'bin', 'fake-otlp');
export const fakeCmuxBinary = join(repoRoot, 'bin', 'fake-cmux');
export const e2eDir = join(here, '..');
// Stand-ins for go and golangci-lint that write each call to a file.
export const recordedToolsDir = join(here, 'recorded-tools');

// exists reports whether there is a file or a directory at path.
export async function exists(path: string): Promise<boolean> {
  return access(path).then(() => true, () => false);
}
