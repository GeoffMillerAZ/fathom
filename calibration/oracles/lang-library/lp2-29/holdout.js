// Holdout grader for the JavaScript symbol delta. The declaration list comes
// from acorn, or from the TypeScript parser for .jsx, never from the reader.
// Usage: node --expose-internals holdout.js BIN CORPUS OUT TYPESCRIPT_JS [PINS [MOST]]
// PINS names a pin file beside this script, pins.txt when absent. MOST is the
// case limit per project and extension, 40 when absent.
'use strict';
const fs = require('fs'), path = require('path'), cp = require('child_process');
const acorn = require('internal/deps/acorn/acorn/dist/acorn');
const [bin, corpus, out, tsPath, pins = 'pins.txt', most = '40'] = process.argv.slice(2);
const ts = require(path.resolve(tsPath));
// Selection rule: per project and extension, newest first, at most this many.
const quota = Object.fromEntries(['js', 'mjs', 'cjs', 'jsx'].map(x => [x, +most]));
// Cases in flight at once.
const workers = 3;
const git = (d, ...a) => cp.execFileSync('git', ['-C', d, ...a], {maxBuffer: 1 << 28});
const isFn = n => n && /^(ArrowFunctionExpression|FunctionExpression|ArrowFunction)$/.test(n.type);

// A native file is its module level declarations, plus every node by byte range.
// decls: name, category, token text with its written context.
function acornFile(src) {
  let p;
  for (const sourceType of ['module', 'script']) {
    try {
      const tokens = [];
      const ast = acorn.parse(src, {ecmaVersion: 'latest', sourceType, allowHashBang: true, allowReturnOutsideFunction: sourceType === 'script', onToken: tokens});
      p = {ast, tokens, sourceType};
      break;
    } catch (e) {}
  }
  if (!p) return null;
  const esm = p.ast.body.some(s => /^(Import|Export)/.test(s.type));
  const nodes = [];
  const visit = n => {
    if (!n || typeof n.type !== 'string') return;
    nodes.push([n.start, n.end, n]);
    for (const v of Object.values(n)) Array.isArray(v) ? v.forEach(visit) : v && typeof v === 'object' && visit(v);
  };
  visit(p.ast);
  const text = n => p.tokens.filter(t => t.start >= n.start && t.end <= n.end).map(t => src.slice(t.start, t.end)).join('\x00');
  const prologue = p.ast.body.filter(s => s.directive).map(s => s.directive).join(',');
  const file = [esm ? 'module' : 'script', prologue].join('|');
  const decls = [];
  const add = (name, cat, n, ctx) => decls.push({name, cat, text: ctx + '|' + text(n)});
  const members = (cls, owner, ctx) => {
    for (const m of cls.body.body) {
      if (!m.key) continue;
      const k = src.slice(m.key.start, m.key.end);
      const name = owner + '.' + (m.computed ? '[' + k + ']' : k);
      add(name, m.type === 'MethodDefinition' ? 'method' : 'field', m, ctx);
    }
  };
  const pattern = (id, out) => {
    if (!id) return out;
    if (id.type === 'Identifier') out.push(id.name);
    else if (id.type === 'ObjectPattern') id.properties.forEach(x => pattern(x.value || x.argument, out));
    else if (id.type === 'ArrayPattern') id.elements.forEach(x => pattern(x, out));
    else pattern(id.left || id.argument, out);
    return out;
  };
  for (let s of p.ast.body) {
    let ctx = file;
    if (/^Export(Named|Default)Declaration$/.test(s.type)) {
      ctx += s.type === 'ExportDefaultDeclaration' ? '|default' : '|export';
      s = s.declaration;
    }
    if (!s) continue;
    if (s.type === 'FunctionDeclaration' && s.id) add(s.id.name, 'function', s, ctx);
    if (s.type === 'ClassDeclaration' && s.id) { add(s.id.name, 'class', s, ctx); members(s, s.id.name, ctx + '|' + s.id.name); }
    if (s.type === 'VariableDeclaration') for (const d of s.declarations)
      for (const name of pattern(d.id, [])) add(name, isFn(d.init) ? 'function' : 'value', d, ctx + '|' + s.kind);
    const a = s.type === 'ExpressionStatement' && s.expression;
    if (a && a.type === 'AssignmentExpression' && a.left.type === 'MemberExpression' && !a.left.computed && (isFn(a.right) || a.right.type === 'ClassExpression'))
      add(src.slice(a.left.start, a.left.end) === 'module.exports' ? (a.right.id ? a.right.id.name : 'default') : a.left.property.name, 'assigned', a, ctx);
  }
  return {nodes, decls, text, file};
}

function tsFile(src) {
  const sf = ts.createSourceFile('a.jsx', src, ts.ScriptTarget.Latest, true, ts.ScriptKind.JSX);
  if (sf.parseDiagnostics.length) return null;
  const nodes = [];
  const visit = n => { nodes.push([n.getStart(sf), n.end, n]); ts.forEachChild(n, visit); };
  visit(sf);
  const text = n => {
    const got = [];
    const leaf = x => {
      if (x.kind >= ts.SyntaxKind.FirstJSDocNode && x.kind <= ts.SyntaxKind.LastJSDocNode) return;
      const kids = x.getChildren(sf);
      kids.length ? kids.forEach(leaf) : got.push(x.getText(sf));
    };
    leaf(n);
    return got.join('\x00');
  };
  const esm = !!sf.externalModuleIndicator;
  const prologue = [];
  for (const s of sf.statements) { if (!ts.isExpressionStatement(s) || !ts.isStringLiteral(s.expression)) break; prologue.push(s.expression.text); }
  const file = [esm ? 'module' : 'script', prologue.join(',')].join('|');
  const decls = [];
  const add = (name, cat, n, ctx) => decls.push({name, cat, text: ctx + '|' + text(n)});
  const fn = n => n && (ts.isArrowFunction(n) || ts.isFunctionExpression(n));
  const names = (id, out) => {
    if (ts.isIdentifier(id)) out.push(id.text);
    else id.elements.forEach(e => e.name && names(e.name, out));
    return out;
  };
  for (const s of sf.statements) {
    let ctx = file;
    for (const m of (ts.canHaveModifiers(s) && ts.getModifiers(s)) || []) ctx += '|' + m.getText(sf);
    if (ts.isFunctionDeclaration(s) && s.name) add(s.name.text, 'function', s, ctx);
    if (ts.isClassDeclaration(s) && s.name) {
      add(s.name.text, 'class', s, ctx);
      for (const m of s.members) if (m.name || ts.isConstructorDeclaration(m))
        add(s.name.text + '.' + (m.name ? m.name.getText(sf) : 'constructor'), ts.isPropertyDeclaration(m) ? 'field' : 'method', m, ctx + '|' + s.name.text);
    }
    if (ts.isVariableStatement(s)) for (const d of s.declarationList.declarations)
      for (const name of names(d.name, [])) add(name, fn(d.initializer) ? 'function' : 'value', d, ctx + '|' + (s.declarationList.flags & (ts.NodeFlags.Const | ts.NodeFlags.Let)));
    const a = ts.isExpressionStatement(s) && s.expression;
    if (a && ts.isBinaryExpression(a) && a.operatorToken.kind === ts.SyntaxKind.EqualsToken && ts.isPropertyAccessExpression(a.left) && (fn(a.right) || ts.isClassExpression(a.right)))
      add(a.left.getText(sf) === 'module.exports' ? (a.right.name ? a.right.name.text : 'default') : a.left.name.text, 'assigned', a, ctx);
  }
  return {nodes, decls, text, file};
}

function native(file, buf) {
  const src = buf.toString('utf8');
  const p = file.endsWith('.jsx') ? tsFile(src) : acornFile(src);
  if (!p) return null;
  // Byte offsets, so positions compare with the reader's.
  const at = new Map();
  for (const [s, e, n] of p.nodes) at.set(Buffer.byteLength(src.slice(0, s)) + ':' + Buffer.byteLength(src.slice(0, e)), n);
  return {...p, at};
}

const exec = require('util').promisify(cp.execFile);
const run = async (dir, ...a) => JSON.parse((await exec(bin, a, {cwd: dir, maxBuffer: 1 << 28})).stdout);

function roundTrip(before, after, doc) {
  for (const [i, name, src] of [[0, 'before', before], [1, 'after', after]]) {
    const pieces = [];
    const add = (s, e, from, text) => pieces.push({s, e, from, text});
    for (const c of doc.carried || []) add(i ? c.after_start : c.before_start, i ? c.after_end : c.before_end, 'carried', before.subarray(c.before_start, c.before_end));
    for (const e of doc.entries) {
      const x = i ? e.after : e.before;
      if (x) add(x.node.start_byte, x.node.end_byte, 'entry', src.subarray(x.node.start_byte, x.node.end_byte));
    }
    for (const r of doc.residue || []) if (r.side === name) {
      if (!r.kind || !r.name) return 'unnamed';
      add(r.start, r.end, 'residue', src.subarray(r.start, r.end));
    }
    pieces.sort((a, b) => a.s - b.s || b.e - a.e);
    const got = [];
    let outer = {s: 0, e: 0};
    for (const p of pieces) {
      if (p.s < outer.e) {
        if (p.from !== 'entry' || outer.from !== 'entry' || p.e > outer.e) return 'overlap';
        continue;
      }
      if (p.s !== outer.e) return 'silent';
      got.push(p.text); outer = p;
    }
    if (!Buffer.concat(got).equals(src)) return 'bytes';
  }
  return '';
}

const flip = k => ({added: 'removed', removed: 'added'}[k] || k);
const shape = d => JSON.stringify([d.partial, d.entries, d.residuals, d.carried || [], d.residue || []]);

// One direction: a is the before file, b the after file, both under dir.
async function check(dir, a, b, symbols) {
  const bad = [], n = {};
  const count = (k, v = 1) => { n[k] = (n[k] || 0) + v; };
  const files = [a, b].map(f => path.join(dir, f));
  const buf = files.map(f => fs.readFileSync(f));
  const doc = await run(dir, 'delta', '-root', '.', a, b);
  const tree = (await run(dir, 'treedelta', '-symbols', path.dirname(a), path.dirname(b))).javascript_deltas || [];
  for (const [who, d] of [['delta', doc], ['treedelta', tree[0]]]) {
    if (!d) { bad.push({why: 'treedelta-no-document'}); continue; }
    const rt = roundTrip(buf[0], buf[1], d);
    if (rt) bad.push({why: who + '-roundtrip-' + rt});
  }
  if (tree[0] && shape(tree[0]) !== shape(doc)) bad.push({why: 'treedelta-differs'});

  const nat = [a, b].map((f, i) => native(f, buf[i]));
  if (!nat[0] || !nat[1]) { count('unparsed'); return {bad, n, doc}; }
  const read = [await symbols(a), await symbols(b)];
  const withheld = doc.residuals.some(r => r.record === 'symbol' && (r.reason === 'syntax-errors' || r.reason === 'unknown-identity'));
  if (withheld) { count('withheld-document'); return {bad, n, doc}; }

  // Every entry must be a native node, and differ or be absent natively.
  const has = (i, name, cat) => nat[i].decls.some(d => d.name === name && d.cat === cat);
  for (const e of doc.entries) {
    count(e.kind);
    // The name is qualified by its class. The owner is the package, not part of it.
    const name = e.identity.name;
    const nodes = [e.before, e.after].map((s, i) => s && nat[i].at.get(s.node.start_byte + ':' + s.node.end_byte));
    if ((e.before && !nodes[0]) || (e.after && !nodes[1])) { bad.push({why: 'position-' + e.kind, name}); continue; }
    if (e.kind === 'changed') {
      if (nat[0].text(nodes[0]) !== nat[1].text(nodes[1])) continue;
      // Equal tokens: the written context must differ natively.
      const ctx = [0, 1].map(i => nat[i].decls.filter(d => d.name === name).map(d => d.text).join('\x01'));
      if (ctx[0] !== ctx[1] || nat[0].file !== nat[1].file) count('changed-by-context');
      else bad.push({why: 'unconfirmed-changed', name});
    } else {
      const i = e.kind === 'added' ? 0 : 1, mine = nat[1 - i].decls.find(d => d.name === name);
      if (mine && has(i, name, mine.cat)) bad.push({why: 'false-' + e.kind, name});
    }
  }

  // Every native difference must be an entry, or a symbol the reader listed and
  // could not compare. A declaration the reader never lists is a miss.
  const exact = s => s.node && !s.fingerprint_withheld && s.body_fingerprint && s.signature_fingerprint && s.context;
  const names = new Set([...nat[0].decls, ...nat[1].decls].map(d => d.name));
  for (const name of names) {
    const sides = [0, 1].map(i => nat[i].decls.filter(d => d.name === name));
    const [x, y] = sides.map(l => l.map(d => d.text).join('\x01'));
    if (x === y) continue;
    const want = !sides[0].length ? 'added' : !sides[1].length ? 'removed' : 'changed';
    count('native-' + want);
    const got = doc.entries.filter(e => e.identity.name === name);
    if (got.some(e => e.kind === want)) { count('reported-' + want); continue; }
    const listed = [0, 1].map(i => read[i].filter(s => s.name === name));
    const unlisted = [0, 1].filter(i => sides[i].length && !listed[i].length);
    if (unlisted.length) { bad.push({why: 'missed-unlisted-' + want, name, cat: sides[unlisted[0]][0].cat}); continue; }
    const all = [...listed[0], ...listed[1]];
    if (listed[0].length > 1 || listed[1].length > 1 || !all.every(exact)) { count('unknown-' + want); continue; }
    // A name the reader still lists on the side that dropped it, or a kind change.
    if (listed[0].length && listed[1].length && (want !== 'changed' || listed[0][0].kind !== listed[1][0].kind)) { count('unknown-' + want); continue; }
    bad.push({why: 'missed-' + want, name, cat: (sides[0][0] || sides[1][0]).cat});
  }
  return {bad, n, doc};
}

async function main() {
fs.mkdirSync(out, {recursive: true});
const todo = [], selected = new Set();
for (const line of fs.readFileSync(path.join(__dirname, pins), 'utf8').split('\n').filter(Boolean)) {
  const [project, pin] = line.split(' ');
  const repo = project.split('/')[1], d = path.join(corpus, repo);
  for (const [ext, max] of Object.entries(quota)) {
    const glob = '*.' + ext, cases = [];
    for (const c of git(d, 'log', '--first-parent', '--no-merges', '--format=%H', '--diff-filter=M', pin, '--', glob).toString().split('\n').filter(Boolean)) {
      for (const f of git(d, 'diff', '--no-renames', '--name-only', '--diff-filter=M', c + '^', c, '--', glob).toString().split('\n').filter(Boolean).sort()) cases.push([c, f]);
      if (cases.length >= max) break;
    }
    cases.slice(0, max).forEach(([c, f], i) => todo.push(async () => {
      const dir = path.join(out, repo + '-' + ext + '-' + String(i).padStart(3, '0')), done = path.join(dir, 'result.json');
      selected.add(path.basename(dir));
      if (fs.existsSync(done)) return;
      const blobs = [c + '^', c].map(rev => git(d, 'show', rev + ':' + f));
      if (blobs[0].equals(blobs[1])) return; // a mode change only
      const name = path.basename(f);
      ['old', 'new'].forEach((side, k) => {
        fs.mkdirSync(path.join(dir, side), {recursive: true});
        fs.writeFileSync(path.join(dir, side, name), blobs[k]);
      });
      // Each file is extracted once and serves both directions.
      const read = new Map();
      const symbols = f => read.get(f) || read.set(f, run(dir, 'extract', '-root', '.', f).then(r => r.files[0].result.symbols.filter(s => s.kind !== 'JSModule'))).get(f);
      const res = [await check(dir, 'old/' + name, 'new/' + name, symbols), await check(dir, 'new/' + name, 'old/' + name, symbols)];
      const view = (r, inv) => JSON.stringify(r.doc.entries.map(e => [e.identity.kind, e.identity.name, inv ? flip(e.kind) : e.kind]).sort());
      if (view(res[0]) !== view(res[1], true)) res[0].bad.push({why: 'direction'});
      res.forEach(r => delete r.doc);
      fs.writeFileSync(done, JSON.stringify(res));
    }));
  }
}
await Promise.all(Array.from({length: workers}, async () => { while (todo.length) await todo.shift()(); }));
const total = {cases: 0, runs: 0}, bad = {};
for (const c of fs.readdirSync(out).sort()) {
  const f = path.join(out, c, 'result.json');
  if (!selected.has(c) || !fs.existsSync(f)) continue;
  total.cases++;
  const k = 'cases ' + c.replace(/-\d+$/, '');
  total[k] = (total[k] || 0) + 1;
  for (const r of JSON.parse(fs.readFileSync(f))) {
    total.runs++;
    for (const [k, v] of Object.entries(r.n)) total[k] = (total[k] || 0) + v;
    for (const b of r.bad) (bad[b.why] = bad[b.why] || []).push(c + (b.cat ? ':' + b.cat : ''));
  }
}
const sorted = o => Object.fromEntries(Object.entries(o).sort());
console.log(JSON.stringify(sorted(total), null, 1));
for (const [k, v] of Object.entries(sorted(bad))) console.log(k, v.length, v.slice(0, 8).join(' '));
}
main().catch(e => { console.error(e); process.exit(1); });
