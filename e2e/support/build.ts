import { execFileSync } from 'node:child_process';
import { repoRoot } from './paths.ts';

// Builds the development binary once per run. A development build refuses
// every board that is not a fixture, so no scenario can touch a real project.
export default function globalSetup(): void {
  execFileSync('make', ['build'], { cwd: repoRoot, stdio: 'inherit' });
}
