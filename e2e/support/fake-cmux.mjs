// A fake cmux for the suite: it keeps workspaces, surfaces and groups in the
// JSON state file that CMUX_FAKE_STATE names, answers the listings from it,
// and appends every invocation, as one JSON array of arguments per line, to
// the file that CMUX_FAKE_LOG names. A project of the suite starts it from a
// script named "cmux" that it writes; the Go tests start it by fake-cmux.sh.
import { appendFileSync, existsSync, readFileSync, renameSync, writeFileSync } from 'node:fs';

const stateFile = process.env.CMUX_FAKE_STATE;
const logFile = process.env.CMUX_FAKE_LOG;
const argv = process.argv.slice(2);
if (logFile) appendFileSync(logFile, JSON.stringify(argv) + '\n');

const empty = { next: 1, workspaces: [], groups: [], surfaces: {} };
const read = existsSync(stateFile) ? readFileSync(stateFile, 'utf8') : '';
const state = read ? JSON.parse(read) : structuredClone(empty);

// Calls of the fake overlap. A rename puts a whole state in place, so no call
// reads a part of one, and a call that changed nothing writes nothing over the
// change of another.
const save = () => {
  const next = JSON.stringify(state, null, 1);
  if (next === read) return;
  const draft = `${stateFile}.${process.pid}`;
  writeFileSync(draft, next);
  renameSync(draft, stateFile);
};
const fail = (kind, message) => {
  process.stderr.write(`Error: ${kind}: ${message}\n`);
  process.exit(1);
};
const out = (text) => process.stdout.write(text + '\n');

const [command, ...rest] = argv;
const flags = {};
const positional = [];
for (let i = 0; i < rest.length; i++) {
  if (rest[i].startsWith('--')) {
    flags[rest[i].slice(2)] = rest[++i] ?? '';
  } else {
    positional.push(rest[i]);
  }
}

const workspace = (ref) => {
  const w = state.workspaces.find((x) => x.ref === ref);
  if (!w) fail('not_found', 'Workspace not found');
  return w;
};
const surface = (w, ref) => {
  const s = w.surfaces.find((x) => x.ref === ref);
  if (!s) fail('not_found', 'Surface not found');
  return s;
};
const target = (w) => (flags.surface ? surface(w, flags.surface) : (w.surfaces.find((s) => s.selected) ?? w.surfaces[0]));
const newRef = (kind) => `${kind}:${state.next++}`;
const reindex = () => state.workspaces.forEach((w, i) => (w.index = i));
const newSurface = (title, command) => ({ ref: newRef('surface'), title, command: command ?? '', selected: false, screen: '' });

// state.failNext = {command, message} makes the next call of that command
// fail once, and closes the workspace it names, as when a workspace closes
// after a listing.
if (state.failNext?.command === command) {
  const { message } = state.failNext;
  delete state.failNext;
  state.workspaces = state.workspaces.filter((w) => w.ref !== flags.workspace);
  reindex();
  save();
  fail('not_found', message);
}

switch (command) {
  case 'list-workspaces':
    out(
      JSON.stringify({
        window_ref: 'window:1',
        workspaces: state.workspaces.map((w) => ({
          ref: w.ref,
          custom_title: w.title,
          description: w.description || null,
          index: w.index,
        })),
      }),
    );
    break;
  case 'workspace-group': {
    const [sub] = positional.length ? positional : [rest[0]];
    const g = { ...flags };
    if (rest[0] === 'list') {
      out(JSON.stringify({ groups: state.groups.map((x) => ({ ref: x.ref, name: x.name, member_workspace_refs: x.members })) }));
    } else if (rest[0] === 'create') {
      const grp = { ref: newRef('workspace_group'), name: g.name, members: g.from ? [g.from] : [] };
      state.groups.push(grp);
      out(`OK ${grp.ref}`);
    } else if (rest[0] === 'add') {
      const grp = state.groups.find((x) => x.ref === g.group);
      if (!grp) fail('not_found', 'Group not found');
      grp.members.push(g.workspace);
      out(`OK ${grp.ref}`);
    } else {
      fail('invalid_params', `unknown workspace-group ${sub}`);
    }
    break;
  }
  case 'new-workspace': {
    const w = {
      ref: newRef('workspace'),
      title: flags.name ?? '',
      description: flags.description ?? '',
      cwd: flags.cwd ?? '',
      index: state.workspaces.length,
      surfaces: [],
    };
    const s = newSurface(flags.name ?? 'Terminal', flags.command);
    s.selected = true;
    w.surfaces.push(s);
    state.workspaces.push(w);
    if (flags.group) {
      const grp = state.groups.find((x) => x.ref === flags.group);
      if (!grp) fail('not_found', 'Group not found');
      grp.members.push(w.ref);
    }
    out(`OK ${w.ref}`);
    break;
  }
  case 'new-surface': {
    const w = workspace(flags.workspace);
    const s = newSurface('Terminal', flags.command);
    w.surfaces.push(s);
    out(`OK ${s.ref} pane:1 ${w.ref}`);
    break;
  }
  case 'list-pane-surfaces': {
    const w = workspace(flags.workspace);
    out(
      JSON.stringify({
        pane_ref: 'pane:1',
        window_ref: 'window:1',
        workspace_ref: w.ref,
        surfaces: [...w.surfaces, ...(w.ghosts ?? [])].map((s, i) => ({ index: i, ref: s.ref, selected: s.selected, title: s.title, type: 'terminal' })),
      }),
    );
    if (w.ghosts) {
      delete w.ghosts;
      save();
    }
    break;
  }
  case 'rename-tab':
    surface(workspace(flags.workspace), flags.surface).title = flags.title ?? positional[0];
    out('OK');
    break;
  case 'workspace-action': {
    const w = workspace(flags.workspace);
    if (flags.action === 'set-description') w.description = flags.description;
    else if (flags.action === 'rename') w.title = flags.title;
    else fail('invalid_params', `unsupported action ${flags.action}`);
    out('OK');
    break;
  }
  case 'close-surface': {
    const w = workspace(flags.workspace);
    const s = surface(w, flags.surface);
    if (w.surfaces.length === 1) fail('invalid_state', 'Cannot close the last surface');
    w.surfaces = w.surfaces.filter((x) => x !== s);
    // state.relistClosed makes the next listing of the workspace show the
    // surface once more, as cmux does for a surface that a call just closed.
    if (state.relistClosed) w.ghosts = [...(w.ghosts ?? []), s];
    out('OK');
    break;
  }
  case 'close-workspace': {
    const w = workspace(flags.workspace);
    state.workspaces = state.workspaces.filter((x) => x !== w);
    state.groups.forEach((g) => (g.members = g.members.filter((m) => m !== w.ref)));
    reindex();
    out(`OK ${w.ref}`);
    break;
  }
  case 'reorder-workspace': {
    const w = workspace(flags.workspace);
    state.workspaces = state.workspaces.filter((x) => x !== w);
    state.workspaces.splice(Number(flags.index), 0, w);
    reindex();
    out('OK');
    break;
  }
  case 'select-workspace':
    workspace(flags.workspace);
    out(JSON.stringify({ window_ref: 'window:1', workspace_ref: flags.workspace }));
    break;
  case 'focus-panel': {
    const w = workspace(flags.workspace);
    const s = surface(w, flags.panel);
    w.surfaces.forEach((x) => (x.selected = x === s));
    out('OK');
    break;
  }
  case 'focus-window':
    out('OK');
    break;
  case 'read-screen':
    out(target(workspace(flags.workspace)).screen);
    break;
  case 'send': {
    // The text lands in the input box and stays there: the fake harness never
    // submits it. A step plays the harness and logs the turn start.
    target(workspace(flags.workspace)).screen = `❯ ${positional.join(' ')}`;
    out('OK');
    break;
  }
  case 'send-key':
    target(workspace(flags.workspace));
    out('OK');
    break;
  default:
    fail('invalid_params', `fake cmux does not know ${command}`);
}
save();
