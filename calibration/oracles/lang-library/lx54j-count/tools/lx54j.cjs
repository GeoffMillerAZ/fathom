'use strict';
// LX-54j formatter-cause count (T100). Native-only: TypeScript 6.0.3 and Prettier 3.6.2 from the pinned runtime.
// Reuses the ESCALATE-30 native instrument (native.cjs, sha256 8718c6f6...) unchanged for parsing, listing,
// token streams and identity; adds per-body verdicts and the six-class assignment.
const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');
const native = require('./native.cjs');
const { expansionSites, expandSites } = require('./expansion.cjs');
const prettier = require(path.join(process.env.FATHOM_LX54E_RUNTIME, 'tools/prettier'));
const ts = native.ts;
const K = ts.SyntaxKind;
const ready = entries => entries.filter(e => !e.reason);

// ---- token stream with node attribution (mirror of native.tokens, same visible output) ----
const templateKinds = new Set([K.TemplateExpression, K.NoSubstitutionTemplateLiteral]);
const terminatedKinds = new Set(['VariableStatement', 'ExpressionStatement', 'ReturnStatement', 'ThrowStatement',
  'BreakStatement', 'ContinueStatement', 'DebuggerStatement', 'DoStatement', 'ImportDeclaration',
  'ImportEqualsDeclaration', 'ExportDeclaration', 'ExportAssignment', 'NamespaceExportDeclaration',
  'TypeAliasDeclaration', 'PropertyDeclaration'].map(n => K[n]));
function ntokens(node, sf, out = []) {
  if (ts.isJsxText(node)) {
    const start = node.getFullStart();
    if (node.end > start) out.push({ kind: 'jsx-text', text: sf.text.slice(start, node.end), start, end: node.end, node });
    return out;
  }
  if (node.kind === K.EndOfFileToken || ts.isJSDoc(node)) return out;
  const start = node.getStart(sf);
  if (node.end <= start) return out;
  if (templateKinds.has(node.kind)) {
    out.push({ kind: 'template', text: sf.text.slice(start, node.end), start, end: node.end, node });
    return out;
  }
  if (ts.isJsxOpeningFragment(node) || ts.isJsxClosingFragment(node)) {
    const from = node.getStart(sf), end = node.end;
    if (ts.isJsxOpeningFragment(node)) {
      out.push({ kind: K.LessThanToken, text: '<', start: from, end: from + 1, node });
    } else {
      out.push({ kind: K.LessThanSlashToken, text: '</', start: from, end: from + 2, node });
    }
    out.push({ kind: K.GreaterThanToken, text: '>', start: end - 1, end, node });
    return out;
  }
  const children = [];
  if (ts.isJsxElement(node) || ts.isJsxFragment(node)) ts.forEachChild(node, child => { children.push(child); });
  else children.push(...node.getChildren(sf));
  if (ts.isToken(node) || children.length === 0) {
    out.push({ kind: node.kind, text: sf.text.slice(start, node.end), start, end: node.end, node });
    return out;
  }
  for (const child of children) ntokens(child, sf, out);
  const bodyless = (ts.isFunctionDeclaration(node) || ts.isMethodDeclaration(node) || ts.isConstructorDeclaration(node)) && !node.body;
  const memberSeparator = ts.isMethodSignature(node) || ts.isPropertySignature(node) || ts.isCallSignatureDeclaration(node) ||
    ts.isConstructSignatureDeclaration(node) || ts.isIndexSignatureDeclaration(node);
  if (terminatedKinds.has(node.kind) || bodyless || memberSeparator) {
    const last = out.at(-1);
    if (last?.kind !== K.SemicolonToken && !(memberSeparator && last?.kind === K.CommaToken)) {
      out.push({ kind: 'statement-end', text: '', start: node.end, end: node.end, node });
    }
  }
  return out;
}
const mods = n => ts.canHaveModifiers(n) ? ts.getModifiers(n) || [] : [];
function bodyTokens(entry, sf) {
  const { node, body } = entry;
  if (!body) return null;
  const decoration = (ts.canHaveDecorators(node) ? ts.getDecorators(node) || [] : []).map(d => [d.getStart(sf), d.end]);
  const modifiers = new Set(mods(node).filter(m => m.kind === K.ExportKeyword || m.kind === K.DefaultKeyword).map(m => m.getStart(sf)));
  const out = [];
  for (const t of ntokens(node, sf)) {
    const owned = r => r[0] <= t.start && t.end <= r[1];
    if (modifiers.has(t.start) || decoration.some(owned)) continue;
    if (owned(body)) out.push(t);
  }
  return out;
}

function jsxSiteBytes(entry, sf) {
  if (!entry.body) return [];
  const spans = [];
  function visit(node) {
    const jsxRoot = ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node) || ts.isJsxFragment(node);
    if (jsxRoot) {
      const start = node.getStart(sf);
      if (entry.body[0] <= start && node.end <= entry.body[1]) {
        spans.push([start, sf.text.slice(start, node.end)]);
        return;
      }
    }
    ts.forEachChild(node, visit);
  }
  visit(entry.node);
  spans.sort((a, b) => a[0] - b[0]);
  return spans.map(([, text]) => text);
}

// ---- region of one token by the native AST (prereg classes 1-4) ----
const STRUCT = new Set([K.JsxElement, K.JsxSelfClosingElement, K.JsxOpeningElement, K.JsxClosingElement, K.JsxFragment,
  K.JsxOpeningFragment, K.JsxClosingFragment, K.JsxAttribute, K.JsxAttributes, K.JsxNamespacedName]);
const DELIM = new Set([K.OpenBraceToken, K.CloseBraceToken, K.DotDotDotToken]);
function region(tok, sf) {
  if (!tok || !tok.node) return null;
  if (tok.kind === 'jsx-text') return ts.isJsxText(tok.node) ? 'jsx-text' : null;
  for (let p = tok.node; p && p !== sf; p = p.parent) {
    if (p.kind === K.JsxExpression || p.kind === K.JsxSpreadAttribute) {
      return tok.node.parent === p && DELIM.has(tok.node.kind) ? 'jsx-structure' : 'jsx-expression';
    }
    if (STRUCT.has(p.kind)) return 'jsx-structure';
  }
  return 'non-jsx';
}

// ---- Myers diff on visible tokens; returns changed runs as {a:[idx], b:[idx]} ----
function runs(A, B) {
  const eq = (i, j) => A[i].kind === B[j].kind && A[i].text === B[j].text;
  let lo = 0;
  while (lo < A.length && lo < B.length && eq(lo, lo)) lo++;
  let ea = A.length, eb = B.length;
  while (ea > lo && eb > lo && eq(ea - 1, eb - 1)) { ea--; eb--; }
  const n = ea - lo, m = eb - lo, max = n + m, off = max + 1;
  const v = new Int32Array(2 * max + 3); const trace = [];
  let found = n === 0 && m === 0 ? 0 : -1;
  for (let d = 0; found < 0 && d <= max; d++) {
    trace.push(v.slice());
    for (let k = -d; k <= d; k += 2) {
      let x = (k === -d || (k !== d && v[off + k - 1] < v[off + k + 1])) ? v[off + k + 1] : v[off + k - 1] + 1;
      let y = x - k;
      while (x < n && y < m && eq(lo + x, lo + y)) { x++; y++; }
      v[off + k] = x;
      if (x >= n && y >= m) { found = d; break; }
    }
  }
  const ops = []; let x = n, y = m;
  for (let d = found; d > 0; d--) {
    const pv = trace[d]; const k = x - y;
    const prevK = (k === -d || (k !== d && pv[off + k - 1] < pv[off + k + 1])) ? k + 1 : k - 1;
    const px = pv[off + prevK], py = px - prevK;
    while (x > px && y > py) { ops.push(['=', lo + x - 1, lo + y - 1]); x--; y--; }
    if (x === px) ops.push(['+', null, lo + y - 1]); else ops.push(['-', lo + x - 1, null]);
    x = px; y = py;
  }
  ops.reverse();
  const out = []; let cur = null;
  for (const [op, i, j] of ops) {
    if (op === '=') { cur = null; continue; }
    if (!cur) { cur = { a: [], b: [] }; out.push(cur); }
    if (op === '-') cur.a.push(i); else cur.b.push(j);
  }
  return out;
}

function classify(A, sfA, B, sfB) {
  const rs = runs(A, B);
  if (!rs.length) return { cls: 'unmapped', why: 'no-changed-run' };
  const all = new Set(); const perRun = [];
  for (const r of rs) {
    const s = new Set();
    for (const i of r.a) { const g = region(A[i], sfA); if (!g) return { cls: 'unmapped', why: 'token-without-region' }; s.add(g); }
    for (const j of r.b) { const g = region(B[j], sfB); if (!g) return { cls: 'unmapped', why: 'token-without-region' }; s.add(g); }
    s.forEach(g => all.add(g)); perRun.push([...s].sort().join('+'));
  }
  return { cls: all.size === 1 ? [...all][0] : 'mixed', regions: [...all].sort(), runs: rs.length, perRun };
}

// ---- one file: verdict per population body (ESCALATE-30 B2 method: comma expansion, then Prettier) ----
async function file(rel, raw, population, opts) {
  const rows = [];
  const parsed = native.parse(rel, raw);
  const emit = (entry, extra) => rows.push({ path: rel, shape: entry.shape, name: entry.name, key: entry.key,
    start: Buffer.byteLength(entry.sfText.slice(0, entry.start)), ...extra });
  if (!parsed.sf) {
    // keep refused bodies in the denominator: enumerate from the recovering tree
    let text; try { text = new TextDecoder('utf-8', { fatal: true }).decode(raw); } catch { text = null; }
    let entries = [];
    if (text !== null) {
      const kind = native.javascript(rel) ? (rel.endsWith('.jsx') ? ts.ScriptKind.JSX : ts.ScriptKind.JS) : ts.ScriptKind.TSX;
      const sf = ts.createSourceFile(rel, text.replace(/^﻿/, ''), ts.ScriptTarget.Latest, true, kind);
      try { entries = ready(native.list(sf)); entries.forEach(e => e.sfText = sf.text); } catch { entries = []; }
    }
    for (const e of entries) emit(e, { verdict: 'unknown', cause: 'file:' + parsed.reason });
    return { rows, fileRefusal: parsed.reason, refusedNoEntries: entries.length === 0 };
  }
  const sf = parsed.sf;
  const entries = native.list(sf);
  const cohort = population ? population(entries) : ready(entries);
  const group = native.groups(ready(entries));
  const items = cohort.map(entry => { entry.sfText = sf.text; const peers = group.get(entry.key); return { entry, ordinal: peers.indexOf(entry), occurrences: peers.length }; });
  if (!items.length) return { rows };
  const unknownAll = cause => { for (const { entry } of items) emit(entry, { verdict: 'unknown', cause }); return { rows }; };
  const authored = native.tokens(sf, sf);
  const expanded = process.env.LX54J_INPUT === 'original' ? sf.text : expandSites(sf.text, expansionSites(sf));
  const left = native.parse(rel, expanded);
  if (!left.sf) return unknownAll('expansion:' + left.reason);
  if (!native.same(authored.map(native.visible), native.tokens(left.sf, left.sf).map(native.visible))) return unknownAll('expansion-file-token-drift');
  const parser = native.javascript(rel) ? 'babel' : 'typescript';
  let printed;
  try { printed = await prettier.format(expanded, { parser, filepath: rel }); } catch { return unknownAll('prettier-refused'); }
  let printedOrig = null;
  if (opts.alsoOriginal) { try { printedOrig = await prettier.format(sf.text, { parser, filepath: rel }); } catch { printedOrig = '<refused>'; } }
  const right = native.parse(rel, printed);
  if (!right.sf) return unknownAll('printed:' + right.reason);
  const a = native.groups(ready(native.list(left.sf)));
  const b = native.groups(ready(native.list(right.sf)));
  for (const { entry, ordinal, occurrences } of items) {
    const x = a.get(entry.key) || [], y = b.get(entry.key) || [];
    if (x.length !== occurrences || y.length !== occurrences) { emit(entry, { verdict: 'unknown', cause: x.length !== occurrences ? 'expanded-identity-count' : 'printed-identity-count' }); continue; }
    const lhs = native.streams(x[ordinal], left.sf), rhs = native.streams(y[ordinal], right.sf);
    if (!native.same(native.streams(entry, sf), lhs)) { emit(entry, { verdict: 'unknown', cause: 'expansion-stream-drift' }); continue; }
    const changedSpan = expanded.slice(x[ordinal].start, x[ordinal].end) !== printed.slice(y[ordinal].start, y[ordinal].end);
    const verdicts = {};
    for (const r of ['body', 'signature', 'context']) {
      if (lhs[r] === null && rhs[r] === null) { verdicts[r] = 'absent'; continue; }
      verdicts[r] = native.same(lhs[r], rhs[r]) ? (changedSpan ? 'equal-changed-span' : 'equal-unchanged-span') : 'changed-stream';
    }
    const bodyStreamsEqual = lhs.body !== null && rhs.body !== null && native.same(lhs.body, rhs.body);
    const jsxSitePair = bodyStreamsEqual && JSON.stringify(jsxSiteBytes(x[ordinal], left.sf)) !==
      JSON.stringify(jsxSiteBytes(y[ordinal], right.sf));
    const row = { verdict: verdicts.body, signature: verdicts.signature, context: verdicts.context,
      changedSpan, jsxSitePair,
      printedOriginalDiffers: printedOrig === null ? undefined : printedOrig !== printed };
    if (opts.classify && verdicts.body === 'changed-stream') {
      const A = bodyTokens(x[ordinal], left.sf), B = bodyTokens(y[ordinal], right.sf);
      if (!A || !B || !native.same(A.map(native.visible), lhs.body) || !native.same(B.map(native.visible), rhs.body)) {
        row.cls = 'unmapped'; row.why = 'body-token-alignment';
      } else Object.assign(row, classify(A, left.sf, B, right.sf));
    }
    emit(entry, row);
  }
  return { rows };
}

function blob(raw) { return createHash('sha1').update('blob ' + raw.length + '\0').update(raw).digest('hex'); }
const JSXK = new Set([K.JsxElement, K.JsxSelfClosingElement, K.JsxFragment, K.JsxText, K.JsxExpression, K.JsxOpeningElement]);
const hasJsx = sf => { let f = false; (function w(n) { if (f) return; if (JSXK.has(n.kind)) { f = true; return; } ts.forEachChild(n, w); })(sf); return f; };

module.exports = { file, classify, region, runs, bodyTokens, ntokens, jsxSiteBytes, blob, hasJsx, native, prettier, ts,
  expansionSites, expandSites };

// CLI: node lx54j.cjs <mode> <manifest.json> <subjectRoot> <out.jsonl>
// manifest: [{path, blob?}] ; mode: verdict | classify
async function main() {
  const [mode, manifest, root, out] = process.argv.slice(2);
  const rows = JSON.parse(fs.readFileSync(manifest));
  const fd = fs.openSync(out, 'w');
  const opts = { classify: mode === 'classify', alsoOriginal: process.env.LX54J_ALSO_ORIGINAL === '1' };
  for (const r of rows) {
    const raw = fs.readFileSync(path.join(root, r.path));
    if (r.blob && blob(raw) !== r.blob) throw new Error('blob mismatch ' + r.path);
    const res = await file(r.path, raw, null, opts);
    if (res.fileRefusal) fs.writeSync(fd, JSON.stringify({ path: r.path, fileRefusal: res.fileRefusal, entries: res.rows.length }) + '\n');
    for (const row of res.rows) fs.writeSync(fd, JSON.stringify({ ext: r.path.split('.').at(-1), ...row }) + '\n');
  }
  fs.closeSync(fd);
}
if (require.main === module) main().catch(e => { console.error(e); process.exitCode = 1; });
