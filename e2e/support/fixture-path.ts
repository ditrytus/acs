import { accessSync, constants, statSync } from 'node:fs';
import { delimiter, isAbsolute, join } from 'node:path';

// The commands that the processes of a fixture run by name, and that must stay
// on its PATH.
const needed = ['sh', 'git'];

const known = new Map<string, string>();

// fixturePath is the PATH of the processes of a fixture, made from suitePath,
// the PATH of the suite: its folders that hold no cmux. A fixture puts its fake
// cmux before them, so a process that outlives the fake finds no cmux at all.
// It fails when a command that the fixture needs is on no folder of suitePath,
// or only on folders that hold a cmux.
export function fixturePath(suitePath: string): string {
  const cached = known.get(suitePath);
  if (cached !== undefined) return cached;
  // A relative entry can come to hold a cmux, with the folder of the process.
  const folders = suitePath.split(delimiter).filter(isAbsolute);
  const kept = folders.filter((folder) => !holds(folder, 'cmux'));
  for (const name of needed) {
    if (kept.some((folder) => holds(folder, name))) continue;
    if (!folders.some((folder) => holds(folder, name))) throw new Error(`a fixture needs ${name}, and no folder of PATH holds it`);
    throw new Error(`a fixture cannot keep the real cmux from its processes: ${name} is only in a folder of PATH that holds a cmux`);
  }
  const path = kept.join(delimiter);
  known.set(suitePath, path);
  return path;
}

function holds(folder: string, name: string): boolean {
  const file = join(folder, name);
  try {
    accessSync(file, constants.X_OK);
    return statSync(file).isFile();
  } catch {
    return false;
  }
}
