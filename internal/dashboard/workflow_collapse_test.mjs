// workflow_collapse_test.mjs checks [readCollapsedWorkflows],
// [isWorkflowCollapsed] and [toggleCollapsedWorkflow]
// (static/workflow_collapse.js), the dashboard's own per-workflow collapse
// state (ACS-112). It touches no DOM and no localStorage, so it runs
// directly under node — see TestWorkflowCollapse, which shells out to it.

import assert from "node:assert/strict";
import {
  readCollapsedWorkflows,
  isWorkflowCollapsed,
  toggleCollapsedWorkflow,
} from "./static/workflow_collapse.js";

// default: nothing stored, or storage blocked (null) — every workflow
// reads as expanded.
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows(null), "acs", "delivery"), false);
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows(""), "acs", "delivery"), false);

// malformed JSON reads the same as nothing stored, not a crash.
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows("{not json"), "acs", "delivery"), false);

// read: a stored choice for one workflow of one project does not leak to
// another workflow, or another project of the same name workflow.
const stored = JSON.stringify({ "acs:delivery": true });
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows(stored), "acs", "delivery"), true);
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows(stored), "acs", "ops"), false);
assert.equal(isWorkflowCollapsed(readCollapsedWorkflows(stored), "other", "delivery"), false);

// toggle: expanded (the default) toggles to collapsed, and back again.
let collapsed = readCollapsedWorkflows(null);
collapsed = toggleCollapsedWorkflow(collapsed, "acs", "delivery");
assert.equal(isWorkflowCollapsed(collapsed, "acs", "delivery"), true);
collapsed = toggleCollapsedWorkflow(collapsed, "acs", "delivery");
assert.equal(isWorkflowCollapsed(collapsed, "acs", "delivery"), false);

// toggle only ever touches the one project/workflow pair it names.
collapsed = toggleCollapsedWorkflow(readCollapsedWorkflows(stored), "acs", "ops");
assert.equal(isWorkflowCollapsed(collapsed, "acs", "delivery"), true, "delivery must stay collapsed");
assert.equal(isWorkflowCollapsed(collapsed, "acs", "ops"), true, "ops must now be collapsed too");

console.log("ok");
