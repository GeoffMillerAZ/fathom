"use strict";

// Replay the npm subjects of LP2-56e offline. Never load code from a subject.
const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const fs = require("node:fs");
const { createRequire, findPackageJSON } = require("node:module");
const path = require("node:path");
const { pathToFileURL } = require("node:url");
const pins = require("../lp2-56e/pins.json").subjects.filter(p => p.ecosystem === "npm");
const read = file => JSON.parse(fs.readFileSync(file, "utf8"));
const script = /\.(?:[cm]?[jt]s|[jt]sx)$/;

function compare(units, packages, paths) {
  const seen = new Map(), dirs = new Map(), ids = new Set();
  for (const u of units) {
    assert.equal(u.id, u.kind + ":" + u.key);
    assert(!ids.has(u.id), "duplicate unit " + u.id);
    ids.add(u.id);
    assert.equal(u.complete, false);
    assert(u.incomplete.some(c => c.code === "imports-not-read"));
    if (u.kind === "npm-package") {
      dirs.set(u.key, u.dir);
    } else {
      assert.equal(u.kind, "file");
      assert.equal(u.reason, "no-workspace-member");
      assert.deepEqual(u.members, [u.key]);
    }
    for (const f of u.members) {
      assert(!seen.has(f), "duplicate file " + f);
      assert.equal(u.id, paths.get(f), f);
      seen.set(f, u.id);
    }
  }
  assert.deepEqual(dirs, packages);
  assert.equal(seen.size, paths.size);
}
module.exports = { compare, project };

// Project regular scripts, manifests and optionally the root npm lock. Use Git blobs to avoid
// checkout filters, symlink traversal, lifecycle scripts and local changes.
function project(repo, commit, root, withRootLock = false) {
  const git = (args, input) => execFileSync("git", ["-C", repo, ...args], {
    input, maxBuffer: 128 << 20, env: {...process.env, GIT_NO_LAZY_FETCH: "1", GIT_NO_REPLACE_OBJECTS: "1"},
  });
  const files = [];
  for (const entry of git(["ls-tree", "-rz", commit]).toString().split("\0")) {
    if (!entry) continue;
    const sep = entry.indexOf("\t");
    const [mode, type, oid] = entry.slice(0, sep).split(" ");
    const file = entry.slice(sep + 1);
    if (type !== "blob" || !["100644", "100755"].includes(mode)) continue;
    if (file.split("/").includes("node_modules")) continue;
    if (!script.test(file) && path.basename(file) !== "package.json" && !(withRootLock && file === "package-lock.json")) continue;
    assert(file.split("/").every(p => p && ![".", "..", ".git"].includes(p.toLowerCase())));
    files.push({file, oid});
  }
  const data = git(["cat-file", "--batch"], files.map(f => f.oid + "\n").join(""));
  fs.mkdirSync(root);
  let off = 0;
  for (const { file, oid } of files) {
    const end = data.indexOf(10, off);
    const [id, kind, size] = data.toString("ascii", off, end).split(" ");
    assert(id === oid && kind === "blob" && end >= off);
    const dest = path.join(root, file);
    fs.mkdirSync(path.dirname(dest), {recursive: true});
    off = end + 1 + Number(size);
    assert.equal(data[off++], 10);
    fs.writeFileSync(dest, data.subarray(end + 1, off - 1), {flag: "wx"});
  }
  assert.equal(off, data.length);
  return files.map(f => f.file).filter(f => script.test(f));
}

async function run(repos, scratch, npm, cli) {
  const load = createRequire(fs.realpathSync(npm));
  const mapWorkspaces = load("@npmcli/map-workspaces");
  console.log(process.version, load("npm/package.json").version, load("@npmcli/map-workspaces/package.json").version);
  const totals = {js: [0, 0, 0, 0, 0], ts: [0, 0, 0, 0, 0]};
  let count = 0;
  for (const pin of pins) {
    const key = pin.name.replace("/", "--");
    const root = path.join(fs.realpathSync(scratch), key);
    const files = project(path.join(repos, key), pin.commit, root);
    const packages = await mapWorkspaces({cwd: root, pkg: read(path.join(root, "package.json"))});
    count += packages.size;
    const paths = new Map();
    const groups = {js: {all: new Set(), named: new Set(), owners: new Set()}, ts: {all: new Set(), named: new Set(), owners: new Set()}};
    for (const f of files) {
      const dialect = /\.[cm]?tsx?$/.test(f) ? "ts" : "js";
      const group = groups[dialect], counts = totals[dialect];
      const manifest = findPackageJSON(pathToFileURL(path.join(root, f)), pathToFileURL(__filename));
      assert(manifest && manifest.startsWith(root + path.sep));
      const name = read(manifest)?.name;
      const named = typeof name === "string" && name.length > 0;
      group.all.add(manifest);
      if (named) group.named.add(manifest);
      const member = named && packages.get(name) === path.dirname(manifest);
      if (member) group.owners.add(manifest);
      paths.set(f, member ? "npm-package:" + name : "file:" + f);
      counts[0]++;
      if (member) counts[1]++;
    }
    for (const d of Object.keys(groups)) {
      totals[d][2] += groups[d].named.size;
      totals[d][3] += groups[d].owners.size;
      totals[d][4] += groups[d].all.size;
    }
    const report = JSON.parse(execFileSync(cli, ["rollup", "-root", root, "-max-files", "1"], {maxBuffer: 64 << 20}));
    compare(report.units, new Map([...packages].map(([name, dir]) => [name, path.relative(root, dir)])), paths);
    console.log(pin.name, files.length, packages.size);
  }
  console.log("packages", count, "files, assigned, named manifests, member manifests, all manifests", totals);
}

if (require.main === module) {
  assert.equal(process.argv.length, 6, "expected BARE_REPOS EMPTY_DIR NPM FATHOM_LANG");
  run(...process.argv.slice(2)).catch(err => { console.error(err); process.exitCode = 1; });
}
