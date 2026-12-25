// Records postcss answers, names and lines only.
//
//	node record.js seeds DIR               write DIR/postcss.json for DIR/*.css
//	node record.js corpus FL CORPUS OUT    compare FL extract with postcss, one
//	                                       line per project appended to OUT
//
// postcss is installed in a scratch folder and found through NODE_PATH.
// Keyframe steps are not selectors and are left out.
const postcss = require('postcss'), fs = require('fs'), path = require('path'), cp = require('child_process')

const norm = s => s.replace(/\/\*[\s\S]*?\*\//g, ' ').replace(/\s+/g, ' ').trim()

function native(src) {
  const out = []
  const root = postcss.parse(src)
  let rules = 0
  root.walk(n => {
    let step = false
    for (let p = n.parent; p; p = p.parent) if (p.type === 'atrule' && /keyframes$/i.test(p.name)) step = true
    const at = name => ({ name, line: n.source.start.line, end_line: n.source.end.line })
    if (n.type === 'rule' && !step) { rules++; for (const s of n.selectors) out.push(at(norm(s))) }
    if (n.type === 'decl' && n.prop.startsWith('--')) out.push(at(n.prop))
  })
  return { rules, entries: out }
}

function seeds(dir) {
  const out = {}
  for (const f of fs.readdirSync(dir).filter(f => f.endsWith('.css')).sort())
    out[f] = native(fs.readFileSync(path.join(dir, f), 'utf8')).entries
  fs.writeFileSync(path.join(dir, 'postcss.json'), JSON.stringify(out, null, 1) + '\n')
}

function project(fl, dir) {
  const git = (...a) => cp.execFileSync('git', ['-C', dir, ...a]).toString()
  const files = git('ls-files', '-z', '*.css').split('\0').filter(Boolean)
    .filter(f => fs.lstatSync(path.join(dir, f)).isFile()).sort()
  const t = { commit: git('rev-parse', 'HEAD').trim(), files: files.length, postcss_refused: 0, rules: 0, entries: 0,
    both: 0, same: 0, unlisted_skipped: 0, unlisted_incomplete: 0, unlisted_read: 0, extra: 0, skipped: 0, incomplete: 0 }
  for (const f of files) {
    let nat
    try { nat = native(fs.readFileSync(path.join(dir, f), 'utf8')) } catch { t.postcss_refused++; continue }
    const run = cp.spawnSync(fl, ['extract', '-root', dir, f], { maxBuffer: 1 << 30 })
    const r = JSON.parse(run.stdout).files[0].result || { symbols: [], incomplete: true }
    if (r.skipped) t.skipped++
    else if (r.incomplete) t.incomplete++
    const ours = new Map()
    for (const s of r.symbols || []) {
      if (s.kind === 'CSSModule' || s.kind === 'CSSKeyframes') continue
      const k = norm(s.name)
      if (!ours.has(k)) ours.set(k, [])
      ours.get(k).push(s)
    }
    t.rules += nat.rules
    t.entries += nat.entries.length
    const left = []
    for (const x of nat.entries) {
      const l = ours.get(x.name) || []
      const i = l.findIndex(o => o.line === x.line && o.end_line === x.end_line)
      if (i >= 0) { l.splice(i, 1); t.both++; t.same++ } else left.push(x)
    }
    for (const x of left) {
      const l = ours.get(x.name)
      if (l && l.length) { l.shift(); t.both++ }
      else if (r.skipped) t.unlisted_skipped++
      else if (r.incomplete) t.unlisted_incomplete++
      else t.unlisted_read++
    }
    for (const l of ours.values()) t.extra += l.length
  }
  return t
}

const [mode, ...args] = process.argv.slice(2)
if (mode === 'seeds') seeds(args[0])
else if (mode === 'corpus') {
  const [fl, corpus, out] = args
  const done = fs.existsSync(out) ? fs.readFileSync(out, 'utf8') : ''
  for (const name of fs.readdirSync(corpus).sort()) {
    if (done.includes(`"project":"${name}"`)) continue
    fs.appendFileSync(out, JSON.stringify({ project: name, ...project(fl, path.join(corpus, name)) }) + '\n')
  }
}
