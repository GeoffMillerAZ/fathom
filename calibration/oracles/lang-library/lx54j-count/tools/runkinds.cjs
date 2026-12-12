'use strict';
// Diagnostic only: which token kinds the changed runs of the 1,377 consist of, per class region.
const fs = require('node:fs'), path = require('node:path');
const { native, ts, runs, bodyTokens, region } = require('./lx54j.cjs');
const prettier = native && require(path.join(process.env.FATHOM_LX54E_RUNTIME, 'tools/prettier'));
const K = ts.SyntaxKind; const ready = e => e.filter(x => !x.reason);
const name = k => typeof k === 'string' ? k : K[k];
(async () => {
  const hist = {};
  for (const [man, root] of process.argv.slice(2).map(a => a.split('='))) {
    for (const r of JSON.parse(fs.readFileSync(man))) {
      const sf = native.parse(r.path, fs.readFileSync(path.join(root, r.path))).sf; if (!sf) continue;
      const offs = native.tokens(sf, sf).filter(t => t.kind === K.CommaToken).map(t => t.end);
      let ex = '', c = 0; for (const i of offs) { ex += sf.text.slice(c, i) + '   '; c = i; } ex += sf.text.slice(c);
      const L = native.parse(r.path, ex).sf, pr = await prettier.format(ex, { parser: 'typescript', filepath: r.path }), R = native.parse(r.path, pr).sf;
      const g0 = native.groups(ready(native.list(sf))), a = native.groups(ready(native.list(L))), b = native.groups(ready(native.list(R)));
      for (const [key, peers] of g0) peers.forEach((e, i) => {
        const A = bodyTokens(a.get(key)[i], L), B = bodyTokens(b.get(key)[i], R); if (!A) return;
        for (const run of runs(A, B)) {
          const sig = (run.a.map(j => name(A[j].kind)).join(' ') || '-') + ' => ' + (run.b.map(j => name(B[j].kind)).join(' ') || '-');
          const reg = [...new Set([...run.a.map(j => region(A[j], L)), ...run.b.map(j => region(B[j], R))])].sort().join('+');
          const k = reg + ' | ' + (sig.length > 80 ? sig.slice(0, 80) + '...' : sig); hist[k] = (hist[k] || 0) + 1;
        }
      });
    }
  }
  Object.entries(hist).sort((x, y) => y[1] - x[1]).slice(0, 14).forEach(([k, v]) => console.log(v, k));
})();
