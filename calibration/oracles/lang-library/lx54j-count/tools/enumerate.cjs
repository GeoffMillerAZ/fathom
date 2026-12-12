'use strict';
// Denominators before classification (T100-R4). Native parse + list only; no formatter.
// node enumerate.cjs <subjectRoot> <subject> <outManifestDir>  ; reads tracked paths from stdin (git ls-files)
const fs = require('node:fs');
const path = require('node:path');
const { native, ts, blob, hasJsx } = require('./lx54j.cjs');
const [root, subject, outDir] = process.argv.slice(2);
const paths = fs.readFileSync(0, 'utf8').split('\n').filter(Boolean).sort();
const ready = es => es.filter(e => !e.reason);
const groups = {};
for (const rel of paths) {
  const ext = rel.split('.').at(-1);
  const abs = path.join(root, rel);
  if (!fs.lstatSync(abs).isFile()) continue; // symlinks and non-regular entries are not bodies
  const raw = fs.readFileSync(abs);
  const parsed = native.parse(rel, raw);
  let sf = parsed.sf, refused = parsed.reason || null;
  if (!sf) {
    let text = null; try { text = new TextDecoder('utf-8', { fatal: true }).decode(raw).replace(/^﻿/, ''); } catch {}
    if (text !== null) sf = ts.createSourceFile(rel, text, ts.ScriptTarget.Latest, true,
      native.javascript(rel) ? (rel.endsWith('.jsx') ? ts.ScriptKind.JSX : ts.ScriptKind.JS) : ts.ScriptKind.TSX);
  }
  let label = ext;
  if (ext === 'js') { if (!sf || !hasJsx(sf)) continue; label = 'js+jsx'; }
  let entries = [];
  try { entries = sf ? ready(native.list(sf)) : []; } catch { entries = []; }
  const g = groups[label] ||= { files: 0, refusedFiles: 0, refusedNoTree: 0, bodies: 0, withBody: 0, bodyless: 0, unknownBodies: 0, manifest: [] };
  g.files++;
  g.bodies += entries.length;
  if (refused) { g.refusedFiles++; g.unknownBodies += entries.length; if (!sf) g.refusedNoTree++; }
  else { for (const e of entries) e.body ? g.withBody++ : g.bodyless++; }
  g.manifest.push({ path: rel, blob: blob(raw), bodies: entries.length, refused });
}
const summary = {};
for (const [label, g] of Object.entries(groups)) {
  const file = path.join(outDir, `${subject}-${label}.json`);
  fs.writeFileSync(file, JSON.stringify(g.manifest.map(({ path: p, blob: b }) => ({ path: p, blob: b })), null, 1));
  const { manifest, ...rest } = g;
  summary[label] = { ...rest, manifest: path.basename(file) };
}
console.log(JSON.stringify({ subject, summary }));
