"use strict";

const test = require("node:test");
const assert = require("node:assert/strict");
const { compare } = require("./membership.cjs");

const packages = new Map([["a", "p/a"], ["b", "p/b"]]);
const paths = new Map([["p/a/a.js", "npm-package:a"], ["p/b/b.ts", "npm-package:b"], ["outside.js", "file:outside.js"]]);

function report() {
  return Array.from(paths, ([file, id]) => {
    const [kind, key] = id.split(":");
    return {
      id, kind, key, dir: packages.get(key), members: [file],
      reason: kind === "file" ? "no-workspace-member" : undefined,
      complete: false, incomplete: [{code: "imports-not-read"}],
    };
  });
}

test("exact package, directory and file membership", () => compare(report(), packages, paths));
for (const [name, change] of Object.entries({
  "swap members without changing counts": u => { [u[0].members, u[1].members] = [u[1].members, u[0].members]; },
  "duplicate assignment": u => u[1].members.push(u[0].members[0]),
  "drop unknown": u => u.pop(),
  "hide reason": u => delete u[2].reason,
  "rename directory": u => { u[0].dir = "other"; },
  "promote imports": u => { u[1].complete = true; },
  "invent an empty package": u => u.push({...u[0], key: "c", id: "npm-package:c", dir: "p/c", members: []}),
})) {
  test(name, () => {
    const units = report();
    change(units);
    assert.throws(() => compare(units, packages, paths), assert.AssertionError);
  });
}
