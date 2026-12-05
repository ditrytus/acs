import { execFileSync } from 'node:child_process';
import { nextAcsBinary, nextAcsVersion, repoRoot } from './paths.ts';

// Builds the development binary, its replacement, the fake cmux and the fake OTLP receiver once per run. A development build refuses
// every board that is not a fixture, so no scenario can touch a real project.
export default function globalSetup(): void {
  execFileSync('make', ['build'], { cwd: repoRoot, stdio: 'inherit' });
  execFileSync('make', ['build', `BIN=${nextAcsBinary}`, `VERSION=${nextAcsVersion}`], { cwd: repoRoot, stdio: 'inherit' });
  execFileSync('make', ['bin/checkqueue', 'bin/fake-cmux'], { cwd: repoRoot, stdio: 'inherit' });
  execFileSync('go', ['build', '-o', 'bin/fake-otlp', './e2e/support/fake-otlp'], { cwd: repoRoot, stdio: 'inherit' });
}
