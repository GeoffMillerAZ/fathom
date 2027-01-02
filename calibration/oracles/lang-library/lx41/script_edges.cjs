"use strict";

// Independent regrouping of deps rows. Read lockfiles with npm's virtual
// tree, without checkout, installation, network access or subject code.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { spawnSync } = require("node:child_process");
const { createRequire, findPackageJSON } = require("node:module");
const { pathToFileURL } = require("node:url");
const { project } = require("./membership.cjs");
const pins = require("../lp2-56e/pins.json").subjects.filter(p => p.ecosystem === "npm");

function compare(report, owners, rows, declared, version) {
  const all = new Map(), seen = new Map(), counts = new Map(), pins = new Map();
  const sizes = {cross: 0, internal: 0, external: 0, runtime: 0, data: 0, unresolved: 0, pinned: 0, native: 0, exact: 0};
  assert.equal(report.script_edges, true);
  assert.deepEqual(report.skipped, []);
  for (const u of report.units) {
    assert(!all.has(u.id));
    all.set(u.id, u);
    for (const f of u.members) {
      assert(!seen.has(f), f);
      seen.set(f, u.id);
    }
  }
  assert.deepEqual(seen, owners);
  assert.equal(rows.length, owners.size);
  assert.deepEqual(new Set(rows.map(r => r.path)), new Set(owners.keys()));
  for (const f of rows) {
    const from = owners.get(f.path);
    for (const e of f.edges || []) {
      let to = "";
      switch (e.resolution) {
        case "external":
        case "runtime":
          to = "ext:" + e.to;
          sizes[e.resolution]++;
          if (e.version) {
            if (!pins.has(to)) pins.set(to, new Set());
            pins.get(to).add(e.version);
            sizes.pinned++;
            const {locked, declared} = version(f.path, e);
            if (locked) {
              assert.equal(e.version, locked, f.path + " " + e.to);
              sizes.native++;
            } else if (declared) {
              assert.equal(e.version, declared, f.path + " " + e.to);
              sizes.exact++;
            }
          }
          break;
        case "file":
          to = owners.get(e.to) || "file:" + e.to;
          if (to === from) sizes.internal++;
          else if (owners.has(e.to)) sizes.cross++;
          else sizes.data++;
          break;
        default:
          sizes.unresolved++;
      }
      if (to) assert(all.has(to), to);
      const key = JSON.stringify([from, to, e.kind]);
      if (!counts.has(key)) counts.set(key, {n: 0, files: new Set()});
      const entry = counts.get(key);
      entry.n++;
      entry.files.add(f.path);
    }
  }
  for (const u of all.values()) {
    assert.deepEqual(u.pins || [], [...(pins.get(u.id) || [])].sort(), u.id);
  }
  assert.deepEqual(report.edges.filter(e => e.kind === "declared"), declared);
  function check(from, to, e) {
    const key = JSON.stringify([from, to, e.kind]);
    const entry = counts.get(key);
    assert(entry, key);
    assert.equal(e.file_edges, entry.n, key);
    assert.equal(e.member_files, entry.files.size, key);
    counts.delete(key);
  }
  for (const e of report.edges) if (e.kind !== "declared") {
    assert.notEqual(e.from, e.to);
    check(e.from, e.to, e);
  }
  for (const e of report.internal) check(e.unit, e.unit, e);
  for (const e of report.unresolved) check(e.unit, "", e);
  assert.equal(counts.size, 0, JSON.stringify(counts.keys().next().value));
  return {...sizes, distinctPins: [...pins.values()].reduce((n, p) => n + p.size, 0)};
}
module.exports = {compare};

async function run(repos, scratch, npm, cli, before) {
  const load = createRequire(fs.realpathSync(npm));
  const Arborist = load("@npmcli/arborist");
  const parse = load("npm-package-arg");
  const mapWorkspaces = load("@npmcli/map-workspaces");
  console.log(process.version, load("npm/package.json").version, load("@npmcli/arborist/package.json").version, load("npm-package-arg/package.json").version);
  for (const pin of pins) {
    const key = pin.name.replace("/", "--");
    const root = path.join(fs.realpathSync(scratch), key);
    const files = project(path.join(repos, key), pin.commit, root, true);
    const pkg = JSON.parse(fs.readFileSync(path.join(root, "package.json"), "utf8"));
    const packages = await mapWorkspaces({cwd: root, pkg});
    const owners = new Map(), dirs = new Map(), manifests = new Map();
    for (const file of files) {
      const p = findPackageJSON(pathToFileURL(path.join(root, file)), pathToFileURL(__filename));
      assert(p && p.startsWith(root + path.sep));
      const dir = path.dirname(p);
      if (!manifests.has(dir)) manifests.set(dir, JSON.parse(fs.readFileSync(p, "utf8")));
      const name = manifests.get(dir)?.name;
      dirs.set(file, path.relative(root, dir));
      owners.set(file, name && packages.get(name) === dir ? "npm-package:" + name : "file:" + file);
    }
    const tree = fs.existsSync(path.join(root, "package-lock.json")) ?
      await new Arborist({path: root, offline: true, ignoreScripts: true}).loadVirtual() : null;
    function version(file, e) {
      const parts = e.to.slice("npm:".length).split("/");
      const name = parts.slice(0, parts[0].startsWith("@") ? 2 : 1).join("/");
      const dir = dirs.get(file);
      const locked = tree?.inventory.get(dir)?.resolve(name)?.version;
      if (locked) return {locked};
      // A sample outside the root installation may declare an exact
      // version. Never treat a range as a pin or count this as installed.
      const manifest = manifests.get(path.join(root, dir));
      for (const group of ["dependencies", "devDependencies", "optionalDependencies", "peerDependencies"]) {
        const spec = manifest?.[group]?.[name];
        if (spec === e.version && parse.resolve(name, spec).type === "version") return {declared: spec};
      }
      return {};
    }
    const limited = [];
    const read = (bin, verb, args) => {
      const result = spawnSync(bin, [verb, "-root", root, ...args], {maxBuffer: 256 << 20});
      assert.ifError(result.error);
      const doc = JSON.parse(result.stdout);
      if (verb === "deps" && result.status === 1) {
        assert.equal(result.stderr.toString().trim(), "fathom-lang: one or more dependency files could not be read");
        const skips = doc.files.filter(f => f.unknowns?.some(u => u.code === "read-limit"));
        assert(skips.length && skips.every(f => !f.complete), "unexpected dependency read failure");
        limited.push(...skips.map(f => f.path));
      } else {
        assert.equal(result.status, 0, result.stderr.toString());
      }
      return doc;
    };
    const flags = ["-max-files", String(files.length)];
    const baseline = read(before, "rollup", flags);
    const current = read(cli, "rollup", flags);
    assert.deepEqual(current, baseline);
    const report = read(cli, "rollup", [...flags, "-script-edges"]);
    const drift = doc => doc.units.filter(u => u.kind === "npm-package").map(u => [u.id, u.drift]);
    assert.deepEqual(drift(report), drift(baseline));
    const rows = [];
    for (let i = 0; i < files.length; i += 512) {
      for (const f of read(cli, "deps", ["--", ...files.slice(i, i + 512)]).files) {
        rows.push({path: f.path, edges: (f.edges || []).map(({kind, resolution, to, version}) => ({kind, resolution, to, version}))});
      }
    }
    for (const file of limited) {
      const u = report.units.find(u => u.id === owners.get(file));
      assert(!u.complete && u.incomplete.some(c => c.code === "member-incomplete" && c.path === file));
    }
    const counts = compare(report, owners, rows, baseline.edges, version);
    console.log(JSON.stringify({name: pin.name, files: files.length, declared: baseline.edges.length, limited, ...counts}));
  }
}

if (require.main === module) {
  assert.equal(process.argv.length, 7, "expected BARE_REPOS EMPTY_DIR NPM FATHOM_LANG BASELINE");
  run(...process.argv.slice(2)).catch(err => { console.error(err); process.exitCode = 1; });
}
