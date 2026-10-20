import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));

export const repoRoot = join(here, '..', '..');
export const acsBinary = join(repoRoot, 'bin', 'acs');
export const profilePath = join(here, 'profile.yaml');
export const supportDir = here;
