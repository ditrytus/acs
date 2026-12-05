import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { parse } from 'yaml';
import { repoRoot } from './paths.ts';

/** Step is the part of a workflow step that the scenarios read. */
export interface Step {
  run?: string;
  if?: string;
  'continue-on-error'?: boolean | string;
}

/** Job is the part of a workflow job that the scenarios read. */
export interface Job {
  'runs-on'?: string | string[];
  if?: string;
  'continue-on-error'?: boolean | string;
  permissions?: string | Record<string, string>;
  secrets?: unknown;
  steps?: Step[];
}

/** Workflow is the part of a workflow file that the scenarios read. */
export interface Workflow {
  on: unknown;
  permissions?: string | Record<string, string>;
  jobs: Record<string, Job>;
}

/** requiredJobs are the jobs that a merge is to require, see docs/ci.md. */
export const requiredJobs = ['fast', 'e2e'];

// The one condition that a required job can have.
const publicOnly = 'github.event.repository.private == false';

/** readWorkflow returns the CI workflow of the repository. */
export async function readWorkflow(): Promise<Workflow> {
  return parse(await readFile(join(repoRoot, '.github', 'workflows', 'ci.yml'), 'utf8')) as Workflow;
}

/** readMakefile returns the text of the Makefile of the repository. */
export function readMakefile(): Promise<string> {
  return readFile(join(repoRoot, 'Makefile'), 'utf8');
}

/** readModuleFile returns the module file of the repository. */
export function readModuleFile(): Promise<string> {
  return readFile(join(repoRoot, 'go.mod'), 'utf8');
}

/** readAgentGuide returns the guide for agents of the repository. */
export function readAgentGuide(): Promise<string> {
  return readFile(join(repoRoot, 'AGENTS.md'), 'utf8');
}

/**
 * targetsOf returns the targets that `make name` runs and that have work of
 * their own: a recipe line that does not call `$(MAKE)`, or nothing else to
 * run. It follows prerequisites and `$(MAKE)` in recipes. A prerequisite that
 * is a variable is a file that the build needs, not a target.
 */
export function targetsOf(makefile: string, name: string): string[] {
  const rules = new Map<string, { children: string[]; works: boolean }>();
  let current: { children: string[]; works: boolean } | undefined;
  for (const line of makefile.replace(/\\\n/g, ' ').split('\n')) {
    if (line.startsWith('\t')) {
      const call = /\$\(MAKE\)(.*)$/.exec(line);
      if (call) current?.children.push(...targetNames(call[1]));
      else if (current) current.works = true;
      continue;
    }
    const rule = /^([A-Za-z][\w-]*)\s*:(?![:=])(.*)$/.exec(line);
    if (rule) {
      current = rules.get(rule[1]) ?? { children: [], works: false };
      current.children.push(...targetNames(rule[2]));
      rules.set(rule[1], current);
    } else if (line.trim() !== '' && !line.startsWith('#')) {
      current = undefined;
    }
  }
  const found = new Set<string>();
  const walk = (target: string) => {
    const rule = rules.get(target);
    if (!rule) throw new Error(`the Makefile has no target ${target}`);
    if (rule.works || rule.children.length === 0) found.add(target);
    rule.children.forEach(walk);
  };
  walk(name);
  return [...found].sort();
}

function targetNames(words: string): string[] {
  return words.split(/\s+/).filter((word) => /^[A-Za-z][\w-]*$/.test(word));
}

/**
 * requiredTargets returns the make targets that a merge waits for: those that
 * a step of one of the [requiredJobs] runs on every event. It leaves out a job
 * or a step with `continue-on-error`, a job or a step with a condition of its
 * own, and a line with `|`, because each of these can pass without the target.
 */
export function requiredTargets(workflow: Workflow): Set<string> {
  const run = new Set<string>();
  for (const name of requiredJobs) {
    const job = workflow.jobs[name];
    if (!job || job['continue-on-error'] || (job.if ?? publicOnly) !== publicOnly) continue;
    for (const step of job.steps ?? []) {
      if (step['continue-on-error'] || step.if !== undefined) continue;
      for (const line of (step.run ?? '').split('\n').filter((l) => !l.includes('|'))) {
        for (const call of line.matchAll(/(?:^|&&|;)[ \t]*make[ \t]+([^;&]*)/g)) {
          targetNames(call[1]).forEach((target) => run.add(target));
        }
      }
    }
  }
  return run;
}

/** readsSecret reports whether any part of the workflow names the secrets. */
export function readsSecret(workflow: Workflow): boolean {
  return /\bsecrets\b/.test(JSON.stringify(workflow));
}
