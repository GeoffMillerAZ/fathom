// Grades `fathom-lang lockfile` against `npm query --package-lock-only` on pinned public projects.
// Usage: node grade.js FATHOM_LANG_BINARY NEW_EMPTY_DIRECTORY
// Fetching needs the network. The npm queries run offline with scripts off. Only counts and paths are printed.
const fs = require("fs");
const path = require("path");
const assert = require("assert");
const { execFileSync } = require("child_process");

const projects = [
  ["npm/cli", "7acc37758c66bd6c7fb04d80e21b61c2e886a71a"],
  ["lerna/lerna", "28d09c00e46d4a4f02f527e1ecaf241113c03886"],
  ["open-telemetry/opentelemetry-js", "a1964c49a33c94bad4b89a8639a805c1a8849e7f"],
  ["nestjs/nest", "4f555bf9f80a5ca229f84780bdea7d0196f8d514"],
  ["axios/axios", "c044b62edc4eca49a19928a12cd480d706054e9f"],
];

const [binary, work] = process.argv.slice(2).map((p) => path.resolve(p));
const run = (cmd, args, cwd) => execFileSync(cmd, args, { cwd, maxBuffer: 1 << 28 }).toString();
const total = {};
const add = (row, key, n) => {
  row[key] = (row[key] || 0) + n;
  total[key] = (total[key] || 0) + n;
};
let failed = 0;

for (const [name, sha] of projects) {
  const dir = path.join(work, name.replace("/", "-"));
  fs.mkdirSync(dir, { recursive: true });
  run("git", ["init", "-q"], dir);
  run("git", ["sparse-checkout", "set", "--no-cone", "package.json", "package-lock.json", "!node_modules/"], dir);
  run("git", ["fetch", "-q", "--depth", "1", "--filter=blob:none", `https://github.com/${name}`, sha], dir);
  run("git", ["checkout", "-q", "FETCH_HEAD"], dir);

  const file = path.join(dir, "package-lock.json");
  const source = fs.readFileSync(file);
  const lock = JSON.parse(source).packages;
  const out = run(binary, ["lockfile", file], dir);
  assert.strictEqual(run(binary, ["lockfile", file], dir), out, "rerun differs");
  const entries = JSON.parse(out).entries;
  const query = (selector) =>
    JSON.parse(run("npm", ["query", selector, "--package-lock-only", "--offline", "--ignore-scripts", "--json"], dir));

  const row = {};
  const fail = (what, at) => {
    failed++;
    if (failed <= 20) console.log("FAIL", name, what, at);
  };
  if (entries.length !== Object.keys(lock).length) fail("entry count", entries.length);
  const mine = new Map();
  for (const e of entries) {
    try {
      assert.deepStrictEqual(JSON.parse(source.subarray(e.start_byte, e.end_byte)), lock[e.path]);
    } catch {
      fail("range", e.path);
    }
    add(row, "entries", 1);
    if (e.link) add(row, "links", 1);
    else mine.set(e.path, e);
  }
  const native = query("*");
  const seen = new Set();
  for (const n of native) {
    seen.add(n.location);
    const e = mine.get(n.location);
    add(row, "native", 1);
    if (!e) {
      fail("native only", n.location);
      continue;
    }
    if (e.name !== n.name) fail("name", n.location);
    if (e.version !== n.version) fail("version", n.location);
    if (e.dev !== n.dev) fail("dev", n.location);
    if (e.bundled !== n.inBundle) fail("bundled", n.location);
    if (e.install_name) add(row, "renamed", 1);
  }
  for (const p of mine.keys()) if (!seen.has(p)) fail("ours only", p);
  // A link has no row in npm query. Its target must have one.
  for (const e of entries) if (e.link && !seen.has(lock[e.path].resolved)) fail("link target", e.path);
  // npm query prints no optional or peer mark, so these are held to the flags Node parses from the file.
  // A link takes the flags of its target.
  for (const e of entries) {
    const written = lock[e.link ? lock[e.path].resolved : e.path] || {};
    for (const [mark, key] of [["optional", "optional"], ["peer", "peer"], ["dev_optional", "devOptional"]]) {
      if (e[mark] !== (written[key] === true)) fail("written " + mark, e.path);
    }
  }
  for (const mark of ["dev", "optional", "peer", "bundled"]) add(row, mark, [...mine.values()].filter((e) => e[mark]).length);
  // .optional and .peer select by the kind of an incoming edge, so they hold more than the marks.
  // Every marked entry must be selected.
  for (const mark of ["optional", "peer"]) {
    const selected = new Set(query("." + mark).map((n) => n.location));
    for (const e of mine.values()) if (e[mark] && !selected.has(e.path)) fail(mark, e.path);
    add(row, mark + "_selected", selected.size);
  }
  console.log(name, sha, JSON.stringify(row));
}
console.log("total", JSON.stringify(total));
console.log("npm", run("npm", ["-v"], work).trim(), "node", process.version);
const short = total.native < 5000 || total.dev < 1000 || total.optional < 100 || total.links < 20;
console.log("failures", failed, short ? "SHORT" : "");
process.exit(failed || short ? 1 : 0);
