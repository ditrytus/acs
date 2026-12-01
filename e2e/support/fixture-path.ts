import { accessSync, constants, statSync } from 'node:fs';
import { delimiter, isAbsolute, join } from 'node:path';

// The commands that the processes of a fixture run by name, and that must stay
// on its PATH.
const needed = ['sh', 'git'];

// fixturePath is the PATH of the processes of a fixture, made from path, the
// PATH of the suite: its folders that hold no cmux. A fixture puts its fake
// cmux before them, so a process that outlives the fake finds no cmux at all.
// It fails when a command that the fixture needs is only in a folder with a
// cmux.
export function fixturePath(path: string): string {
  // A relative entry can come to hold a cmux, with the folder of the process.
  const kept = path.split(delimiter).filter((folder) => isAbsolute(folder) && !holds(folder, 'cmux'));
  for (const name of needed) {
    if (!kept.some((folder) => holds(folder, name))) {
      throw new Error(`a fixture cannot keep the real cmux from its processes: ${name} is only in a folder of PATH that holds a cmux`);
    }
  }
  return kept.join(delimiter);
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
