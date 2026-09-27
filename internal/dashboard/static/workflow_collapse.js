// workflow_collapse.js: the dashboard's own per-workflow collapse state
// (ACS-112), kept apart from app.js because it touches no DOM or
// localStorage — [readCollapsedWorkflows], [isWorkflowCollapsed] and
// [toggleCollapsedWorkflow] are what a stored blob, a project name and a
// workflow name decide together, so they can run, and be tested, without a
// browser (see ../workflow_collapse_test.mjs, run through node by
// TestWorkflowCollapse in workflow_collapse_test.go).

// collapsedWorkflowKey returns the key one workflow of one project uses
// inside the stored object: the collapsed state is kept per project and
// per workflow name, so two projects, or two workflows, never collide.
export function collapsedWorkflowKey(project, workflow) {
  return `${project}:${workflow}`;
}

// readCollapsedWorkflows parses raw — the whole stored blob, or null for no
// stored choice at all — into the set of workflows that are collapsed,
// keyed by [collapsedWorkflowKey]. Malformed JSON reads the same as null:
// every workflow defaults to expanded, the same as a blocked storage that
// never wrote one in the first place.
export function readCollapsedWorkflows(raw) {
  if (!raw) return {};
  try {
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" ? parsed : {};
  } catch {
    return {};
  }
}

// isWorkflowCollapsed reports whether workflow of project is collapsed,
// given collapsed, [readCollapsedWorkflows]'s own return value: true only
// once a click actually collapsed it. The default, with nothing stored for
// it at all, is expanded.
export function isWorkflowCollapsed(collapsed, project, workflow) {
  return collapsed[collapsedWorkflowKey(project, workflow)] === true;
}

// toggleCollapsedWorkflow returns the stored object that follows a click on
// project's own workflow's bar: the opposite of its current state in
// collapsed. A workflow that becomes expanded (the default) is deleted
// from the object rather than written as false, so the stored blob only
// ever grows for a workflow a human actually collapsed.
export function toggleCollapsedWorkflow(collapsed, project, workflow) {
  const key = collapsedWorkflowKey(project, workflow);
  const next = { ...collapsed };
  if (next[key]) {
    delete next[key];
  } else {
    next[key] = true;
  }
  return next;
}
