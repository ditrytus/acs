import { expect } from '@playwright/test';
import { existsSync, type Dirent } from 'node:fs';
import { execFile, spawn, type ChildProcess } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { appendFile, chmod, copyFile, cp, mkdir, mkdtemp, readdir, readFile, realpath, rename, rm, symlink, utimes, writeFile } from 'node:fs/promises';
import { createServer, type Server } from 'node:net';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { promisify } from 'node:util';
import { gitIn, shellOutsideGit } from './clone.ts';
import { fixturePath } from './fixture-path.ts';
import { acsBinary, fakeCmuxBinary, fakeOtlpBinary, nextAcsBinary, supportDir } from './paths.ts';
import { endProcesses, projectVariable, type Running } from './processes.ts';

const execFileAsync = promisify(execFile);

export interface CliResult {
  stdout: string;
  stderr: string;
}

// fixtureEpoch is the time of the event that makes a fixture project, a day
// before every day that a scenario names.
export const fixtureEpoch = '2020-01-01T00:00:00Z';

export const projectName = 'e2e';
export const projectEmoji = '🧭';

// The statuses a scenario can ask for, each with the moves that lead there
// from the initial status of the delivery workflow. A move names the status
// it ends in.
// "development" is how a scenario names in-development.
const pathTo: Record<string, string[]> = {
  draft: [],
  development: ['new', 'in-development'],
  new: ['new'],
  proposed: ['proposed'],
  'in-development': ['new', 'in-development'],
  review: ['new', 'in-development', 'review'],
  'in-review': ['new', 'in-development', 'in-review'],
  'human-review': ['new', 'in-development', 'human-review'],
  done: ['new', 'in-development', 'review', 'done'],
  parked: ['parked'],
  dropped: ['dropped'],
  blocked: ['new', 'in-development', 'blocked'],
};

export interface TaskOptions {
  type?: string;
  priority?: number;
  labels?: string[];
  body?: string;
  blockedBy?: string[];
  after?: string[];
  stackedOn?: string;
  /** The fixture's time of the events, an RFC 3339 time. */
  at?: string;
}

// A FakeCmux is the state and the call log of the fake cmux that a scenario
// puts first on PATH; see fake-cmux/main.go.
export interface FakeCmux {
  workspaces: FakeWorkspace[];
  groups: { ref: string; name: string; members: string[] }[];
  failNext?: { command: string; message: string };
  faults?: Record<string, { message: string; done?: boolean }>;
  relistClosed?: boolean;
}

export interface FakeWorkspace {
  ref: string;
  title: string;
  description: string;
  cwd: string;
  surfaces: { ref: string; title: string; command: string; selected: boolean; screen: string }[];
}

// A ReceivedLine is one JSON line of the fake OTLP receiver: a request with
// its headers, or a span that a request carried.
export interface ReceivedSpan {
  kind: 'span';
  trace_id: string;
  span_id: string;
  parent_id: string;
  name: string;
  start: string;
  end: string;
  attributes: Record<string, string | number | boolean | unknown[]>;
  events: { name: string; time: string; attributes: Record<string, unknown> }[];
  links: { trace_id: string; span_id: string; attributes: Record<string, unknown> }[];
  resource: Record<string, unknown>;
}

// A ReceivedLog is one log record that the fake OTLP receiver got.
export interface ReceivedLog {
  kind: 'log';
  trace_id: string;
  span_id: string;
  time: string;
  severity: string;
  body: string;
  attributes: Record<string, string | number | boolean | unknown[]>;
  resource: Record<string, unknown>;
}

export interface ReceivedRequest {
  kind: 'request';
  headers: Record<string, string>;
}

// An EventRecord is one event of the project's log.
export interface EventRecord {
  type: string;
  time: string;
  sequence: string;
  actor?: string;
  data?: Record<string, any>;
}

export interface CliOutcome extends CliResult {
  code: number;
}

// outcomeOf turns a finished command, or its failure, into its exit code and
// output.
export async function outcomeOf(run: Promise<CliResult>): Promise<CliOutcome> {
  try {
    return { ...(await run), code: 0 };
  } catch (error) {
    const failure = error as { code: number; stdout: string; stderr: string };
    return { code: failure.code, stdout: failure.stdout, stderr: failure.stderr };
  }
}

export interface TaskShown {
  status: string;
  emoji?: string;
  priority?: number;
  workdir?: string;
  branch?: string;
  history?: { sequence: number; type: string; summary: string }[];
  sessions?: {
    agent: string;
    ref: string;
    state: string;
    session_id: string;
    turn_origin?: string;
    in_tool?: string;
    subagent?: { in_tool?: string; in_tool_since?: string; last_activity?: string };
    background?: { known: boolean; before_turn?: boolean; work?: { kind: string; id?: string; text?: string; schedule?: string }[] };
  }[];
  links?: Record<string, string>;
  labels?: Record<string, string>;
  transitions?: { name?: string; to: string; restrict?: string[]; on?: string }[];
}

// Project is a fixture project in a temporary directory, driven by the
// development build of acs as the human.
export class Project {
  private dashboardProcess?: ChildProcess;
  // periodicLookOff makes each dashboard that starts later notice a change by
  // the file events alone.
  periodicLookOff = false;
  // suitePath is the PATH of the suite, from which the PATH of each process of
  // the project is derived.
  suitePath = process.env.PATH ?? '';
  // savedState lets the development build write a saved state, BOARD.state,
  // in each command of the project that follows.
  savedState = false;
  private processes: ChildProcess[] = [];
  private output = '';
  private cmux?: { bin: string; state: string; log: string };
  private otelEnv: Record<string, string | undefined> = {};
  private nodeRecorder?: { script: string; log: string };
  private receiver?: { process: ChildProcess; url: string; out: string };

  private constructor(readonly dir: string) {}

  static async create(): Promise<Project> {
    const dir = await mkdtemp(join(tmpdir(), 'acs-e2e-'));
    const project = new Project(dir);
    await project.acsAt(fixtureEpoch, 'init', '--name', projectName, '--prefix', 'E', '--profile', join(supportDir, 'profile.yaml'));
    await cp(join(supportDir, 'profile.yaml'), join(dir, 'profile.yaml'));
    for (const sub of ['checks', 'triggers', 'actions', 'agents']) {
      await cp(join(supportDir, sub), join(dir, sub), { recursive: true });
    }
    await appendFile(join(dir, 'acs.yaml'), `emoji: ${projectEmoji}\n`);
    return project;
  }

  // eventAsksFile is where a command appends how many times its code asked for
  // the raw events of the board.
  get eventAsksFile(): string {
    return join(this.dir, '.state', 'event-asks');
  }

  // readerAsksFile is where the render of the board file and the notices of a
  // command append how many raw events they asked for.
  get readerAsksFile(): string {
    return join(this.dir, '.state', 'reader-asks');
  }

  // checkpointValidatedFile is where a checkpoint appends how many events it
  // validated.
  get checkpointValidatedFile(): string {
    return join(this.dir, '.state', 'checkpoint-validated');
  }

  // initRepository makes the project folder a git repository, with an author
  // that needs no configuration of the machine.
  async initRepository(): Promise<void> {
    await gitIn(this.dir, 'init', '--quiet');
    await gitIn(this.dir, 'config', 'user.name', 'acs e2e');
    await gitIn(this.dir, 'config', 'user.email', 'acs@e2e.invalid');
    await gitIn(this.dir, 'config', 'commit.gpgsign', 'false');
  }

  // hookTraceFile is where a hook appends what it read: the events that it
  // decoded, the reads of a whole log and the asks for raw events.
  get hookTraceFile(): string {
    return join(this.dir, 'hook-trace');
  }

  // commandTraceFile is where each command appends what it read.
  get commandTraceFile(): string {
    return join(this.dir, 'command-trace');
  }

  // env is the shell of a human: no agent, no task, no harness session.
  // An agent is the human's shell plus the actor and the task it works on.
  private env(actor?: { agent: string; task: string }): NodeJS.ProcessEnv {
    const env: NodeJS.ProcessEnv = { ...process.env, ACS_BACKEND: 'none', XDG_STATE_HOME: join(this.dir, '.state'), [projectVariable]: this.dir };
    for (const name of Object.keys(env)) {
      if (name.startsWith('ACS_') && name !== 'ACS_BACKEND') delete env[name];
      if (name === 'CLAUDECODE' || name.startsWith('CLAUDE_CODE_')) delete env[name];
      // The terminal of the human names the real cmux, its socket and its tab.
      if (name.startsWith('CMUX_')) delete env[name];
    }
    for (const name of Object.keys(env)) if (name.startsWith('OTEL_')) delete env[name];
    for (const [name, value] of Object.entries(this.otelEnv)) if (value !== undefined) env[name] = value;
    env.PATH = fixturePath(this.suitePath);
    if (this.savedState) {
      env.ACS_FIXTURE_SAVED_STATE = '1';
      env.ACS_FIXTURE_WITNESS_EVERY = '1s';
      env.ACS_FIXTURE_HOOK_TRACE = this.hookTraceFile;
      env.ACS_FIXTURE_COMMAND_TRACE = this.commandTraceFile;
    }
    env.ACS_FIXTURE_EVENT_ASKS = this.eventAsksFile;
    env.ACS_FIXTURE_READER_ASKS = this.readerAsksFile;
    env.ACS_FIXTURE_CHECKPOINT_VALIDATED = this.checkpointValidatedFile;
    if (this.nodeRecorder) env.NODE_OPTIONS = `--require=${this.nodeRecorder.script}`;
    if (this.cmux) {
      env.ACS_BACKEND = 'cmux';
      env.PATH = `${this.cmux.bin}:${env.PATH}`;
      env.CMUX_FAKE_STATE = this.cmux.state;
      env.CMUX_FAKE_LOG = this.cmux.log;
    }
    if (actor) {
      env.ACS_AGENT = actor.agent;
      env.ACS_TASK = actor.task;
    }
    return env;
  }

  get onFakeCmux(): boolean {
    return this.cmux !== undefined;
  }

  async acs(...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env() });
  }

  // acsOutcome runs acs as the human and reports the exit code instead of
  // throwing on a failure.
  async acsOutcome(...args: string[]): Promise<CliOutcome> {
    return outcomeOf(this.acs(...args));
  }

  // unmarkFixture takes the fixture mark out of acs.yaml.
  async unmarkFixture(): Promise<void> {
    const config = join(this.dir, 'acs.yaml');
    const text = await readFile(config, 'utf8');
    if (!text.includes('fixture: true\n')) throw new Error('acs.yaml of the fixture has no fixture: true');
    await writeFile(config, text.replace('fixture: true\n', ''));
  }

  // acsAt runs acs as the human with the fixture's clock set to time, an
  // RFC 3339 time: the events that the command writes carry that time.
  async acsAt(time: string, ...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: { ...this.env(), ACS_FIXTURE_NOW: time } });
  }

  /** Starts a command that stays open; `dispose` ends it if it still runs. */
  startAs(agent: string, task: string, ...args: string[]): Promise<CliResult> {
    return this.startAsWithEnv({}, agent, task, ...args);
  }

  // startAsWithEnv is startAs with the given variables set.
  startAsWithEnv(exported: Record<string, string>, agent: string, task: string, ...args: string[]): Promise<CliResult> {
    const running = execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: { ...this.env({ agent, task }), ...exported } });
    this.processes.push(running.child);
    return running;
  }

  // start starts a command that stays open, as the human or as an agent type on
  // a task, and gives the way to signal it. A command with a harness session
  // keeps a wait record.
  start(args: string[], actor?: { agent: string; task: string; session?: boolean }): { running: Promise<CliResult>; kill: (signal?: NodeJS.Signals) => void } {
    const env = this.env(actor);
    if (actor?.session) Object.assign(env, this.sessionEnv(actor.agent, actor.task));
    const running = execFileAsync(acsBinary, ['-C', this.dir, ...args], { env });
    this.processes.push(running.child);
    return { running, kill: (signal = 'SIGTERM') => void running.child.kill(signal) };
  }

  // acsAs runs acs as an agent of the given type, working on one task.
  async acsAs(agent: string, task: string, ...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env({ agent, task }) });
  }

  // acsAsWithInput runs acs as an agent of the given type, with input as its
  // standard input.
  async acsAsWithInput(agent: string, task: string, input: string, ...args: string[]): Promise<CliResult> {
    const run = execFileAsync(acsBinary, ['-C', this.dir, ...args], { env: this.env({ agent, task }) });
    run.child.stdin!.end(input);
    return run;
  }

  private sessionEnv(agent: string, task: string): NodeJS.ProcessEnv {
    return { CLAUDECODE: '1', CLAUDE_CODE_SESSION_ID: this.sessionId(agent, task) };
  }

  // acsAsSession runs acs as an agent of the given type, working on one
  // task, from inside the harness session that recordSessionStart records
  // for it: acs knows the caller's own session and leaves it open.
  async acsAsSession(agent: string, task: string, ...args: string[]): Promise<CliResult> {
    const env = { ...this.env({ agent, task }), ...this.sessionEnv(agent, task) };
    return execFileAsync(acsBinary, ['-C', this.dir, ...args], { env });
  }

  // acsWithEnv runs acs with the given variables set, as a session whose
  // launcher script exports them does.
  async acsWithEnv(exported: Record<string, string>, ...args: string[]): Promise<CliResult> {
    return this.acsWithEnvIn(this.dir, exported, ...args);
  }

  // acsWithEnvIn is acsWithEnv for the project root root, which can be a
  // directory that holds no project.
  async acsWithEnvIn(root: string, exported: Record<string, string>, ...args: string[]): Promise<CliResult> {
    return execFileAsync(acsBinary, ['-C', root, ...args], { env: { ...this.env(), ...exported } });
  }

  // indexSessionOf makes the session index name this board for the harness
  // session of agent on a task, which has no record on the board.
  async indexSessionOf(agent: string, task: string): Promise<void> {
    const index = join(this.dir, '.state', 'acs', 'sessions');
    await mkdir(index, { recursive: true });
    await writeFile(join(index, this.sessionId(agent, task)), `${this.dir}\n`);
  }

  // acsRestored runs acs as a session that its terminal restored: a harness
  // session of agent on a task, with no acs variable and no -C, in a
  // directory that holds a copy of acs.yaml and no log, as a task worktree
  // does.
  async acsRestored(agent: string, task: string, ...args: string[]): Promise<CliOutcome> {
    return this.runRestored(acsBinary, agent, task, args);
  }

  // acsRestoredWith is acsRestored for a session that has the given variables.
  async acsRestoredWith(exported: Record<string, string>, agent: string, task: string, ...args: string[]): Promise<CliOutcome> {
    return this.runRestored(acsBinary, agent, task, args, exported);
  }

  // nextAcsRestored is acsRestored with the newer binary.
  async nextAcsRestored(agent: string, task: string, ...args: string[]): Promise<CliOutcome> {
    return this.runRestored(nextAcsBinary, agent, task, args);
  }

  private async runRestored(binary: string, agent: string, task: string, args: string[], exported: Record<string, string> = {}): Promise<CliOutcome> {
    const worktree = await mkdtemp(join(tmpdir(), 'acs-e2e-worktree-'));
    this.directories.push(worktree);
    await cp(join(this.dir, 'acs.yaml'), join(worktree, 'acs.yaml'));
    const env = { ...this.env(), ...exported, CLAUDECODE: '1', CLAUDE_CODE_SESSION_ID: this.sessionId(agent, task) };
    return outcomeOf(execFileAsync(binary, args, { env, cwd: worktree }));
  }

  // hookWithNoBoard runs the stop hook of a harness session with no acs
  // variable and no -C, in a directory that has no acs.yaml above it.
  async hookWithNoBoard(sessionId: string): Promise<CliOutcome> {
    const folder = await this.makeDirectory('acs-e2e-worktree-');
    const env = { ...this.env(), CLAUDECODE: '1', CLAUDE_CODE_SESSION_ID: sessionId };
    const hook = execFileAsync(acsBinary, ['hook', 'stop'], { env, cwd: folder });
    hook.child.stdin!.end(JSON.stringify({ session_id: sessionId, hook_event_name: 'Stop', cwd: folder }));
    return outcomeOf(hook);
  }

  // makeSendBackCloseSessions makes the send-back of the sessions workflow
  // close the task's sessions before it spawns, and lets the reviewer run it.
  async makeSendBackCloseSessions(): Promise<void> {
    const file = join(this.dir, 'profile.yaml');
    const text = await readFile(file, 'utf8');
    const line = 'send-back: {from: in-review, to: in-development, restrict: [coordinator, human], actions: [agent.spawn]}';
    if (!text.includes(line)) throw new Error('the send-back line of the e2e profile changed');
    await writeFile(file, text.replace(line, 'send-back: {from: in-review, to: in-development, restrict: [reviewer, coordinator, human], actions: [agents.close, agent.spawn]}'));
  }

  // acsAsOutcome runs acs as an agent of the given type and reports the exit
  // code instead of throwing on a failure.
  async acsAsOutcome(agent: string, task: string, ...args: string[]): Promise<CliOutcome> {
    return outcomeOf(this.acsAs(agent, task, ...args));
  }

  // setIdentity gives acs.yaml the project's name and emoji, or no emoji.
  async setIdentity(name: string, emoji?: string): Promise<void> {
    const file = join(this.dir, 'acs.yaml');
    const config = await readFile(file, 'utf8');
    const rest = config.split('\n').filter((line) => line && !line.startsWith('name:') && !line.startsWith('emoji:'));
    const lines = [`name: ${name}`, ...rest, ...(emoji ? [`emoji: ${emoji}`] : [])];
    await writeFile(file, `${lines.join('\n')}\n`);
  }

  // replaceInProfile replaces one text of the fixture's profile.yaml.
  async replaceInProfile(from: string, to: string): Promise<void> {
    const file = join(this.dir, 'profile.yaml');
    const text = await readFile(file, 'utf8');
    if (!text.includes(from)) throw new Error(`the e2e profile has no text ${from}`);
    await writeFile(file, text.replace(from, to));
  }

  // moveProfileToLibrary moves the fixture's profile to the folder lib, with its
  // scripts, and leaves a project profile that extends it.
  async moveProfileToLibrary(): Promise<void> {
    const lib = join(this.dir, 'lib');
    await mkdir(lib);
    await rename(join(this.dir, 'profile.yaml'), join(lib, 'profile.yaml'));
    for (const sub of ['checks', 'triggers', 'actions', 'agents']) await cp(join(this.dir, sub), join(lib, sub), { recursive: true });
    await writeFile(join(this.dir, 'profile.yaml'), 'profile: e2e-lib\nextends: lib/profile.yaml\n');
  }

  // addToProfile adds top-level keys to the fixture's profile.yaml.
  async addToProfile(keys: string): Promise<void> {
    await appendFile(join(this.dir, 'profile.yaml'), `\n${keys}`);
  }

  // addProposedStatus gives the delivery workflow a status the human owns,
  // with a move on to new and a move back to draft that needs a note.
  async addProposedStatus(): Promise<void> {
    const draft = 'draft:             {category: todo,   owner: human,  needs: "Shape it."}';
    await this.replaceInProfile(draft, `${draft}\n      proposed:          {category: todo,   owner: human,  needs: "Agree or send back."}`);
    const release = 'release:    {from: draft, to: new, restrict: human}';
    await this.replaceInProfile(
      release,
      `${release}\n      propose:    {from: draft, to: proposed, restrict: human}\n      accept-proposal: {from: proposed, to: new, restrict: human}\n      send-back-proposal: {from: proposed, to: draft, restrict: human}`,
    );
  }

  // addParkFromNew gives the delivery workflow a move from new to parked.
  async addParkFromNew(): Promise<void> {
    const release = 'release:    {from: draft, to: new, restrict: human}';
    await this.replaceInProfile(release, `${release}\n      park-new:   {from: new, to: parked, restrict: human}`);
  }

  // addHumanReviewStatus gives the delivery workflow the status human-review,
  // which the human owns, with a move from in-development to it. A profile
  // that has the status stays as it is.
  async addHumanReviewStatus(): Promise<void> {
    if ((await readFile(join(this.dir, 'profile.yaml'), 'utf8')).includes('human-review:')) return;
    const parked = 'parked:            {category: frozen, owner: human}';
    await this.replaceInProfile(parked, `${parked}\n      human-review:      {category: active, owner: human}`);
    const block = 'block:      {from: in-development, to: blocked, restrict: [coordinator, human]}';
    await this.replaceInProfile(block, `${block}\n      present:    {from: in-development, to: human-review, restrict: human}`);
  }

  // addReviewMoves gives human-review three moves of the human, in this order:
  // human-sends-back, accept and human-parks. The accept of review gets another
  // name, as two moves of a workflow cannot share one.
  async addReviewMoves(): Promise<void> {
    await this.addHumanReviewStatus();
    await this.replaceInProfile('accept:     {from: review', 'approve:    {from: review');
    const present = 'present:    {from: in-development, to: human-review, restrict: human}';
    await this.replaceInProfile(
      present,
      `${present}\n      human-sends-back: {from: human-review, to: in-development, restrict: human}\n      accept:     {from: human-review, to: done, restrict: human}\n      human-parks: {from: human-review, to: parked, restrict: human}`,
    );
  }

  // addReviewMove gives human-review one more move of the human, after those of
  // addReviewMoves.
  async addReviewMove(name: string, to: string): Promise<void> {
    const parks = 'human-parks: {from: human-review, to: parked, restrict: human}';
    await this.replaceInProfile(parks, `${parks}\n      ${name}: {from: human-review, to: ${to}, restrict: human}`);
  }

  // listShortcuts gives a status of the delivery workflow its shortcuts. The
  // delivery workflow comes first in the profile, so its status is the first of
  // that name.
  async listShortcuts(status: string, names: string[]): Promise<void> {
    const profile = await readFile(join(this.dir, 'profile.yaml'), 'utf8');
    const line = profile.match(new RegExp(`^ +${status}: +\\{.*\\}$`, 'm'))?.[0];
    if (!line) throw new Error(`the e2e profile has no line for the status ${status}`);
    await this.replaceInProfile(line, line.replace(/\}$/, `, shortcuts: [${names.join(', ')}]}`));
  }

  // letReviewerSendBack lets the reviewer do the send-back of the delivery
  // workflow, which only the human does by default.
  async letReviewerSendBack(): Promise<void> {
    const line = 'send-back:  {from: review, to: in-development, restrict: human}';
    await this.replaceInProfile(line, line.replace('restrict: human', 'restrict: [reviewer, human]'));
  }

  // validateHandOver makes the hand-over of the delivery workflow validate
  // with the given validator.
  async validateHandOver(validator: string): Promise<void> {
    const file = join(this.dir, 'profile.yaml');
    const text = await readFile(file, 'utf8');
    const line = 'hand-over:  {from: in-development, to: review, restrict: [developer, human]}';
    if (!text.includes(line)) throw new Error('the hand-over line of the e2e profile changed');
    await writeFile(file, text.replace(line, line.replace('}', `, validate: [${validator}]}`)));
  }

  // useFakeCmux makes every later command of this project run on the cmux
  // backend, with the fake cmux first on PATH and a workspace group for the
  // project already in it.
  async useFakeCmux(): Promise<void> {
    const bin = join(this.dir, '.fake-cmux');
    await mkdir(bin);
    await symlink(fakeCmuxBinary, join(bin, 'cmux'));
    const state = join(bin, 'state.json');
    const group = { ref: 'workspace_group:900', name: projectName, members: [] };
    await writeFile(state, JSON.stringify({ next: 1, workspaces: [], groups: [group], surfaces: {} }));
    this.cmux = { bin, state, log: join(bin, 'calls.log') };
    await writeFile(this.cmux.log, '');
  }

  // runAsCmux runs command as an automation rule of cmux does: by /bin/sh,
  // from /, with a short PATH and in no tab. documented is the path of cmux
  // that the command names; the fake takes its place.
  async runAsCmux(command: string, documented: string): Promise<void> {
    const { bin, state, log } = this.cmux!;
    const env = { HOME: process.env.HOME, PATH: '/usr/bin:/bin:/usr/sbin:/sbin', CMUX_FAKE_STATE: state, CMUX_FAKE_LOG: log };
    expect(command).toContain(documented);
    const running = execFileAsync('/bin/sh', ['-c', command.replaceAll(documented, `'${join(bin, 'cmux')}'`)], { cwd: '/', env });
    this.processes.push(running.child);
    await running;
  }

  // tabEnv is the environment of the shell of a cmux tab: the human's, with
  // acs on its PATH.
  private tabEnv(): NodeJS.ProcessEnv {
    const env = this.withFakeOpener(this.env());
    return { ...env, PATH: `${env.PATH}:${dirname(acsBinary)}` };
  }

  // runTab runs the command of a tab that ends by itself.
  async runTab(command: string): Promise<CliResult> {
    const running = execFileAsync('/bin/sh', ['-c', command], { env: this.tabEnv() });
    this.processes.push(running.child);
    return running;
  }

  // serveTab runs the command of the tab of a dashboard and returns the
  // address that the dashboard prints.
  async serveTab(command: string): Promise<string> {
    const last = ' && sh ';
    expect(command).toContain(last);
    // exec leaves the dashboard as the one process, which dispose can end.
    return this.spawnDashboard(['/bin/sh', '-c', command.replace(last, ' && exec sh ')], this.tabEnv());
  }

  // recordNodeStarts makes each node process that a later command of this
  // project starts, directly or not, write its arguments to a file.
  async recordNodeStarts(): Promise<void> {
    const script = join(this.dir, '.node-starts.cjs');
    const log = join(this.dir, '.node-starts.log');
    const append = `require('node:fs').appendFileSync(${JSON.stringify(log)}, JSON.stringify(process.argv) + '\\n');\n`;
    await writeFile(script, append);
    await writeFile(log, '');
    this.nodeRecorder = { script, log };
  }

  // nodeStarts are the arguments of each node process recorded since
  // recordNodeStarts, one line for each.
  async nodeStarts(): Promise<string[]> {
    const text = await readFile(this.nodeRecorder!.log, 'utf8');
    return text.split('\n').filter(Boolean);
  }

  // fakeCmux is what the fake cmux holds now.
  async fakeCmux(): Promise<FakeCmux> {
    return JSON.parse(await readFile(this.cmux!.state, 'utf8'));
  }

  // cmuxCalls are the invocations of cmux so far, each as its arguments.
  async cmuxCalls(): Promise<string[][]> {
    const text = await readFile(this.cmux!.log, 'utf8');
    return text.split('\n').filter(Boolean).map((line) => JSON.parse(line));
  }

  // realDir is the directory of the project with its symbolic links resolved,
  // as acs records it.
  realDir(): Promise<string> {
    return realpath(this.dir);
  }

  // directories are those outside the project that dispose removes.
  private readonly directories: string[] = [];

  // disposeLimit is how long dispose tries to end the processes of the project
  // and to remove its folder, in milliseconds.
  disposeLimit = 5_000;

  // pinned are the folders whose mode keepFile changed.
  private readonly pinned: string[] = [];

  // keepFile makes a file of the project that nothing can remove: its folder
  // gets mode until dispose has failed to remove it. The default, 0o555, stops
  // writes; 0o000 also stops a listing. A scenario uses it to see the failure
  // of the cleanup.
  async keepFile(path: string, mode = 0o555): Promise<void> {
    const file = join(this.dir, path);
    const folder = dirname(file);
    await mkdir(folder, { recursive: true });
    await writeFile(file, '');
    this.pinned.push(folder);
    await chmod(folder, mode);
  }

  // makeDirectory makes a temporary folder outside the project that dispose
  // removes.
  async makeDirectory(prefix: string): Promise<string> {
    const folder = await mkdtemp(join(tmpdir(), prefix));
    this.directories.push(folder);
    return folder;
  }

  // rounds counts the sessions started for each agent and task, so that a
  // session started again after the first one has a harness session id of its
  // own.
  private readonly rounds = new Map<string, number>();

  // sessionId is the harness session id of the latest session of agent on a
  // task.
  sessionId(agent: string, task: string): string {
    const key = `${agent}-${task}`;
    const round = this.rounds.get(key) ?? 0;
    return round > 1 ? `session-${key}-${round}` : `session-${key}`;
  }

  // recordHook sends a hook event of a harness session of agent on a task,
  // as the harness does. pid is the harness process of the session.
  // recordHook runs one hook and returns what it prints, its answer to the
  // harness.
  private async recordHook(kind: string, event: string, agent: string, task: string, pid: number, extra: object = {}, exported: Record<string, string> = {}): Promise<string> {
    const key = `${agent}-${task}`;
    const starts = kind === 'session-start' && !('source' in extra && extra.source === 'resume');
    this.rounds.set(key, (this.rounds.get(key) ?? 0) + (starts ? 1 : 0));
    const sessionId = this.sessionId(agent, task);
    // The shell orphans the hook, so that it has no harness among its
    // ancestors, as the hook of a fake session has none; a suite that runs
    // inside a harness session must not make it a nested run.
    const child = spawn('sh', ['-c', 'exec 3<&0; "$@" <&3 3<&- &', 'sh', acsBinary, '-C', this.dir, 'hook', kind], {
      env: {
        ...this.env({ agent, task }),
        ...exported,
        ACS_BOARD: this.dir,
        ACS_HARNESS_PID: String(pid),
        CLAUDECODE: '1',
        CLAUDE_CODE_SESSION_ID: sessionId,
      },
      stdio: ['pipe', 'pipe', 'ignore'],
    });
    child.stdin!.end(JSON.stringify({ session_id: sessionId, hook_event_name: event, ...extra }));
    let answer = '';
    child.stdout!.setEncoding('utf8').on('data', (chunk: string) => (answer += chunk));
    await new Promise<void>((resolve) => child.once('close', () => resolve()));
    return answer;
  }

  // recordSessionStart sends the SessionStart hook of a session of agent on
  // a task, whose harness process is pid.
  recordSessionStart(agent: string, task: string, pid: number, exported: Record<string, string> = {}): Promise<unknown> {
    return this.recordHook('session-start', 'SessionStart', agent, task, pid, { source: 'startup' }, exported);
  }

  // recordSessionResume sends the SessionStart hook of the latest session of
  // agent on a task, resumed under the same harness session id.
  recordSessionResume(agent: string, task: string, pid = 0, exported: Record<string, string> = {}): Promise<unknown> {
    return this.recordHook('session-start', 'SessionStart', agent, task, pid, { source: 'resume' }, exported);
  }

  // emptySessionIndex removes every entry of the session index of the project.
  async emptySessionIndex(): Promise<void> {
    await rm(join(this.dir, '.state', 'acs', 'sessions'), { recursive: true });
  }

  // resumeOutsideAcs starts the harness session of agent on a task again, as a
  // terminal does after a restart: a harness process of its own, in a directory
  // outside the board, with no acs variable in its environment. The process
  // sends the SessionStart hook and lives until the project is disposed of.
  async resumeOutsideAcs(agent: string, task: string): Promise<void> {
    const sessionId = this.sessionId(agent, task);
    const worktree = await this.makeDirectory('acs-e2e-worktree-');
    const harness = join(worktree, 'claude');
    await writeFile(harness, `
      const { spawnSync } = require('node:child_process');
      const { status } = spawnSync(process.argv[2], ['hook', 'session-start'], {
        input: process.argv[3],
        stdio: ['pipe', 'ignore', 'inherit'],
      });
      process.stdout.write(String(status) + '\\n');
      setInterval(() => {}, 60000);
    `);
    const env: NodeJS.ProcessEnv = { ...this.env(), CLAUDECODE: '1', CLAUDE_CODE_SESSION_ID: sessionId };
    delete env.ACS_BACKEND;
    const input = JSON.stringify({ session_id: sessionId, hook_event_name: 'SessionStart', source: 'resume', cwd: worktree });
    const child = spawn(process.execPath, [harness, acsBinary, input], { cwd: worktree, env, stdio: ['ignore', 'pipe', 'inherit'] });
    this.processes.push(child);
    const status = await new Promise<string>((resolve, reject) => {
      child.once('error', reject);
      child.stdout!.once('data', (chunk: Buffer) => resolve(chunk.toString().trim()));
    });
    if (status !== '0') throw new Error(`the SessionStart hook exited with ${status}`);
  }

  // recordTurnStop sends the hook of the end of a turn of the session of
  // agent on a task.
  recordTurnStop(agent: string, task: string, extra: object = {}, exported: Record<string, string> = {}): Promise<unknown> {
    return this.recordHook('stop', 'Stop', agent, task, 0, extra, exported);
  }

  // recordTurnFailure sends the hook of a turn of the session of agent on a
  // task that an API error ends.
  recordTurnFailure(agent: string, task: string): Promise<unknown> {
    return this.recordHook('stop-failure', 'StopFailure', agent, task, 0, { error: 'unknown', last_assistant_message: 'API Error: 400 refused' });
  }

  // recordWaiting sends the hook of a session of agent on a task that waits
  // for a human in its own window.
  recordWaiting(agent: string, task: string): Promise<unknown> {
    return this.recordHook('waiting', 'Notification', agent, task, 0, { notification_type: 'permission_prompt', message: 'waiting' });
  }

  // recordPermissionRequest sends the hook of a session of agent on a task
  // that opens a dialog for the tool.
  recordPermissionRequest(agent: string, task: string, tool: string): Promise<unknown> {
    return this.recordHook('permission-request', 'PermissionRequest', agent, task, 0, { tool_name: tool });
  }

  // recordToolUse sends the hook of a tool call of the session of agent on a
  // task, with the variables that exported adds to the environment of the
  // hook.
  recordToolUse(agent: string, task: string, tool: string, exported: Record<string, string> = {}, toolUseId?: string, subagent?: string): Promise<unknown> {
    return this.recordHook('tool-use', 'PostToolUse', agent, task, 0, { tool_name: tool, tool_use_id: toolUseId, agent_id: subagent }, exported);
  }

  // recordToolStart sends the hook of a tool call that the session of agent on
  // a task starts. subagent is the harness's ID of the subagent that makes the
  // call.
  recordToolStart(agent: string, task: string, tool: string, exported: Record<string, string> = {}, toolUseId?: string, subagent?: string): Promise<unknown> {
    return this.recordHook('tool-start', 'PreToolUse', agent, task, 0, { tool_name: tool, tool_use_id: toolUseId, agent_id: subagent }, exported);
  }

  // recordToolFailure sends the hook of a tool call of the session of agent on
  // a task that ends with an error.
  recordToolFailure(agent: string, task: string, tool: string): Promise<unknown> {
    return this.recordHook('tool-failure', 'PostToolUseFailure', agent, task, 0, { tool_name: tool });
  }

  // refusalOfShellCommand sends the hook of a shell command that the session
  // of agent on a task is about to run, and returns what the hook answers.
  refusalOfShellCommand(agent: string, task: string, command: string): Promise<string> {
    return this.recordHook('tool-start', 'PreToolUse', agent, task, 0, { tool_name: 'Bash', tool_input: { command } });
  }

  // recordSessionEnd sends the hook of the end of the session of agent on a
  // task, for the reason.
  recordSessionEnd(agent: string, task: string, reason: string): Promise<unknown> {
    return this.recordHook('session-end', 'SessionEnd', agent, task, 0, { reason });
  }

  // recordTurnStart sends the hook of a turn that the session of agent on a
  // task starts with the text prompt. exported adds to the environment of the
  // hook, and turn is the harness's ID of the turn that the prompt belongs to.
  recordTurnStart(agent: string, task: string, prompt: string, exported: Record<string, string> = {}, turn?: string): Promise<unknown> {
    return this.recordHook('turn-start', 'UserPromptSubmit', agent, task, 0, { prompt, prompt_id: turn }, exported);
  }

  // confirmWake waits for a message that is typed into a cmux tab, and then
  // starts the turn of the session of agent on the task that the message
  // would start. It passes over the first skip sends, and stops when
  // finished says so.
  async confirmWake(agent: string, task: string, finished: () => boolean, skip = 0): Promise<void> {
    while (!finished()) {
      const sends = (await this.cmuxCalls()).filter(([command]) => command === 'send').slice(skip);
      if (sends.length > 0) {
        await this.recordTurnStart(agent, task, sends[0].at(-1)!);
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // answerHandoff waits for a message that is typed into a cmux tab, and then
  // starts the turn of the session of agent on the task with it and ends that
  // turn, as a session does that writes a handoff note. It stops when
  // finished says so.
  async answerHandoff(agent: string, task: string, finished: () => boolean): Promise<void> {
    while (!finished()) {
      const sends = (await this.cmuxCalls()).filter(([command]) => command === 'send');
      if (sends.length > 0) {
        await this.recordTurnStart(agent, task, sends[0].at(-1)!);
        await this.recordTurnStop(agent, task);
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // answerHandoffs answers the handoff request that each of agents gets, as
  // answerHandoff does for one: it finds a request by the tab it was sent to
  // (tabs maps an agent to its tab references) among the sends after the
  // first skip. It stops when finished says so or every agent has answered.
  async answerHandoffs(agents: string[], tabs: Record<string, string[]>, task: string, skip: number, finished: () => boolean): Promise<void> {
    const answered = new Set<string>();
    while (!finished() && answered.size < agents.length) {
      const sends = (await this.cmuxCalls()).filter(([command]) => command === 'send').slice(skip);
      for (const call of sends) {
        const surface = call[call.indexOf('--surface') + 1];
        const agent = agents.find((a) => tabs[a]?.includes(surface));
        if (agent && !answered.has(agent)) {
          answered.add(agent);
          await this.recordTurnStart(agent, task, call.at(-1)!);
          await this.recordTurnStop(agent, task);
        }
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // confirmStart waits until the board records a spawn with a sequence number
  // greater than after, and then sends the SessionStart hook of the session of
  // agent on the task, with pid as its harness process when one is given. A
  // hook that came before that record would not pair with it. It stops when
  // finished says so.
  async confirmStart(agent: string, task: string, after: number, finished: () => boolean, pid?: number): Promise<void> {
    await this.onSpawn(after, finished, () => this.recordSessionStart(agent, task, pid ?? this.runProcess()));
  }

  // confirmResumes sends the SessionStart hook of each session that acs
  // resumes after the sequence number after, which acs waits for. It stops
  // when finished says so.
  async confirmResumes(after: number, finished: () => boolean): Promise<void> {
    const seen = new Set<string>();
    while (!finished()) {
      for (const e of await this.events()) {
        if (Number(e.sequence) <= after || seen.has(e.sequence) || !e.type.endsWith('.session.spawned') || !e.data?.resumed) continue;
        seen.add(e.sequence);
        await this.recordSessionResume(e.data.agent, e.subject ?? '', this.runProcess());
      }
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // resumeByAcs runs start, which makes acs start a session of agent on a
  // task, ends the process of that session and runs again, which makes acs
  // resume it under the same harness session id. The hooks of the session get
  // the variables of clock.
  async resumeByAcs(agent: string, task: string, start: () => Promise<unknown>, again = start, clock: Record<string, string> = {}): Promise<void> {
    const run = async (command: () => Promise<unknown>, hook: (pid: number) => Promise<unknown>): Promise<number> => {
      const pid = this.runProcess();
      const after = await this.lastSequence();
      let finished = false;
      let spawned = false;
      const pending = command().finally(() => (finished = true));
      await Promise.all([pending, this.onSpawn(after, () => finished, () => ((spawned = true), hook(pid)))]);
      if (!spawned) throw new Error(`acs started no session of ${agent}`);
      return pid;
    };
    const first = await run(start, (pid) => this.recordSessionStart(agent, task, pid, clock));
    await this.killProcess(first);
    await run(again, (pid) => this.recordSessionResume(agent, task, pid, clock));
  }

  // onSpawn runs hook once the board records a spawn with a sequence number
  // greater than after, unless finished says that no spawn comes.
  private async onSpawn(after: number, finished: () => boolean, hook: () => Promise<unknown>): Promise<void> {
    for (;;) {
      const done = finished();
      if ((await this.events()).some((e) => Number(e.sequence) > after && e.type.endsWith('.session.spawned'))) {
        await hook();
        return;
      }
      if (done) return;
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
  }

  // tabsOpened is how many tabs acs has opened in cmux so far.
  async tabsOpened(): Promise<number> {
    return (await this.cmuxCalls()).filter(([command]) => command === 'rename-tab').length;
  }

  // editFakeCmux changes what the fake cmux holds, to set up a state that
  // cmux itself would not make.
  async editFakeCmux(change: (state: FakeCmux) => void): Promise<void> {
    const state = await this.fakeCmux();
    change(state);
    await writeFile(this.cmux!.state, JSON.stringify(state));
  }

  // runProcess starts a process that lives until the project is disposed of,
  // or until killProcess ends it, and returns its pid.
  runProcess(): number {
    const child = spawn('sleep', ['3600'], { stdio: 'ignore' });
    this.processes.push(child);
    return child.pid!;
  }

  // startShell starts a shell of the project that waits for a line on its
  // input, and then runs script. dispose ends it.
  startShell(script: string): ChildProcess {
    const child = spawn('sh', ['-c', `read go; ${script}`], { env: this.env(), stdio: ['pipe', 'ignore', 'pipe'] });
    this.processes.push(child);
    return child;
  }

  // killProcess ends the process with pid, and waits until it is gone.
  async killProcess(pid: number): Promise<void> {
    const child = this.processes.find((c) => c.pid === pid)!;
    const exited = new Promise<void>((resolve) => child.once('exit', () => resolve()));
    child.kill('SIGKILL');
    await exited;
  }

  // startReceiver starts the fake OTLP receiver and points the environment of
  // every later command at it.
  async startReceiver(): Promise<void> {
    const out = join(this.dir, '.received.jsonl');
    await writeFile(out, '');
    const child = spawn(fakeOtlpBinary, ['--out', out], { stdio: ['ignore', 'pipe', 'inherit'] });
    const url = await new Promise<string>((resolve, reject) => {
      child.once('error', reject);
      child.once('exit', (code) => reject(new Error(`fake-otlp exited with ${code}`)));
      child.stdout!.once('data', (chunk: Buffer) => resolve(chunk.toString().trim()));
    });
    child.removeAllListeners('exit');
    this.receiver = { process: child, url, out };
    this.otelEnv.OTEL_EXPORTER_OTLP_ENDPOINT = url;
  }

  // receiverUrl is the address of the fake OTLP receiver.
  receiverUrl(): string {
    return this.receiver!.url;
  }

  // setEnv sets an environment variable of every later command; undefined
  // removes it.
  setEnv(name: string, value: string | undefined): void {
    this.otelEnv[name] = value;
  }

  // appendConfig adds text to acs.yaml.
  async appendConfig(text: string): Promise<void> {
    await appendFile(join(this.dir, 'acs.yaml'), text);
  }

  // received are the lines the fake OTLP receiver has recorded.
  async received(): Promise<(ReceivedSpan | ReceivedLog | ReceivedRequest)[]> {
    const text = await readFile(this.receiver!.out, 'utf8');
    return text.split('\n').filter(Boolean).map((line) => JSON.parse(line));
  }

  // receivedSpans are the spans the fake OTLP receiver has recorded.
  async receivedSpans(): Promise<ReceivedSpan[]> {
    return (await this.received()).filter((line): line is ReceivedSpan => line.kind === 'span');
  }

  // receivedLogs are the log records the fake OTLP receiver has recorded.
  async receivedLogs(): Promise<ReceivedLog[]> {
    return (await this.received()).filter((line): line is ReceivedLog => line.kind === 'log');
  }

  // history is the history of a task as `acs show` gives it, oldest first.
  // A move carries its status names and transition, read from its summary.
  async history(id: string): Promise<EventRecord[]> {
    const { stdout } = await this.acs('show', id, '-o', 'json', '--history-full');
    const entries: { sequence: number; time: string; actor: string; type: string; summary: string }[] = JSON.parse(stdout).history;
    return entries.map((e) => {
      const record: EventRecord = { type: e.type, time: e.time, sequence: String(e.sequence), actor: e.actor };
      const move = e.type === 'task.moved' && e.summary.match(/\*\* (\S+) → (\S+) \(([^)]*)\)/);
      if (move) record.data = { from: move[1], to: move[2], transition: move[3] };
      return record;
    });
  }

  // runMake runs a target of the Makefile in dir, with extra over the shell's
  // environment. dispose ends it.
  runMake(dir: string, target: string, extra: NodeJS.ProcessEnv): Promise<CliOutcome> {
    const env = { ...shellOutsideGit(), ...extra, [projectVariable]: this.dir };
    const run = execFileAsync('make', [target], { cwd: dir, env });
    this.processes.push(run.child);
    return outcomeOf(run);
  }

  // followOtel starts `acs otel` and leaves it running until the project is
  // disposed of.
  followOtel(): ChildProcess {
    const child = spawn(acsBinary, ['-C', this.dir, 'otel'], { env: this.env(), stdio: 'ignore' });
    this.processes.push(child);
    return child;
  }

  // startExporter is followOtel that returns once the exporter has loaded the
  // project, which it has when it writes its pid.
  async startExporter(): Promise<ChildProcess> {
    const child = this.followOtel();
    const pidFile = join(this.dir, 'prompts', 'otel.pid');
    await expect.poll(() => existsSync(pidFile), { timeout: 5000 }).toBe(true);
    return child;
  }

  // ensureTaskType gives the profile the task type type, of the workflow, and
  // changes nothing when the profile has the type.
  async ensureTaskType(type: string, workflow: string): Promise<void> {
    const profile = await readFile(join(this.dir, 'profile.yaml'), 'utf8');
    if (new RegExp(`^task_types:.*[{ ]${type}:`, 'm').test(profile)) return;
    await this.replaceInProfile('task_types: {', `task_types: {${type}: ${workflow}, `);
  }

  // addWorkflow adds the workflow name to the profile, with the task type
  // type, and returns a function that puts the profile back.
  async addWorkflow(name: string, type: string): Promise<() => Promise<void>> {
    const file = join(this.dir, 'profile.yaml');
    const before = await readFile(file, 'utf8');
    await this.replaceInProfile('session: sessions, ', `session: sessions, ${type}: ${name}, `);
    await this.replaceInProfile(
      'workflows:\n',
      `workflows:
  ${name}:
    initial: draft
    statuses:
      draft: {category: todo, owner: human, needs: "Shape it."}
      new:   {category: todo, owner: coordinator}
      done:  {category: done, final: true}
    transitions:
      release: {from: draft, to: new, restrict: human}
      finish:  {from: new, to: done, restrict: human}
`,
    );
    return () => writeFile(file, before);
  }

  // createTask records a task and returns its id.
  async createTask(title: string, options: TaskOptions = {}): Promise<string> {
    const args = ['create', '--title', title, '--type', options.type ?? (this.cmux ? 'session' : 'feature')];
    if (options.priority !== undefined) args.push('--priority', String(options.priority));
    for (const label of options.labels ?? []) args.push('--label', label);
    if (options.body !== undefined) args.push('--body', options.body);
    if (options.blockedBy?.length) args.push('--blocked-by', options.blockedBy.join(','));
    if (options.after?.length) args.push('--after', options.after.join(','));
    if (options.stackedOn) args.push('--stacked-on', options.stackedOn);
    const { stdout } = options.at ? await this.acsAt(options.at, ...args) : await this.acs(...args);
    return stdout.split(/\s+/)[0];
  }

  // moveToStatus moves a task of the delivery workflow along the shortest
  // path of moves from draft to the status. With force, the moves skip the
  // validators, so that a task can leave draft while its blockers are open.
  async moveToStatus(id: string, status: string, options: { force?: boolean; at?: string } = {}): Promise<void> {
    const steps = pathTo[status];
    if (!steps) throw new Error(`no path to status ${status}`);
    let current = (await this.show(id)).status;
    for (const to of steps) {
      if (to === current) continue;
      const args = ['move', id, to, ...(options.force ? ['--force'] : [])];
      await (options.at ? this.acsAt(options.at, ...args) : this.acs(...args));
      current = to;
    }
  }

  // show is `acs show` of a task, read as JSON.
  async show(id: string): Promise<TaskShown> {
    const { stdout } = await this.acs('show', id, '-o', 'json');
    return JSON.parse(stdout);
  }

  // summaries are the lines of a task's history, oldest first, as `acs show`
  // prints them.
  async summaries(id: string): Promise<string[]> {
    return ((await this.show(id)).history ?? []).map((entry) => entry.summary);
  }

  // lengthenLog adds count notes on the task id to the log, as one write to
  // the file, so that a long log does not cost a process for each event.
  async lengthenLog(id: string, count: number): Promise<void> {
    await this.acs('note', id, 'a note of a long log');
    const lines = (await readFile(this.logPath, 'utf8')).trimEnd().split('\n');
    const note = JSON.parse(lines.at(-1)!) as EventRecord & { id: string };
    const added = Array.from({ length: count }, (_, index) =>
      JSON.stringify({ ...note, id: randomUUID(), sequence: String(Number(note.sequence) + index + 1).padStart(10, '0') }));
    await appendFile(this.logPath, `${added.join('\n')}\n`);
  }

  // writeNotes adds count notes on the task id to the log, in order, as one
  // write to the file. The text of note n is `note n`, from 1.
  async writeNotes(id: string, count: number): Promise<void> {
    await this.acs('note', id, 'note 1');
    const lines = (await readFile(this.logPath, 'utf8')).trimEnd().split('\n');
    const note = JSON.parse(lines.at(-1)!) as EventRecord & { id: string };
    const added = Array.from({ length: count - 1 }, (_, index) =>
      JSON.stringify({
        ...note,
        id: randomUUID(),
        sequence: String(Number(note.sequence) + index + 1).padStart(10, '0'),
        data: { ...note.data, text: `note ${index + 2}` },
      }));
    await appendFile(this.logPath, `${added.join('\n')}\n`);
  }

  // replaceLogWithLonger puts a different file in the place of the log: the
  // log with the events that a command of agent adds in a copy of the project.
  async replaceLogWithLonger(agent: string, ...args: string[]): Promise<void> {
    const copy = await mkdtemp(join(tmpdir(), 'acs-e2e-copy-'));
    await cp(this.dir, copy, { recursive: true });
    await execFileAsync(acsBinary, ['-C', copy, ...args], { env: this.env({ agent, task: '' }) });
    const next = join(this.dir, 'BOARD.log.next');
    await copyFile(join(copy, 'BOARD.log'), next);
    await rename(next, this.logPath);
    await rm(copy, { recursive: true, force: true });
  }

  // lastSequence is the sequence number of the last event in the board's log.
  // It reads the file, so that a step can ask often without a process start.
  async lastSequence(): Promise<number> {
    return Number((await this.events()).at(-1)!.sequence);
  }

  // nextAcsInSession runs the newer binary as a session of agent whose prompt
  // reference is promptFile.
  async nextAcsInSession(agent: string, promptFile: string, ...args: string[]): Promise<CliResult> {
    const env = { ...this.env(), ACS_AGENT: agent, ACS_PROMPT_FILE: promptFile };
    return execFileAsync(nextAcsBinary, ['-C', this.dir, ...args], { env });
  }

  // events are the complete lines of the board's log.
  async events(): Promise<{ sequence: string; type: string; subject?: string; data?: Record<string, any> }[]> {
    const text = await readFile(this.logPath, 'utf8');
    return text.slice(0, text.lastIndexOf('\n')).split('\n').map((line) => JSON.parse(line));
  }

  // changeEveryLogLine gives each line of the log another ID. The log stays
  // valid, and no line is the line that it was, so a saved state no longer
  // covers the log.
  async changeEveryLogLine(): Promise<void> {
    const lines = (await readFile(this.logPath, 'utf8')).trim().split('\n');
    const changed = lines.map((line) => line.replace(/"id":"([0-9a-f])/, (_, c: string) => `"id":"${c === '0' ? '1' : '0'}`));
    await writeFile(this.logPath, `${changed.join('\n')}\n`);
  }

  // startDashboard serves the project on port, a free one by default, and
  // returns its URL.
  async startDashboard(port?: number): Promise<string> {
    return this.serve(acsBinary, port, '--no-reexec');
  }

  // startOwnDashboard serves the project from a copy of the binary that belongs
  // to this project. With no flags, the dashboard restarts when the copy changes.
  async startOwnDashboard(...flags: string[]): Promise<string> {
    await copyFile(acsBinary, this.ownBinary);
    return this.serve(this.ownBinary, undefined, ...flags);
  }

  // setDashboardEnv adds variables to the environment of each dashboard that
  // starts after it.
  setDashboardEnv(vars: Record<string, string>): void {
    this.dashboardEnv = { ...this.dashboardEnv, ...vars };
  }

  // replaceOwnBinary installs the other build over the project's copy. The
  // rename gives the path a new file: macOS kills a process whose binary is
  // written in place.
  async replaceOwnBinary(): Promise<void> {
    const staged = `${this.ownBinary}.new`;
    await copyFile(nextAcsBinary, staged);
    // The watcher compares times and sizes, and a copy can keep the time of
    // its source.
    const now = new Date();
    await utimes(staged, now, now);
    await rename(staged, this.ownBinary);
  }

  // dashboardVersion is the version of the binary that serves the dashboard
  // at url, or "not answering" while no process serves it.
  async dashboardVersion(url: string): Promise<string> {
    return (await servedProject(url))?.version ?? 'not answering';
  }

  private dashboardEnv: Record<string, string> = {};

  // choosePort chooses the port of a dashboard when the caller gives none.
  private choosePort: () => Promise<number> = freePort;

  private heldPorts: Server[] = [];

  // takeNextPort makes the next chosen port one that another listener holds
  // until dispose, and returns that port.
  async takeNextPort(): Promise<number> {
    const { server, port } = await holdFreePort();
    this.heldPorts.push(server);
    this.choosePort = async () => {
      this.choosePort = freePort;
      return port;
    };
    return port;
  }

  private get ownBinary(): string {
    return join(this.dir, 'acs-own');
  }

  // takeFreeDefaultPort renames the project until the port that acs derives
  // from its name is free, so that a scenario can serve on it beside other
  // runs of the suite. It returns the new name.
  async takeFreeDefaultPort(): Promise<string> {
    const file = join(this.dir, 'acs.yaml');
    const config = await readFile(file, 'utf8');
    for (let attempt = 0; attempt < 20; attempt++) {
      const name = `${projectName}-${randomUUID().slice(0, 8)}`;
      const renamed = config.replace(`name: ${projectName}`, `name: ${name}`);
      if (renamed === config) throw new Error(`acs.yaml has no text name: ${projectName}`);
      await writeFile(file, renamed);
      const { stdout } = await this.acs('dashboard', '--url');
      if (await isFree(Number(new URL(stdout.trim()).port))) return name;
    }
    throw new Error('no project name gave a free default port');
  }

  // startDashboardOnDefaultPort serves the project with no port given.
  async startDashboardOnDefaultPort(): Promise<string> {
    return this.spawnDashboard(this.dashboardCommand(acsBinary, '--no-reexec'));
  }

  private get openLog(): string {
    return join(this.dir, 'opened.log');
  }

  // opened is what the dashboard asked the system's opener to open, one line
  // for each call.
  async opened(): Promise<string[]> {
    const text = await readFile(this.openLog, 'utf8').catch(() => '');
    return text.split('\n').filter((line) => line !== '');
  }

  private async serve(binary: string, port: number | undefined, ...flags: string[]): Promise<string> {
    const start = (chosen: number) => this.spawnDashboard(this.dashboardCommand(binary, '--port', String(chosen), ...flags));
    if (port !== undefined) return start(port);
    // Another process can take a port between the choice and the start.
    for (let attempt = 1; ; attempt++) {
      try {
        return await start(await this.choosePort());
      } catch (error) {
        if (attempt === portAttempts || !(error as Error).message.includes('is taken')) throw error;
      }
    }
  }

  // withFakeOpener puts a fake opener first on the PATH of env, so that no
  // scenario opens a real window.
  private withFakeOpener(env: NodeJS.ProcessEnv): NodeJS.ProcessEnv {
    return { ...env, PATH: `${join(supportDir, 'fake-opener')}:${env.PATH}`, FAKE_OPEN_LOG: this.openLog };
  }

  private dashboardCommand(binary: string, ...flags: string[]): string[] {
    return [binary, '-C', this.dir, 'dashboard', ...flags];
  }

  // spawnDashboard starts the command of a dashboard and returns the address
  // that it prints. When the start fails, the error holds the dashboard's
  // stderr.
  private async spawnDashboard([file, ...args]: string[], env?: NodeJS.ProcessEnv): Promise<string> {
    if (!env) {
      env = this.withFakeOpener({ ...this.env(), ...this.dashboardEnv });
      if (this.periodicLookOff) env.ACS_FIXTURE_NO_POLL = '1';
    }
    const child = spawn(file, args, { env, stdio: ['ignore', 'pipe', 'pipe'] });
    this.dashboardProcess = child;
    let stderr = '';
    for (const stream of [child.stdout!, child.stderr!]) {
      stream.setEncoding('utf8');
      stream.on('data', (chunk: string) => (this.output += chunk));
    }
    child.stderr!.on('data', (chunk: string) => (stderr += chunk));
    const url = await new Promise<string>((resolve, reject) => {
      child.once('error', reject);
      child.once('close', (code) => reject(new Error(`acs dashboard exited with ${code}: ${stderr.trim()}`)));
      child.stdout!.once('data', (chunk: string) => resolve(chunk.trim()));
    });
    return url;
  }

  // dashboardState says whether the last dashboard process still runs.
  dashboardState(): string {
    const child = this.dashboardProcess;
    if (!child) return 'never started';
    if (child.exitCode === null && child.signalCode === null) return `running, pid ${child.pid}`;
    return `ended with ${child.signalCode ?? child.exitCode}`;
  }

  // dashboardStarted says whether a dashboard of the project ever started.
  get dashboardStarted(): boolean {
    return this.dashboardProcess !== undefined;
  }

  // dashboardOutput is what the project's dashboards wrote to stdout and stderr.
  get dashboardOutput(): string {
    return this.output;
  }

  // boardLog is the text of the project's log, or why it cannot be read.
  async boardLog(): Promise<string> {
    return readFile(this.logPath, 'utf8').catch((err: Error) => err.message);
  }

  // appendToLog adds text to the end of the project's log, as a writer that
  // stopped during a write leaves it.
  async appendToLog(text: string): Promise<void> {
    await appendFile(this.logPath, text);
  }

  private get logPath(): string {
    return join(this.dir, 'BOARD.log');
  }

  // signalDashboard sends the signal to the project's dashboard. Unlike
  // stopDashboard, it does not wait for the process to end.
  signalDashboard(signal: NodeJS.Signals): void {
    this.dashboardProcess!.kill(signal);
  }

  // stopDashboard sends the signal to the project's dashboard, and returns how
  // it ended.
  async stopDashboard(signal: NodeJS.Signals = 'SIGTERM'): Promise<{ code: number | null; signal: NodeJS.Signals | null }> {
    const child = this.dashboardProcess!;
    const exited = new Promise<void>((resolve) => child.once('exit', () => resolve()));
    child.kill(signal);
    await exited;
    return { code: child.exitCode, signal: child.signalCode };
  }

  // dispose ends every process of the project and then removes its folders.
  // It tries until disposeLimit has passed. Then it fails with the processes
  // that still run and the files that are left, and makes a last try to remove
  // the folders, so that a failure leaves nothing behind.
  async dispose(): Promise<void> {
    const held = [this.receiver?.process, this.dashboardProcess, ...this.processes].filter((c) => c !== undefined);
    for (const server of this.heldPorts) server.close();
    // A dashboard that a step hung ends only after it runs again.
    this.dashboardProcess?.kill('SIGCONT');
    const deadline = Date.now() + this.disposeLimit;
    let running: Running[];
    let left: string[];
    for (;;) {
      running = await endProcesses(this.dir, held, deadline);
      left = await this.removeFolders();
      if (running.length === 0 && left.length === 0) return;
      if (Date.now() >= deadline) break;
      await sleep(100);
    }
    for (const folder of this.pinned) await chmod(folder, 0o755).catch(() => {});
    await this.removeFolders();
    const processes = running.map((p) => `${p.pid} ${p.command.slice(0, 200)}`);
    throw new Error(`the cleanup of the project failed.\nProcesses that still run: ${processes.join('; ') || 'none'}\nFiles that are left: ${left.join(', ') || 'none'}`);
  }

  // removeFolders removes the folder of the project and the others that
  // dispose owns, and returns the files that stay.
  private async removeFolders(): Promise<string[]> {
    const left: string[] = [];
    for (const folder of [this.dir, ...this.directories]) {
      try {
        await rm(folder, { recursive: true, force: true });
      } catch {
        left.push(...(await remaining(folder)));
      }
    }
    return left;
  }
}

// remaining returns path and all that is below it. A failed removal can still
// delete other folders, so a path that goes away during the walk is left out.
// A folder that cannot be listed is in the result.
async function remaining(path: string): Promise<string[]> {
  let entries: Dirent[];
  try {
    entries = await readdir(path, { withFileTypes: true });
  } catch (error) {
    return (error as NodeJS.ErrnoException).code === 'ENOENT' ? [] : [path];
  }
  const below = await Promise.all(
    entries.map((entry) => (entry.isDirectory() ? remaining(join(path, entry.name)) : [join(path, entry.name)])),
  );
  return [path, ...below.flat()];
}

// servedProject is the project that the dashboard at url serves, or undefined
// when none answers.
export async function servedProject(url: string): Promise<{ name: string; version: string } | undefined> {
  try {
    const response = await fetch(new URL('api/project', url));
    return (await response.json()) as { name: string; version: string };
  } catch {
    return undefined;
  }
}

// portAttempts is how many ports a dashboard tries before the fixture gives up.
const portAttempts = 5;

function isFree(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const server = createServer();
    server.once('error', () => resolve(false));
    server.listen(port, '127.0.0.1', () => server.close(() => resolve(true)));
  });
}

// holdFreePort listens on a port that is free. The port stays taken until the
// caller closes the server.
function holdFreePort(): Promise<{ server: Server; port: number }> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.once('error', reject);
    server.listen(0, '127.0.0.1', () => resolve({ server, port: (server.address() as { port: number }).port }));
  });
}

async function freePort(): Promise<number> {
  const { server, port } = await holdFreePort();
  await new Promise((closed) => server.close(closed));
  return port;
}
