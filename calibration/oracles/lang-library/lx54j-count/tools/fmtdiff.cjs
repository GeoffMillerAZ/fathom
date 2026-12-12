'use strict';
// Per file: Prettier(original bytes) vs Prettier(comma-expanded bytes), every file in a manifest.
const fs = require('node:fs'), path = require('node:path');
const { native, prettier, ts } = require('./lx54j.cjs');
(async () => {
  const [man, root] = process.argv.slice(2); let n = 0, diff = 0, refused = 0; const list = [];
  for (const r of JSON.parse(fs.readFileSync(man))) {
    n++; const sf = native.parse(r.path, fs.readFileSync(path.join(root, r.path))).sf; if (!sf) { refused++; continue; }
    const offs = native.tokens(sf, sf).filter(t => t.kind === ts.SyntaxKind.CommaToken).map(t => t.end);
    let ex = '', c = 0; for (const i of offs) { ex += sf.text.slice(c, i) + '   '; c = i; } ex += sf.text.slice(c);
    const parser = native.javascript(r.path) ? 'babel' : 'typescript';
    const fmt = async t => { try { return await prettier.format(t, { parser, filepath: r.path }); } catch (e) { return '<refused>'; } };
    if (await fmt(sf.text) !== await fmt(ex)) { diff++; list.push(r.path); }
  }
  console.log(JSON.stringify({ manifest: path.basename(man), files: n, nativeRefused: refused, outputDiffers: diff, paths: list }));
})();
