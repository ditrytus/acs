import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { parse } from 'yaml';
import { repoRoot } from './paths.ts';

export interface Job {
  if?: string;
  'continue-on-error'?: boolean | string;
  permissions?: string | Record<string, string>;
  secrets?: unknown;
  steps?: { run?: string; if?: string; 'continue-on-error'?: boolean | string }[];
}

export interface Workflow {
  on: unknown;
  permissions?: string | Record<string, string>;
  jobs: Record<string, Job>;
}

export async function readWorkflow(): Promise<Workflow> {
  return parse(await readFile(join(repoRoot, '.github', 'workflows', 'ci.yml'), 'utf8')) as Workflow;
}

export function readMakefile(): Promise<string> {
  return readFile(join(repoRoot, 'Makefile'), 'utf8');
}

// targetsOf returns the targets that `make name` runs and that run no other
// target: through prerequisites and through `$(MAKE)` in recipes. A
// prerequisite that is a variable is a file the build needs, not a target.
export function targetsOf(makefile: string, name: string): string[] {
  const rules = new Map<string, string[]>();
  let current: string[] | undefined;
  for (const line of makefile.replace(/\\\n/g, ' ').split('\n')) {
    if (line.startsWith('\t')) {
      const call = /\$\(MAKE\)(.*)$/.exec(line);
      if (call) current?.push(...targetNames(call[1]));
      continue;
    }
    const rule = /^([A-Za-z][\w-]*)\s*:(?![:=])(.*)$/.exec(line);
    if (rule) {
      current = rules.get(rule[1]) ?? [];
      current.push(...targetNames(rule[2]));
      rules.set(rule[1], current);
    } else if (line.trim() !== '' && !line.startsWith('#')) {
      current = undefined;
    }
  }
  const found = new Set<string>();
  const walk = (target: string) => {
    const children = rules.get(target);
    if (!children) throw new Error(`the Makefile has no target ${target}`);
    if (children.length === 0) found.add(target);
    children.forEach(walk);
  };
  walk(name);
  return [...found].sort();
}

function targetNames(words: string): string[] {
  return words.split(/\s+/).filter((word) => /^[A-Za-z][\w-]*$/.test(word));
}

// requiredTargets returns the make targets that the steps of the jobs run, with
// no step and no job whose failure the workflow lets pass.
export function requiredTargets(workflow: Workflow): Set<string> {
  const run = new Set<string>();
  for (const job of Object.values(workflow.jobs)) {
    if (job['continue-on-error']) continue;
    for (const step of job.steps ?? []) {
      if (step['continue-on-error']) continue;
      for (const call of (step.run ?? '').matchAll(/(?:^|&&|;)[ \t]*make[ \t]+([^;&|\n]*)/gm)) {
        targetNames(call[1]).forEach((target) => run.add(target));
      }
    }
  }
  return run;
}
