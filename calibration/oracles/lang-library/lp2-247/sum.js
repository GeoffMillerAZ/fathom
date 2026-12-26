// Totals of judge.js output files; SHOW=N prints N examples of each failure.
const fs = require('fs')
for (const f of process.argv.slice(2)) {
  const T = {commits: 0, files: 0, skipped: 0, tooling: 0, changed: 0, listed: 0, entries: 0, covered: 0, wrong: 0, silent: 0, layoutFiles: 0, layoutEntries: 0}, res = {}, ex = {wrong: [], silent: [], layoutEntries: []}
  for (const l of fs.readFileSync(f, 'utf8').split('\n').filter(Boolean)) {
    const r = JSON.parse(l); T.commits++
    for (const k of ['files', 'skipped', 'tooling', 'changed', 'listed', 'entries', 'covered', 'layoutFiles']) T[k] += r[k]
    for (const k of ['wrong', 'silent', 'layoutEntries']) { T[k] += r[k].length; for (const x of r[k]) ex[k].push([r.commit.slice(0, 9), ...x]) }
    for (const [k, v] of Object.entries(r.residuals)) res[k] = (res[k] || 0) + v
  }
  console.log(f.split('/').pop(), JSON.stringify(T), (T.listed / T.changed).toFixed(3))
  console.log(' ', JSON.stringify(res))
  if (process.env.SHOW) for (const k in ex) for (const x of ex[k].slice(0, +process.env.SHOW)) console.log(' ', k, JSON.stringify(x).slice(0, 220))
}
