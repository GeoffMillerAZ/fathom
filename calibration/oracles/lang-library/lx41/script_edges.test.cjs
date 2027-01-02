"use strict";

const assert = require("node:assert/strict");
const { test } = require("node:test");
const { compare } = require("./script_edges.cjs");

const a = "npm-package:a", b = "file:b.ts", ext = "ext:npm:mod";
const owners = new Map([["a.js", a], ["b.ts", b]]);
const rows = [
  {path: "a.js", edges: [
    {kind: "import", resolution: "file", to: "b.ts"},
    {kind: "import", resolution: "file", to: "a.js"},
    {kind: "import", resolution: "external", to: "npm:mod", version: "1.2.3"},
  ]},
  {path: "b.ts", edges: [{kind: "import", resolution: "unknown"}]},
];
const count = {kind: "import", file_edges: 1, member_files: 1};
const baseline = {
  script_edges: true, skipped: [],
  units: [{id: a, members: ["a.js"]}, {id: b, members: ["b.ts"]}, {id: ext, members: [], pins: ["1.2.3"]}],
  edges: [{from: a, to: b, ...count}, {from: a, to: ext, ...count}],
  internal: [{unit: a, ...count}],
  unresolved: [{unit: b, ...count}],
};
const run = (doc, version = "1.2.3") => compare(doc, owners, rows, [], () => ({locked: version}));

test("check reader edges and distinguish missing native evidence", () => {
  assert.equal(run(baseline).native, 1);
  assert.equal(run(baseline, null).native, 0);
  const exact = compare(baseline, owners, rows, [], () => ({declared: "1.2.3"}));
  assert.equal(exact.exact, 1);
  assert.equal(exact.native, 0);
  assert.throws(() => compare(baseline, owners, rows, [], () => ({locked: "9.9.9", declared: "1.2.3"})), assert.AssertionError);
  assert.throws(() => run(baseline, "4.5.6"), assert.AssertionError);
});
for (const [name, change] of Object.entries({
  "missing member": r => r.units[1].members.pop(),
  "invented pin": r => r.units[0].pins = ["9.8.7"],
  "omitted pin": r => r.units[2].pins.pop(),
  "reversed import": r => [r.edges[0].from, r.edges[0].to] = [b, a],
  "extra source file": r => r.edges[0].member_files++,
  "wrong edge kind": r => r.edges[0].kind = "config-ref",
  "duplicate": r => r.edges.push(r.edges[0]),
  "lost internal": r => r.internal.pop(),
  "omitted unresolved": r => r.unresolved.pop(),
})) {
  test("reject " + name, () => {
    const doc = structuredClone(baseline);
    change(doc);
    assert.throws(() => run(doc), assert.AssertionError);
  });
}
