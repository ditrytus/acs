import { execFile } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { promisify } from 'node:util';
import { join } from 'node:path';
import { parse } from 'yaml';
import { acsBinary, repoRoot } from './paths.ts';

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
export const requiredJobs = ['fast', 'e2e', 'race'];

/** publicOnly is the one condition that a job can have: it runs only while the repository is public. */
export const publicOnly = 'github.event.repository.private == false';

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

/** readCIPage returns the page on CI of the manual. */
export function readCIPage(): Promise<string> {
  return readFile(join(repoRoot, 'docs', 'ci.md'), 'utf8');
}

/** readManualPage returns the text of one page of the manual, such as `durability`. */
export function readManualPage(name: string): Promise<string> {
  return readFile(join(repoRoot, 'docs', `${name}.md`), 'utf8');
}

/**
 * targetsOf returns the targets that `make name` runs and that have work of
 * their own: a recipe line that does not call `$(MAKE)`, or nothing else to
 * run. It follows prerequisites and `$(MAKE)` in recipes. A prerequisite that
 * is a variable is a file that the build needs, not a target.
 */
export function targetsOf(makefile: string, name: string): string[] {
  const rules = parseRules(makefile);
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

interface Rule {
  children: string[];
  works: boolean;
  recipe: string[];
}

function parseRules(makefile: string): Map<string, Rule> {
  const rules = new Map<string, Rule>();
  let current: Rule | undefined;
  for (const line of makefile.replace(/\\\n/g, ' ').split('\n')) {
    if (line.startsWith('\t')) {
      const call = /\$\(MAKE\)(.*)$/.exec(line);
      if (call) current?.children.push(...targetNames(call[1]));
      else if (current) current.works = true;
      current?.recipe.push(line);
      continue;
    }
    const rule = /^([A-Za-z][\w-]*)\s*:(?![:=])(.*)$/.exec(line);
    if (rule) {
      current = rules.get(rule[1]) ?? { children: [], works: false, recipe: [] };
      current.children.push(...targetNames(rule[2]));
      rules.set(rule[1], current);
    } else if (line.trim() !== '' && !line.startsWith('#')) {
      current = undefined;
    }
  }
  return rules;
}

/** targetsWithRecipe returns the targets of the Makefile that have a recipe line which matches the pattern. */
export function targetsWithRecipe(makefile: string, pattern: RegExp): string[] {
  return [...parseRules(makefile)].filter(([, rule]) => rule.recipe.some((line) => pattern.test(line))).map(([name]) => name);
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
    makeTargetsOf(job).forEach((target) => run.add(target));
  }
  return run;
}

/**
 * makeTargetsOf returns the make targets that the steps of a job run on every
 * event: it leaves out a step with `continue-on-error`, a step with a
 * condition of its own, and a line with `|`.
 */
export function makeTargetsOf(job: Job): Set<string> {
  const run = new Set<string>();
  for (const step of job.steps ?? []) {
    if (step['continue-on-error'] || step.if !== undefined) continue;
    for (const line of (step.run ?? '').split('\n').filter((l) => !l.includes('|'))) {
      for (const call of line.matchAll(/(?:^|&&|;)[ \t]*make[ \t]+([^;&]*)/g)) {
        targetNames(call[1]).forEach((target) => run.add(target));
      }
    }
  }
  return run;
}

/** readsSecret reports whether any part of the workflow names the secrets. */
export function readsSecret(workflow: Workflow): boolean {
  return /\bsecrets\b/.test(JSON.stringify(workflow));
}

/** sectionOf returns the text of the `## ` section of a page whose heading is `heading`. */
export function sectionOf(page: string, heading: string): string {
  const parts = page.split(/^## /m);
  const found = parts.find((part) => part.startsWith(heading + '\n'));
  if (!found) throw new Error(`no section ${heading}`);
  return found;
}

/** namesWord reports whether text holds name as a whole word: no character of a flag or command name touches it. */
export function namesWord(text: string, name: string): boolean {
  const escaped = name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(`(^|[^A-Za-z0-9-])${escaped}($|[^A-Za-z0-9-])`).test(text);
}

/** readBinaryCommands returns each command of `acs help` with the flags and the text of its usage line. */
export async function readBinaryCommands(): Promise<{ name: string; flags: string[]; usage: string }[]> {
  const { stdout, stderr } = await promisify(execFile)(acsBinary, ['help'], { cwd: repoRoot });
  return parseCommandList(stdout + stderr);
}

/** parseCommandList returns each command of the engine in the output of `acs help`. */
export function parseCommandList(output: string): { name: string; flags: string[]; usage: string }[] {
  const lines = output.split('\n');
  const found: { name: string; flags: string[]; usage: string }[] = [];
  for (const line of lines.slice(lines.indexOf('Commands:') + 1)) {
    if (line === '' || !line.startsWith(' ')) break;
    const usage = line.match(/^\s+acs (\S+)(.*)$/);
    const head = line.match(/^ {2}(\S+)\s/);
    if (usage) {
      const flags = [...usage[2].matchAll(/(?:^|[\s[(|])(--?[A-Za-z][A-Za-z-]*)/g)].map((m) => m[1]);
      const command = found.find((c) => c.name === usage[1]);
      command?.flags.push(...flags);
      if (command) command.usage = usage[2].trim();
    } else if (head) found.push({ name: head[1], flags: [], usage: '' });
  }
  if (found.length === 0) throw new Error('no command in the output of acs help');
  if (!found.some((c) => c.flags.length > 0)) throw new Error('no flag in the usage lines of acs help');
  return found;
}
