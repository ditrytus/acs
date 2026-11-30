import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { createHash } from 'node:crypto';
import type { ChildProcess } from 'node:child_process';
import { expect } from '@playwright/test';
import { Given, When, Then } from '../support/fixtures.ts';
import type { World } from '../support/fixtures.ts';
import { projectName, type EventRecord, type ReceivedLog, type ReceivedRequest, type ReceivedSpan } from '../support/project.ts';

const zeroParent = /^(0{16})?$/;

// traceId is the trace of a task: the first 16 bytes of the hash of the
// project's name and the task's id.
function traceId(id: string): string {
  return createHash('sha256').update(`${projectName}/${id}`).digest('hex').slice(0, 32);
}

// taskSpans are the spans the receiver got in the trace of a task.
async function taskSpans(world: World, id = world.current): Promise<ReceivedSpan[]> {
  return (await world.project.receivedSpans()).filter((s) => s.trace_id === traceId(id));
}

async function spanNamed(world: World, name: string, id = world.current): Promise<ReceivedSpan> {
  const found = (await taskSpans(world, id)).filter((s) => s.name === name);
  expect(found, `a span named ${name}`).toHaveLength(1);
  return found[0];
}

// rootOf is the span named by the task's id.
async function rootOf(world: World, id = world.current): Promise<ReceivedSpan> {
  return spanNamed(world, id, id);
}

async function taskEvents(world: World): Promise<EventRecord[]> {
  return world.project.history(world.current);
}

// stayId is the span ID of the stay in a status, which the first move into
// the status opens: the first 8 bytes of the hash of the trace ID, the word
// "stay" and the stay's ordinal as 8 bytes. The creation opens stay 1, and
// each move opens the next. It is the parent of a session that the stay has
// not exported yet.
async function stayId(world: World, status: string): Promise<string> {
  const moves = (await taskEvents(world)).filter((e) => e.type === 'task.moved');
  return stayIdOf(world, moves.findIndex((e) => e.data!.to === status) + 2);
}

// stayIdOf is the span ID of the stay with the given ordinal.
function stayIdOf(world: World, ordinal: number): string {
  const n = Buffer.alloc(8);
  n.writeBigInt64BE(BigInt(ordinal));
  return createHash('sha256').update(Buffer.from(traceId(world.current), 'hex')).update('stay').update(n).digest('hex').slice(0, 16);
}

const ms = (time: string) => Date.parse(time);

// thatSpan remembers the span a step found, for the step that follows.
function remember(world: World, span: ReceivedSpan): ReceivedSpan {
  world.noted.set('span', JSON.stringify(span));
  return span;
}

function thatSpan(world: World): ReceivedSpan {
  return JSON.parse(world.noted.get('span')!);
}

Given('a fixture project with the e2e profile and a fake OTLP receiver', async ({ world }) => {
  await world.project.startReceiver();
});

Given('a task {string} that went draft, new, in-development, review and was accepted to done', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'done');
  world.remember(title, id);
});

Given('a task {string} in new that the human dropped', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.moveToStatus(id, 'new');
  await world.project.acs('move', id, 'dropped');
  world.remember(title, id);
});

Given('a task {string} in draft that the human released to new with the CLI', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  await world.project.acs('move', id, 'new');
  world.remember(title, id);
});

Given('the human released the task to new with the CLI', async ({ world }) => {
  await world.project.acs('move', world.current, 'new');
});

Given('acs otel is running', async ({ world }) => {
  world.project.followOtel();
});

Given('the environment sets OTEL_EXPORTER_OTLP_HEADERS to {string}', async ({ world }, value: string) => {
  world.project.setEnv('OTEL_EXPORTER_OTLP_HEADERS', value);
});

Given('the environment sets OTEL_EXPORTER_OTLP_PROTOCOL to {string}', async ({ world }, value: string) => {
  world.project.setEnv('OTEL_EXPORTER_OTLP_PROTOCOL', value);
});

Given('the environment has no OTLP endpoint', async ({ world }) => {
  world.project.setEnv('OTEL_EXPORTER_OTLP_ENDPOINT', undefined);
});

Given("the environment sets the OTLP endpoint to the receiver's address", async ({ world }) => {
  world.project.setEnv('OTEL_EXPORTER_OTLP_ENDPOINT', world.project.receiverUrl());
});

Given("acs.yaml sets otel endpoint to the receiver's address", async ({ world }) => {
  await world.project.appendConfig(`otel:\n  endpoint: ${world.project.receiverUrl()}\n`);
});

Given('acs.yaml sets otel endpoint to an address nothing listens on', async ({ world }) => {
  await world.project.appendConfig('otel:\n  endpoint: http://127.0.0.1:1\n');
});

Given('acs.yaml sets no otel endpoint', async () => {});

Given('logs are on for acs otel', async ({ world }) => {
  await world.project.appendConfig('otel:\n  logs: true\n');
});

const exporters = new WeakMap<World, ChildProcess>();

Given('the exporter runs', async ({ world }) => {
  exporters.set(world, await world.project.startExporter());
});

Given('a task {string} in draft whose workflow the profile no longer has', async ({ world }, title: string) => {
  const restore = await world.project.addWorkflow('extra', 'extra');
  world.remember(title, await world.project.createTask(title, { type: 'extra' }));
  await restore();
});

When('the profile gains a workflow {string} with a task type {string}', async ({ world }, workflow: string, type: string) => {
  await world.project.addWorkflow(workflow, type);
});

When('the human creates a task {string} of the type {string}', async ({ world }, title: string, type: string) => {
  world.remember(title, await world.project.createTask(title, { type }));
});

Then('the exporter still runs', async ({ world }) => {
  expect(exporters.get(world)!.exitCode).toBeNull();
});

Then('the command ends with no error', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code, outcome.stderr).toBe(0);
});

Then('it names the task and its workflow once', async ({ world }) => {
  const { stderr } = JSON.parse(world.noted.get('outcome')!);
  const named = stderr.split('\n').filter((line: string) => line.includes(world.current) && line.includes('"extra"'));
  expect(named, stderr).toHaveLength(1);
});

When("the developer's session starts a turn and stops", async ({ world }) => {
  await world.project.recordTurnStart('developer', world.current, 'work on it');
  await world.project.recordTurnStop('developer', world.current);
});

When("the developer's session ends with the reason {string}", async ({ world }, reason: string) => {
  await world.project.recordSessionEnd('developer', world.current, reason);
});

When('the human answers {string} on the task', async ({ world }, answer: string) => {
  await world.project.acs('answer', world.current, answer);
});

When('the human notes {string} on the task', async ({ world }, text: string) => {
  await world.project.acs('note', world.current, text);
});

When('the human releases the task to review with the CLI as the developer', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'move', world.current, 'review');
});

When('the human hands the task over to in-review with the CLI as the developer', async ({ world }) => {
  await world.project.acsAs('developer', world.current, 'move', world.current, 'in-review');
});

When('the human runs acs otel once', async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.acsOutcome('otel', '--once')));
});

When('the human runs acs otel once with logs', async ({ world }) => {
  await world.project.acs('otel', '--once', '--logs');
});

When('the human runs acs otel once again', async ({ world }) => {
  await world.project.acs('otel', '--once');
});

When('the human runs acs otel once with replay', async ({ world }) => {
  world.noted.set('outcome', JSON.stringify(await world.project.acsOutcome('otel', '--once', '--replay')));
});

When('the human runs acs up again', async ({ world }) => {
  const { stdout } = await world.project.acs('up');
  world.noted.set('up', stdout);
});

Then("the receiver got a span named by the task's id with no parent", async ({ world }) => {
  const root = remember(world, await rootOf(world));
  expect(root.parent_id).toMatch(zeroParent);
});

Then(
  'it carries the attributes acs.task.id, acs.task.type {string}, acs.task.workflow {string}, acs.task.title {string} and acs.task.final_status {string}',
  async ({ world }, type: string, workflow: string, title: string, final: string) => {
    expect(thatSpan(world).attributes).toMatchObject({
      'acs.task.id': world.current,
      'acs.task.type': type,
      'acs.task.workflow': workflow,
      'acs.task.title': title,
      'acs.task.final_status': final,
    });
  },
);

Then(
  "the in-development, developer, turn and awaiting-decision spans of the task each carry acs.task.id the task's id, acs.task.type {string} and acs.task.workflow {string}",
  async ({ world }, type: string, workflow: string) => {
    for (const name of ['in-development', 'developer', 'turn', 'awaiting-decision']) {
      expect((await spanNamed(world, name)).attributes, name).toMatchObject({
        'acs.task.id': world.current,
        'acs.task.type': type,
        'acs.task.workflow': workflow,
      });
    }
  },
);

Then('the receiver got no root span for the task', async ({ world }) => {
  expect((await taskSpans(world)).map((s) => s.name)).not.toContain(world.current);
});

Then('the receiver got spans named draft, new, in-development and review, each a child of the root, in the same trace', async ({ world }) => {
  const root = await rootOf(world);
  for (const name of ['draft', 'new', 'in-development', 'review']) {
    const span = await spanNamed(world, name);
    expect(span.parent_id, name).toBe(root.span_id);
    expect(span.trace_id, name).toBe(root.trace_id);
  }
});

Then('each stay starts at the time of the move into it and ends at the time of the move out of it', async ({ world }) => {
  const events = await taskEvents(world);
  const created = events.find((e) => e.type === 'task.created')!;
  const moves = events.filter((e) => e.type === 'task.moved');
  let from = created;
  for (const move of moves.slice(0, 3)) {
    const span = await spanNamed(world, move.data!.from);
    expect(ms(span.start), `start of ${move.data!.from}`).toBe(ms(from.time));
    expect(ms(span.end), `end of ${move.data!.from}`).toBe(ms(move.time));
    from = move;
  }
  const review = await spanNamed(world, 'review');
  expect(ms(review.start)).toBe(ms(moves[2].time));
  expect(ms(review.end)).toBe(ms(moves[3].time));
});

Then('the draft span carries acs.transition {string} and acs.actor {string}', async ({ world }, transition: string, actor: string) => {
  expect((await spanNamed(world, 'draft')).attributes).toMatchObject({ 'acs.transition': transition, 'acs.actor': actor });
});

Then(/^the receiver got a span named (done|dropped) for the task, a child of the root(?:, with acs.status.category "done")?$/, async ({ world }, name: string) => {
  const span = remember(world, await spanNamed(world, name));
  expect(span.parent_id).toBe((await rootOf(world)).span_id);
  expect(span.attributes['acs.status.category']).toBe('done');
});

Then('it starts and ends at the time of the accept, where the root ends', async ({ world }) => {
  const span = thatSpan(world);
  const accept = (await taskEvents(world)).filter((e) => e.type === 'task.moved').at(-1)!;
  expect(ms(span.start)).toBe(ms(accept.time));
  expect(ms(span.end)).toBe(ms(accept.time));
  expect(ms((await rootOf(world)).end)).toBe(ms(accept.time));
});

Then(
  'it carries acs.status {string}, acs.status.category {string}, acs.actor {string} and acs.task.lead_time_ms equal to the root\'s length',
  async ({ world }, status: string, category: string, actor: string) => {
    const root = await rootOf(world);
    expect(thatSpan(world).attributes).toMatchObject({
      'acs.status': status,
      'acs.status.category': category,
      'acs.actor': actor,
    });
    // Date.parse truncates each time to the millisecond, so the difference can be one off.
    const length = ms(root.end) - ms(root.start);
    expect(Math.abs(Number(thatSpan(world).attributes['acs.task.lead_time_ms']) - length)).toBeLessThanOrEqual(1);
  },
);

Then('it carries no acs.transition', async ({ world }) => {
  expect(thatSpan(world).attributes).not.toHaveProperty('acs.transition');
});

Then('the receiver got a span named draft for the task', async ({ world }) => {
  await expect
    .poll(async () => (await taskSpans(world)).filter((s) => s.name === 'draft').length, { timeout: 5000 })
    .toBe(1);
});

Then('the receiver got no span named new and no root span for the task', async ({ world }) => {
  const names = (await taskSpans(world)).map((s) => s.name);
  expect(names).not.toContain('new');
  expect(names).not.toContain(world.current);
});

Then('the receiver got a span named developer whose parent is the in-development span of the task', async ({ world }) => {
  const session = remember(world, await spanNamed(world, 'developer'));
  expect(session.parent_id).toBe(await stayId(world, 'in-development'));
});

Then('it carries acs.agent {string} and acs.session.end {string}', async ({ world }, agent: string, end: string) => {
  expect(thatSpan(world).attributes).toMatchObject({ 'acs.agent': agent, 'acs.session.end': end });
});

Then('the receiver got no span named in-development for the task', async ({ world }) => {
  expect((await taskSpans(world)).map((s) => s.name)).not.toContain('in-development');
});

Then('the receiver got a span named turn whose parent is the developer span of the task', async ({ world }) => {
  const session = await spanNamed(world, 'developer');
  const turn = remember(world, await spanNamed(world, 'turn'));
  expect(turn.parent_id).toBe(session.span_id);
});

Then('the turn starts at the turn start and ends at the stop', async ({ world }) => {
  const events = await taskEvents(world);
  const started = events.find((e) => e.type === 'session.turn-started')!;
  const stopped = events.find((e) => e.type === 'session.stopped')!;
  const turn = thatSpan(world);
  expect(ms(turn.start)).toBe(ms(started.time));
  expect(ms(turn.end)).toBe(ms(stopped.time));
});

Then('the receiver got a span named awaiting-decision whose parent is the in-development span of the task', async ({ world }) => {
  const interrupt = remember(world, await spanNamed(world, 'awaiting-decision'));
  expect(interrupt.parent_id).toBe((await spanNamed(world, 'in-development')).span_id);
});

Then('it carries acs.question {string} and acs.answer {string}', async ({ world }, question: string, answer: string) => {
  expect(thatSpan(world).attributes).toMatchObject({ 'acs.question': question, 'acs.answer': answer });
});

Then('the in-development span spans from the start to the hand-over, with the interrupt inside it', async ({ world }) => {
  const events = await taskEvents(world);
  const moves = events.filter((e) => e.type === 'task.moved');
  const start = moves.find((m) => m.data!.to === 'in-development')!;
  const handOver = moves.find((m) => m.data!.transition === 'hand-over')!;
  const stay = await spanNamed(world, 'in-development');
  expect(ms(stay.start)).toBe(ms(start.time));
  expect(ms(stay.end)).toBe(ms(handOver.time));
  const interrupt = thatSpan(world);
  expect(ms(interrupt.start)).toBeGreaterThanOrEqual(ms(stay.start));
  expect(ms(interrupt.end)).toBeLessThanOrEqual(ms(stay.end));
});

Then('the draft span of the task has an event task.noted with acs.note {string} and acs.actor {string}', async ({ world }, note: string, actor: string) => {
  const draft = await spanNamed(world, 'draft');
  const noted = draft.events.find((e) => e.name === 'task.noted');
  expect(noted, 'a task.noted event').toBeDefined();
  expect(noted!.attributes).toMatchObject({ 'acs.note': note, 'acs.actor': actor });
});

Then(
  'the draft span of {string} has a link to the trace of {string} with acs.link {string} and acs.link.task the id of {string}',
  async ({ world }, title: string, other: string, relation: string, again: string) => {
    const draft = await spanNamed(world, 'draft', world.tasks.get(title)!);
    const target = world.tasks.get(other)!;
    expect(again).toBe(other);
    expect(draft.links.map((l) => l.trace_id)).toContain(traceId(target));
    const link = draft.links.find((l) => l.trace_id === traceId(target))!;
    expect(link.attributes).toMatchObject({ 'acs.link': relation, 'acs.link.task': target });
  },
);

Then('the receiver got the draft span of the task exactly once', async ({ world }) => {
  expect((await taskSpans(world)).filter((s) => s.name === 'draft')).toHaveLength(1);
});

Then('the receiver got the draft span of the task twice, with the same trace id and span id', async ({ world }) => {
  const drafts = (await taskSpans(world)).filter((s) => s.name === 'draft');
  expect(drafts).toHaveLength(2);
  expect(drafts[1].trace_id).toBe(drafts[0].trace_id);
  expect(drafts[1].span_id).toBe(drafts[0].span_id);
});

Then('the receiver got every span of the task again, with the same ids', async ({ world }) => {
  const spans = await taskSpans(world);
  const ids = spans.map((s) => `${s.trace_id}/${s.span_id}`);
  expect(spans.length).toBeGreaterThan(0);
  expect(spans.length % 2).toBe(0);
  const half = spans.length / 2;
  expect(ids.slice(0, half).sort()).toEqual(ids.slice(half).sort());
});

Then('the command said on stderr that it is sending the whole history now, and that a store which already holds it will count every span twice in its metrics', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).toBe(0);
  expect(outcome.stderr).toContain('sending the whole history now; a store that already holds it will count every span twice in its metrics');
});

Then('within five seconds the receiver got a span named draft for the task', async ({ world }) => {
  await expect
    .poll(async () => (await taskSpans(world)).filter((s) => s.name === 'draft').length, { timeout: 5000 })
    .toBe(1);
});

Then(
  'every span the receiver got has the resource attributes service.name {string}, service.version the acs version, acs.project {string} and acs.prefix',
  async ({ world }, service: string, project: string) => {
    const { stdout } = await world.project.acs('version');
    const version = stdout.split('\n')[0].trim();
    const spans = await world.project.receivedSpans();
    expect(spans.length).toBeGreaterThan(0);
    for (const span of spans) {
      expect(span.resource).toMatchObject({ 'service.name': service, 'service.version': version, 'acs.project': project, 'acs.prefix': 'E' });
    }
  },
);

Then('the receiver saw the request header {word} {string}', async ({ world }, name: string, value: string) => {
  const requests = (await world.project.received()).filter((l): l is ReceivedRequest => l.kind === 'request');
  expect(requests.length).toBeGreaterThan(0);
  for (const request of requests) expect(request.headers[name]).toBe(value);
});

Then('it exits 2 and says to set OTEL_EXPORTER_OTLP_ENDPOINT or otel.endpoint in acs.yaml', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).toBe(2);
  expect(outcome.stderr.trim().split('\n')).toHaveLength(1);
  expect(outcome.stderr).toContain('OTEL_EXPORTER_OTLP_ENDPOINT');
  expect(outcome.stderr).toContain('otel.endpoint in acs.yaml');
});

Then('it exits 2 and says that only http\\/protobuf is supported', async ({ world }) => {
  const outcome = JSON.parse(world.noted.get('outcome')!);
  expect(outcome.code).toBe(2);
  expect(outcome.stderr.trim().split('\n')).toHaveLength(1);
  expect(outcome.stderr).toContain('only http/protobuf is supported');
});

Then('its output has a line for otel that says {string}', async ({ world }, text: string) => {
  expect(world.noted.get('up')).toMatch(new RegExp(`^otel: ${text}`, 'm'));
});

// taskLogs are the log records the receiver got in the trace of a task.
async function taskLogs(world: World): Promise<ReceivedLog[]> {
  return (await world.project.receivedLogs()).filter((l) => l.attributes['acs.task.id'] === world.current);
}

async function logNamed(world: World, body: string): Promise<ReceivedLog> {
  const found = (await taskLogs(world)).filter((l) => l.body === body);
  expect(found, `a log record ${body}`).toHaveLength(1);
  return found[0];
}

Then(/^the receiver got log records ([\w.]+)(?: and ([\w.]+))? for the task$/, async ({ world }, first: string, second?: string) => {
  for (const body of [first, second].filter((b): b is string => !!b)) await logNamed(world, body);
});

Then("each carries the task's trace id", async ({ world }) => {
  const logs = await taskLogs(world);
  expect(logs.length).toBeGreaterThan(0);
  for (const log of logs) expect(log.trace_id).toBe(traceId(world.current));
});

Then("the task.noted record carries the span id of the task's open draft span", async ({ world }) => {
  expect((await logNamed(world, 'task.noted')).span_id).toBe(stayIdOf(world, 1));
});

Then('the receiver got no log record', async ({ world }) => {
  expect(await world.project.receivedLogs()).toHaveLength(0);
});

Then(
  'the task.noted record has the severity {string}, acs.event.type {string}, acs.actor {string}, acs.task.id the task\'s id and acs.text {string}',
  async ({ world }, severity: string, type: string, actor: string, text: string) => {
    const log = await logNamed(world, 'task.noted');
    expect(log.severity).toBe(severity);
    expect(log.attributes).toMatchObject({ 'acs.event.type': type, 'acs.actor': actor, 'acs.task.id': world.current, 'acs.text': text });
    expect(log.attributes['acs.event.seq']).toBeGreaterThan(0);
  },
);

Then('the receiver got the task.created record exactly once', async ({ world }) => {
  await logNamed(world, 'task.created');
});

Then('the receiver got the task.created record twice', async ({ world }) => {
  const created = (await taskLogs(world)).filter((l) => l.body === 'task.created');
  expect(created).toHaveLength(2);
  expect(created[1].span_id).toBe(created[0].span_id);
});

Given('the project runs on a fake cmux', async ({ world }) => {
  await world.project.useFakeCmux();
});

Given('the environment sets OTEL_RESOURCE_ATTRIBUTES to {string}', async ({ world }, value: string) => {
  world.project.setEnv('OTEL_RESOURCE_ATTRIBUTES', value);
});

Given('a task {string} in in-development that the coordinator started', async ({ world }, title: string) => {
  const id = await world.project.createTask(title);
  world.remember(title, id);
  await world.project.moveToStatus(id, 'in-development');
});

// launcherExports are the variables that the launcher script of a session
// exports, by name.
export async function launcherExports(world: World, agent: string): Promise<Map<string, string>> {
  const session = agent === 'coordinator' ? `acs-${projectName}-coordinator` : `acs-${projectName}-${world.current}-${agent}`;
  const script = await readFile(join(world.project.dir, 'prompts', `${session}.sh`), 'utf8');
  const out = new Map<string, string>();
  for (const m of script.matchAll(/^export (\w+)='(.*)'$/gm)) out.set(m[1], m[2]);
  return out;
}

const attributePairs = (value: string) => value.split(',');

When("the human reads the launcher script of the {word}'s session", async ({ world }, agent: string) => {
  const exported = await launcherExports(world, agent);
  world.noted.set('launcher', JSON.stringify([...exported]));
  if (!world.noted.has('first launcher')) world.noted.set('first launcher', world.noted.get('launcher')!);
});

function launcher(world: World): Map<string, string> {
  return new Map(JSON.parse(world.noted.get('launcher')!));
}

Then(
  'it exports OTEL_RESOURCE_ATTRIBUTES with acs.project {string}, acs.task.id the task\'s id and acs.agent {string}',
  async ({ world }, project: string, agent: string) => {
    expect(attributePairs(launcher(world).get('OTEL_RESOURCE_ATTRIBUTES')!)).toEqual([
      `acs.project=${project}`,
      `acs.task.id=${world.current}`,
      `acs.agent=${agent}`,
    ]);
  },
);

Then('it exports TRACEPARENT in the form 00-<trace>-<span>-01', async ({ world }) => {
  const value = launcher(world).get('TRACEPARENT')!;
  expect(value).toMatch(/^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/);
  expect(value.split('-')[1]).toBe(traceId(world.current));
  world.noted.set('traceparent', value);
});

Then('the receiver got the in-development span of the task with that trace id and that span id', async ({ world }) => {
  const [, trace, span] = world.noted.get('traceparent')!.split('-');
  const stay = await spanNamed(world, 'in-development');
  expect(stay.trace_id).toBe(trace);
  expect(stay.span_id).toBe(span);
});

Then(
  'it exports OTEL_RESOURCE_ATTRIBUTES with acs.project {string} and acs.agent {string} and no acs.task.id',
  async ({ world }, project: string, agent: string) => {
    expect(attributePairs(launcher(world).get('OTEL_RESOURCE_ATTRIBUTES')!)).toEqual([`acs.project=${project}`, `acs.agent=${agent}`]);
  },
);

Then('it exports no TRACEPARENT', async ({ world }) => {
  expect(launcher(world).has('TRACEPARENT')).toBe(false);
});

Then(
  'it exports OTEL_RESOURCE_ATTRIBUTES with team {string}, acs.agent {string} and the acs keys once each',
  async ({ world }, team: string, agent: string) => {
    expect(attributePairs(launcher(world).get('OTEL_RESOURCE_ATTRIBUTES')!)).toEqual([
      `team=${team}`,
      `acs.project=${projectName}`,
      `acs.task.id=${world.current}`,
      `acs.agent=${agent}`,
    ]);
  },
);

Then('the new launcher script exports the same TRACEPARENT as the first', async ({ world }) => {
  const first = new Map<string, string>(JSON.parse(world.noted.get('first launcher')!));
  const now = await launcherExports(world, 'developer');
  expect(first.get('TRACEPARENT')).toMatch(/^00-/);
  expect(now.get('TRACEPARENT')).toBe(first.get('TRACEPARENT'));
});
