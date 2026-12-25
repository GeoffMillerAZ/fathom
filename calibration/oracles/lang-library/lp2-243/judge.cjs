// node judge.cjs TOOLS TREE MANAGER ROWS_JSONL [PNPM_LIST_JSON]
// Compares each pinned version the reader gave a probe with what the package
// manager's lister (pnpm) or lockfile parser (Yarn) gives that importer.
const fs = require('fs');
const path = require('path');
const [tools, treeArg, manager, rowsFile, listFile] = process.argv.slice(2);
const tree = fs.realpathSync(treeArg);
const need = (m) => require(path.join(tools, 'node_modules', m));
const read = (f) => fs.readFileSync(path.join(tree, f), 'utf8');
const sections = ['optionalDependencies', 'dependencies', 'devDependencies', 'peerDependencies'];
const rows = fs.readFileSync(rowsFile, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l));

// theirs gives importer folder -> a function from a dependency name to "name@version" or ''.
const theirs = new Map();
const exact = /^\d+\.\d+\.\d+(-[\w.-]+)?(\+[\w.-]+)?$/;
const answer = (name, version) => (exact.test(version || '') ? name + '@' + version : '');
if (manager === 'pnpm') {
  for (const p of JSON.parse(fs.readFileSync(listFile, 'utf8'))) {
    const all = { ...p.peerDependencies, ...p.devDependencies, ...p.dependencies, ...p.optionalDependencies };
    theirs.set(path.relative(tree, fs.realpathSync(p.path)) || '.',
      (n) => (all[n] ? answer(all[n].from || n, all[n].version.split('(')[0]) : ''));
  }
} else {
  const root = JSON.parse(read('package.json'));
  const patterns = [].concat((root.workspaces && (root.workspaces.packages || root.workspaces)) || []);
  const members = new Set(['.']);
  for (const p of patterns) for (const d of fs.globSync(p, { cwd: tree })) if (fs.existsSync(path.join(tree, d, 'package.json'))) members.add(path.normalize(d));
  // entryOf reads one yarn.lock, in the classic or the Berry format.
  const entryOf = (file) => {
    const text = read(file);
    if (!text.includes('\n__metadata:')) {
      const lock = need('@yarnpkg/lockfile').parse(text).object;
      return (n, spec) => {
        const got = lock[n + '@' + spec];
        const alias = /^npm:(@?[^@]+)/.exec(spec);
        return got ? answer(alias ? alias[1] : n, got.version) : '';
      };
    }
    const lock = new Map();
    for (const [key, value] of Object.entries(need('@yarnpkg/parsers').parseSyml(text))) {
      for (const d of key.split(', ')) lock.set(d, value);
    }
    return (n, spec) => {
      const got = lock.get(n + '@' + (spec.startsWith('npm:') ? spec : 'npm:' + spec)) || lock.get(n + '@' + spec);
      const at = got && /^(@?[^@]+)@npm:/.exec(got.resolution);
      return at ? answer(at[1], got.version) : '';
    };
  };
  // A folder that is no member and has its own yarn.lock is installed by it.
  for (const row of rows) {
    if (row.row === 'file' && !members.has(path.dirname(row.path)) && fs.existsSync(path.join(tree, path.dirname(row.path), 'yarn.lock'))) {
      members.add(path.dirname(row.path));
    }
  }
  for (const dir of members) {
    const m = JSON.parse(read(path.join(dir, 'package.json')));
    const own = path.join(dir, 'yarn.lock');
    const entry = entryOf(fs.existsSync(path.join(tree, own)) ? own : 'yarn.lock');
    theirs.set(dir, (n) => {
      const s = sections.find((s) => m[s] && m[s][n]);
      return s ? entry(n, m[s][n]) : '';
    });
  }
}

const out = { pairs: 0, equal: 0, wrong: [], notGiven: 0, unjudged: 0 };
for (const e of rows) {
  if (e.row !== 'edge' || e.kind !== 'import' || path.basename(e.from) !== '__lp2243__.ts') continue;
  const dir = path.dirname(e.from);
  const mine = e.resolution === 'external' && e.version ? e.to.slice(4) + '@' + e.version : '';
  const judge = theirs.get(dir);
  if (!judge) { if (mine) out.unjudged++; continue; }
  const want = judge(e.raw);
  if (mine) {
    out.pairs++;
    if (mine === want) out.equal++; else out.wrong.push([dir, e.raw]);
  } else if (want && e.resolution !== 'file') out.notGiven++;
}
out.wrong.sort();
console.log(JSON.stringify(out));
