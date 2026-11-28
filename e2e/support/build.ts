import { execFileSync } from 'node:child_process';
import { nextAcsBinary, nextAcsVersion, repoRoot } from './paths.ts';

// Builds the development binary, its replacement and the fake OTLP receiver once per run. A development build refuses
// every board that is not a fixture, so no scenario can touch a real project.
export default function globalSetup(): void {
  execFileSync('make', ['build'], { cwd: repoRoot, stdio: 'inherit' });
  const version = `-X github.com/ditrytus/acs/internal/version.Version=${nextAcsVersion}`;
  execFileSync('go', ['build', '-ldflags', version, '-o', nextAcsBinary, './cmd/acs'], { cwd: repoRoot, stdio: 'inherit' });
  execFileSync('go', ['build', '-o', 'bin/fake-otlp', './e2e/support/fake-otlp'], { cwd: repoRoot, stdio: 'inherit' });
}
