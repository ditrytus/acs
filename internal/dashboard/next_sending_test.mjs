import assert from "node:assert/strict";
import { elapsedLine } from "./next/sending-state.js";

const at = (ms, more) => elapsedLine({ action: "move", since: 1000, ...more }, 1000 + ms);

assert.equal(at(1999), "", "a young request has no line");
assert.equal(at(2000), "Moving for 2s");
assert.equal(at(40_500), "Moving for 40s");
assert.equal(at(125_000), "Moving for 2m 5s");
assert.equal(elapsedLine({ action: "close", since: 0 }, 3000), "Closing for 3s");
assert.equal(elapsedLine({ action: "close", word: "Acknowledging…", since: 0 }, 3000), "Acknowledging for 3s");

assert.equal(at(40_000, { running: {} }), "Moving for 40s", "the server knows of nothing that runs");
assert.equal(at(40_000, { running: { kind: "check", name: "make test" } }), "a check runs (make test), 40s");
assert.equal(at(3000, { running: { kind: "script", name: "pr-ready" } }), "a script runs (pr-ready), 3s");
assert.equal(
  at(3000, { running: { kind: "check", name: `${"x".repeat(70)}` } }),
  `a check runs (${"x".repeat(60)}…), 3s`,
  "a long command is cut",
);
assert.equal(at(3000, { running: { kind: "check", name: "set -e\nmake test" } }), "a check runs (set -e…), 3s");
