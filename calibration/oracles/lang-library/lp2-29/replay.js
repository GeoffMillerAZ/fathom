'use strict';
const fs = require('fs'), path = require('path'), cp = require('child_process');
const acorn = require('internal/deps/acorn/acorn/dist/acorn');
const [bin, corpus, out, perRepo] = process.argv.slice(2);
const git = (d, ...a) => cp.execFileSync('git', ['-C', d, ...a], {maxBuffer: 1 << 26});

function parse(src) {
  for (const sourceType of ['module', 'script']) {
    try {
      const tokens = [];
      const ast = acorn.parse(src, {ecmaVersion: 'latest', sourceType, allowHashBang: true, allowReturnOutsideFunction: sourceType === 'script', onToken: tokens});
      return {ast, tokens};
    } catch (e) {}
  }
  return null;
}
function native(buf) {
  const src = buf.toString('utf8'), p = parse(src);
  if (!p) return null;
  const byte = i => Buffer.byteLength(src.slice(0, i));
  const nodes = new Map(), names = new Set();
  const visit = n => {
    if (!n || typeof n.type !== 'string') return;
    nodes.set(byte(n.start) + ':' + byte(n.end), n);
    for (const v of Object.values(n)) Array.isArray(v) ? v.forEach(visit) : v && typeof v === 'object' && visit(v);
  };
  visit(p.ast);
  for (let s of p.ast.body) {
    if (/^Export(Named|Default)Declaration$/.test(s.type)) s = s.declaration;
    if (!s) continue;
    if (/^(Function|Class)Declaration$/.test(s.type) && s.id) names.add(s.id.name);
    if (s.type === 'VariableDeclaration') for (const d of s.declarations) if (d.id.type === 'Identifier') names.add(d.id.name);
  }
  const text = n => p.tokens.filter(t => t.start >= n.start && t.end <= n.end).map(t => src.slice(t.start, t.end)).join('\x00');
  return {nodes, names, text};
}
const run = (dir, ...a) => JSON.parse(cp.execFileSync(bin, a, {cwd: dir, maxBuffer: 1 << 27}));
function symbols(dir, f) {
  const r = run(dir, 'extract', '-root', '.', f).files[0].result;
  return r.symbols.filter(s => s.kind !== 'JSModule');
}
const exact = s => s.node && !s.fingerprint_withheld && s.body_fingerprint && s.signature_fingerprint && s.context;

function roundTrip(before, after, doc) {
  for (const [i, name, src] of [[0, 'before', before], [1, 'after', after]]) {
    const pieces = [];
    const add = (s, e, from, text) => pieces.push({s, e, from, text});
    for (const c of doc.carried || []) add(i ? c.after_start : c.before_start, i ? c.after_end : c.before_end, 'carried', before.subarray(c.before_start, c.before_end));
    for (const e of doc.entries) {
      const x = i ? e.after : e.before;
      if (x) add(x.node.start_byte, x.node.end_byte, 'entry', src.subarray(x.node.start_byte, x.node.end_byte));
    }
    for (const r of doc.residue || []) if (r.side === name) add(r.start, r.end, 'residue', src.subarray(r.start, r.end));
    pieces.sort((a, b) => a.s - b.s || b.e - a.e);
    const got = [];
    let outer = {s: 0, e: 0};
    for (const p of pieces) {
      if (p.s < outer.e) {
        if (p.from !== 'entry' || outer.from !== 'entry' || p.e > outer.e) return 'overlap';
        continue;
      }
      if (p.s !== outer.e) return 'gap';
      got.push(p.text); outer = p;
    }
    if (!Buffer.concat(got).equals(src)) return 'bytes';
  }
  return '';
}

function check(dir, a, b) {
  const bad = [], n = {added: 0, removed: 0, changed: 0, context_only: 0};
  const buf = [a, b].map(f => fs.readFileSync(path.join(dir, f)));
  const nat = buf.map(native);
  const doc = run(dir, 'delta', '-root', '.', a, b);
  const rt = roundTrip(buf[0], buf[1], doc);
  if (rt) bad.push('roundtrip-' + rt);
  if (!nat[0] || !nat[1]) return {bad, n, unparsed: 1, doc};
  const syms = [a, b].map(f => symbols(dir, f));
  const withheld = doc.residuals.some(r => r.record === 'symbol' && (r.reason === 'syntax-errors' || r.reason === 'unknown-identity'));
  if (withheld) return {bad, n, withheld: 1, doc};
  const key = s => s.kind + ' ' + s.name;
  const group = list => list.reduce((m, s) => m.set(key(s), [...(m.get(key(s)) || []), s]), new Map());
  const g = syms.map(group);
  const entries = new Map(doc.entries.map(e => [e.identity.kind + ' ' + e.identity.name, e]));
  for (const [k, e] of entries) {
    n[e.kind]++;
    const nodes = [e.before, e.after].map((s, i) => s && nat[i].nodes.get(s.node.start_byte + ':' + s.node.end_byte));
    if ((e.before && !nodes[0]) || (e.after && !nodes[1])) bad.push('position ' + e.kind);
    const other = e.kind === 'added' ? 0 : 1;
    if (e.kind !== 'changed' && (g[other].has(k) || (nat[other].names.has(e.identity.name) && !syms[other].some(s => s.name === e.identity.name)))) bad.push('false ' + e.kind);
    if (e.kind === 'changed' && nodes[0] && nodes[1] && nat[0].text(nodes[0]) === nat[1].text(nodes[1])) n.context_only++;
  }
  for (const k of new Set([...g[0].keys(), ...g[1].keys()])) {
    const [x, y] = [g[0].get(k) || [], g[1].get(k) || []];
    if (x.length > 1 || y.length > 1 || ![...x, ...y].every(exact)) continue;
    const want = !x.length ? 'added' : !y.length ? 'removed' : null;
    const got = entries.get(k);
    if (want) { if (!got || got.kind !== want) bad.push('missing ' + want); continue; }
    const nodes = [x[0], y[0]].map((s, i) => nat[i].nodes.get(s.node.start_byte + ':' + s.node.end_byte));
    if (!nodes[0] || !nodes[1]) { bad.push('position unchanged'); continue; }
    if (nat[0].text(nodes[0]) !== nat[1].text(nodes[1]) && !got) bad.push('missing changed');
  }
  // Every top-level declaration native parsing adds or drops must be an entry or a symbol.
  for (const [i, j] of [[0, 1], [1, 0]]) for (const name of nat[j].names)
    if (!nat[i].names.has(name) && !syms[j].some(s => s.name === name)) n.unlisted = (n.unlisted || 0) + 1;
  for (const r of doc.residuals) if (r.record === 'symbol') { n['residual_before ' + r.reason] = r.before; n['residual_after ' + r.reason] = r.after; }
  n.carried = (doc.carried || []).length;
  return {bad, n, doc};
}

fs.mkdirSync(out, {recursive: true});
for (const repo of fs.readdirSync(corpus).sort()) {
  const d = path.join(corpus, repo);
  const cases = [];
  for (const c of git(d, 'log', '--first-parent', '--no-merges', '--format=%H', '--diff-filter=M', 'HEAD', '--', '*.js').toString().split('\n').filter(Boolean)) {
    for (const f of git(d, 'diff', '--name-only', '--diff-filter=M', c + '^', c, '--', '*.js').toString().split('\n').filter(Boolean).sort()) cases.push([c, f]);
    if (cases.length >= +perRepo) break;
  }
  cases.slice(0, +perRepo).forEach(([c, f], i) => {
    const dir = path.join(out, repo + '-' + i), done = path.join(dir, 'result.json');
    if (fs.existsSync(done)) return;
    const name = path.basename(f);
    for (const [side, rev] of [['old', c + '^'], ['new', c]]) {
      fs.mkdirSync(path.join(dir, side), {recursive: true});
      fs.writeFileSync(path.join(dir, side, name), git(d, 'show', rev + ':' + f));
    }
    const res = [check(dir, 'old/' + name, 'new/' + name), check(dir, 'new/' + name, 'old/' + name)];
    const flip = k => ({added: 'removed', removed: 'added'}[k] || k);
    const view = (r, inv) => JSON.stringify(r.doc.entries.map(e => [e.identity.kind, e.identity.name, inv ? flip(e.kind) : e.kind]).sort());
    if (view(res[0]) !== view(res[1], true)) res[0].bad.push('direction');
    res.forEach(r => delete r.doc);
    fs.writeFileSync(done, JSON.stringify(res));
  });
}
const total = {cases: 0, directions: 0, unparsed: 0, withheld: 0}, bad = {};
for (const c of fs.readdirSync(out).sort()) {
  const f = path.join(out, c, 'result.json');
  if (!fs.existsSync(f)) continue;
  total.cases++;
  for (const r of JSON.parse(fs.readFileSync(f))) {
    total.directions++;
    total.unparsed += r.unparsed || 0;
    total.withheld += r.withheld || 0;
    for (const [k, v] of Object.entries(r.n)) total[k] = (total[k] || 0) + v;
    for (const b of r.bad) (bad[b] = bad[b] || []).push(c);
  }
}
console.log(JSON.stringify(total));
for (const [k, v] of Object.entries(bad)) console.log(k, v.length, v.slice(0, 5).join(' '));
