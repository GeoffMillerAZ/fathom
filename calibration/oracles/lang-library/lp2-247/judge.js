// postcss against `fathom-lang delta`, one name per (kind, one selector).
//
//	node judge.js WORK OUT REPO LIMIT
//
// WORK is a scratch folder with postcss 8.5.35 in node_modules and the
// fathom-lang binary as fl. Each of the newest LIMIT commits that change or
// rename a .css file adds one line to OUT, so a second start goes on from
// there. record.js takes `names` from here.
const {execFileSync: run} = require('child_process'), fs = require('fs'), path = require('path')
let [work, out, repo, limit] = process.argv.slice(2)
const postcss = require(require.main === module ? path.join(work, 'node_modules/postcss') : 'postcss')
const git = (...a) => run('git', ['-C', repo, ...a], {maxBuffer: 1 << 28, stdio: ['ignore', 'pipe', 'ignore']}).toString()
const QUOTED = /("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')/
const norm = s => s.replace(new RegExp(QUOTED.source + '|\\/\\*[\\s\\S]*?\\*\\/', 'g'), (_, q) => q || ' ')
  .split(QUOTED).map((p, i) => i % 2 ? p : p.replace(/\s+/g, ' ').replace(/ ?, ?/g, ',').replace(/\( /g, '(').replace(/ \)/g, ')'))
  .join('').trim()
const sel = s => norm(s).replace(/ ?([>+~]) ?/g, '$1')
const hack = n => ((n.raws.before || '').match(/[*_]+$/) || [''])[0]
const tree = n => n.type === 'comment' ? null
  : n.type === 'decl' ? [hack(n) + n.prop, norm(n.value), !!n.important]
  : [n.type, n.name || '', n.selector ? sel(n.selector) : norm(n.params || ''), n.nodes ? n.nodes.map(tree).filter(Boolean) : 0]
const frames = n => n.type === 'atrule' && /keyframes$/.test(n.name)
function names(src) {
  const root = postcss.parse(src), m = new Map()
  const add = (kind, name, v) => { const k = kind + '\t' + name; m.has(k) ? m.get(k).push(v) : m.set(k, [v]) }
  root.walk(n => {
    const chain = []; let inFrames = false
    for (let p = n.parent; p && p.type !== 'root'; p = p.parent) {
      inFrames = inFrames || frames(p)
      chain.unshift(p.type === 'atrule' ? '@' + p.name + ' ' + norm(p.params) : sel(p.selector))
    }
    const body = () => (n.nodes || []).map(tree).filter(Boolean)
    if (n.type === 'rule' && !inFrames) for (const s of n.selectors) add('CSSSelector', sel(s), JSON.stringify([chain, body()]))
    if (n.type === 'atrule' && frames(n)) add('CSSKeyframes', norm(n.params), JSON.stringify([chain, n.name, body()]))
    if (n.type === 'decl' && n.prop.startsWith('--') && !n.prop.endsWith('*')) {
      const theme = n.parent.type === 'atrule' && n.parent.name === 'theme'
      add(theme ? 'TailwindTheme' : 'CSSCustomProperty', n.prop, JSON.stringify([chain, norm(n.value), !!n.important]))
    }
  })
  return {m, all: JSON.stringify(tree(root))}
}
module.exports = {names}
if (require.main === module) judge()

function judge() {
const key = (kind, name) => kind + '\t' + (kind === 'CSSSelector' ? sel(name) : name)
const log = git('log', '--no-merges', '--diff-filter=MR', '-M', '--format=%H', '--', '*.css').trim().split('\n').slice(0, +limit)
const done = new Set(fs.existsSync(out) ? fs.readFileSync(out, 'utf8').split('\n').filter(Boolean).map(l => JSON.parse(l).commit) : [])
const a = path.join(work, path.basename(repo) + '-a'), b = path.join(work, path.basename(repo) + '-b')
fs.mkdirSync(a, {recursive: true}); fs.mkdirSync(b, {recursive: true})
const fl = (...args) => JSON.parse(run(path.join(work, 'fl'), args, {maxBuffer: 1 << 28}).toString())
for (const commit of log) {
  if (done.has(commit)) continue
  const r = {commit, files: 0, skipped: 0, tooling: 0, changed: 0, listed: 0, entries: 0, wrong: [], silent: [], covered: 0, layoutFiles: 0, layoutEntries: [], residuals: {}}
  for (const line of git('diff-tree', '-r', '-M', '--name-status', '--no-commit-id', commit + '^', commit).trim().split('\n')) {
    const p = line.split('\t'), from = p[1], to = p[p.length - 1]
    if (!/^[MR]/.test(p[0]) || !to.endsWith('.css') || !from.endsWith('.css') || /\.min\.css$/.test(to)) continue
    const x = git('show', commit + '^:' + from), y = git('show', commit + ':' + to)
    let A, B; try { A = names(x); B = names(y) } catch { r.skipped++; continue }
    fs.writeFileSync(a + '/x.css', x); fs.writeFileSync(b + '/x.css', y)
    let d, e; try { d = fl('delta', a + '/x.css', b + '/x.css') } catch (err) { if (!err.stdout) { r.tooling++; continue } d = JSON.parse(err.stdout) }
    try { e = fl('extract', a + '/x.css', b + '/x.css') } catch (err) { if (!err.stdout) { r.tooling++; continue } e = JSON.parse(err.stdout) }
    r.files++
    for (const z of d.residuals) if (z.record[0] !== '<') { const k = z.record + ' ' + z.reason; r.residuals[k] = (r.residuals[k] || 0) + Math.max(z.before, z.after) }
    let unread = d.residuals.some(z => z.record === 'symbol' && /partial-input|missing-source|dialect-changed/.test(z.reason))
    if (e.files.some(f => f.result.skipped)) { unread = true; r.skippedByReader = (r.skippedByReader || 0) + 1 }
    const held = new Set()
    for (const f of e.files) for (const s of f.result.symbols || []) {
      if (s.fingerprint_withheld === 'unread-css-file') unread = true
      else if (s.fingerprint_withheld && s.kind !== 'CSSModule') held.add(key(s.kind, s.name))
    }
    const changed = new Set()
    for (const k of new Set([...A.m.keys(), ...B.m.keys()])) if (JSON.stringify(A.m.get(k) || []) !== JSON.stringify(B.m.get(k) || [])) changed.add(k)
    const listed = new Set()
    for (const en of d.entries) {
      const k = key(en.identity.kind, en.identity.name), p = (A.m.get(k) || []).length, q = (B.m.get(k) || []).length
      r.entries++; listed.add(k)
      const kind = !p ? 'added' : !q ? 'removed' : 'changed'
      const several = p > 1 || q > 1
      if (!changed.has(k) || en.kind !== kind || several !== !!en.rules || en.rules && (en.rules.before !== p || en.rules.after !== q))
        r.wrong.push([to, k, en.kind, p, q, en.rules || null, changed.has(k)])
    }
    for (const k of changed) {
      r.changed++
      if (listed.has(k)) r.listed++
      else if (unread || held.has(k)) r.covered++
      else r.silent.push([to, k])
    }
    if (A.all === B.all) { r.layoutFiles++; if (d.entries.length) r.layoutEntries.push([to, d.entries.length]) }
  }
  fs.appendFileSync(out, JSON.stringify(r) + '\n')
}
}
