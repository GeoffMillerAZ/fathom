// Grader for the module-level names of JavaScript and TypeScript files. The
// names come from the TypeScript compiler, never from the reader. Every name
// must be listed by `extract` or its file must read incomplete. A file that only
// reports syntax errors does not read incomplete, so its names count as unlisted.
// Usage: node names.js BIN CORPUS OUT TYPESCRIPT_MODULE PINS
// PINS names a file of "owner/project commit licence" lines. CORPUS holds one
// clone per project, named as the project.
'use strict';
const fs = require('fs'), path = require('path'), cp = require('child_process'), crypto = require('crypto');
const [bin, corpus, out, tsPath, pins] = process.argv.slice(2);
const ts = require(path.resolve(tsPath));
// Selection rule: per project, the tracked files of these extensions in the
// order of the SHA-1 of their path, at most this many.
const extensions = /\.(js|mjs|cjs|jsx|ts|tsx)$/, quota = 2500, batch = 40;
const git = (d, ...a) => cp.execFileSync('git', ['-C', d, ...a], {maxBuffer: 1 << 28});
const sha = s => crypto.createHash('sha1').update(s).digest('hex');

// The names the statements of the file bind: name, line, construct and depth.
function bound(file, src) {
  const sf = ts.createSourceFile(file, src, ts.ScriptTarget.Latest, true);
  const found = [];
  const add = (name, what, depth) => found.push({name: name.text, line: sf.getLineAndCharacterOfPosition(name.getStart(sf)).line + 1, what, depth});
  const binding = (name, what, depth) => {
    if (ts.isIdentifier(name)) return add(name, what, depth);
    for (const e of name.elements) if (!ts.isOmittedExpression(e)) binding(e.name, what, depth + 1);
  };
  // A var in any block or loop head outside a function or namespace.
  const hoisted = n => {
    if (ts.isFunctionLike(n) || ts.isClassLike(n) || ts.isModuleDeclaration(n)) return;
    if (ts.isVariableDeclarationList(n) && !(n.flags & ts.NodeFlags.BlockScoped) &&
      !(ts.isVariableStatement(n.parent) && n.parent.parent === sf))
      for (const d of n.declarations) binding(d.name, 'hoisted var', 0);
    ts.forEachChild(n, hoisted);
  };
  for (const s of sf.statements) {
    hoisted(s);
    if (ts.isVariableStatement(s)) for (const d of s.declarationList.declarations) binding(d.name, 'variable', 0);
    else if ((ts.isFunctionDeclaration(s) || ts.isClassDeclaration(s) || ts.isInterfaceDeclaration(s) ||
      ts.isTypeAliasDeclaration(s) || ts.isEnumDeclaration(s) || ts.isModuleDeclaration(s)) && s.name && ts.isIdentifier(s.name)) {
      if (!(s.flags & ts.NodeFlags.GlobalAugmentation)) add(s.name, ts.SyntaxKind[s.kind], 0);
    }
  }
  return found;
}

fs.mkdirSync(out, {recursive: true});
const total = {}, misses = {}, count = (k, v = 1) => { total[k] = (total[k] || 0) + v; };
for (const line of fs.readFileSync(path.resolve(pins), 'utf8').split('\n').filter(Boolean)) {
  const [project, pin] = line.split(' ');
  const repo = project.split('/')[1], d = path.join(corpus, repo);
  if (git(d, 'rev-parse', 'HEAD').toString().trim() !== pin) throw new Error(repo + ' is not at its pin');
  const all = git(d, 'ls-files', '-z', '-s').toString().split('\0').filter(Boolean)
    .filter(l => l.startsWith('100')).map(l => l.slice(l.indexOf('\t') + 1)).filter(f => extensions.test(f));
  const files = all.map(f => [sha(f), f]).sort().slice(0, quota).map(x => x[1]);
  count('files ' + repo, files.length);
  for (let i = 0; i < files.length; i += batch) {
    const done = path.join(out, repo + '-' + String(i / batch).padStart(3, '0') + '.json');
    if (!fs.existsSync(done)) {
      const run = cp.spawnSync(bin, ['extract', '-root', d, ...files.slice(i, i + batch)], {maxBuffer: 1 << 28});
      let doc;
      try { doc = JSON.parse(run.stdout); } catch (e) { throw new Error(repo + ' batch ' + i / batch + ': no document'); }
      const rows = doc.files.map(f => {
        const r = f.result || {}, src = fs.readFileSync(path.join(d, f.path), 'utf8');
        const read = !f.error && !r.skipped && !r.incomplete;
        const flagged = r.syntax_error_count > 0;
        const listed = (r.symbols || []).map(s => [s.name, s.line, s.end_line]);
        return {path: f.path, read, flagged, names: bound(f.path, src).map(n => ({...n,
          listed: listed.some(([name, a, b]) => (name === n.name || name.endsWith('.' + n.name)) && a <= n.line && n.line <= b)}))};
      });
      fs.writeFileSync(done + '.part', JSON.stringify(rows));
      fs.renameSync(done + '.part', done);
    }
    for (const f of JSON.parse(fs.readFileSync(done))) {
      if (!f.read) { count('files incomplete'); count('names in incomplete files', f.names.length); }
      for (const n of f.names) {
        count('names');
        if (n.what === 'ModuleDeclaration' || n.what === 'hoisted var') count('names: ' + n.what);
        if (n.depth > 0) count('names from patterns');
        if (n.depth > 1) count('names from nested patterns');
        if (n.listed) count('names listed');
        else if (f.read) {
          count(f.flagged ? 'names unlisted, syntax errors reported' : 'names unlisted, no error reported');
          (misses[(f.flagged ? 'syntax-flagged ' : '') + n.what + ' depth ' + n.depth] ||= []).push(repo + '/' + f.path + ':' + n.line);
        }
      }
    }
  }
}
const sorted = o => Object.fromEntries(Object.entries(o).sort());
console.log(JSON.stringify(sorted(total), null, 1));
for (const [k, v] of Object.entries(sorted(misses))) console.log(k, v.length, v.sort().slice(0, 8).join(' '));
