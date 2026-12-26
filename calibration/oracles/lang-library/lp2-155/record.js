// Writes seeded edits of hand-written style sheets and whether postcss reads a
// changed declaration in the edited rule. A row, by file, is
// [start, custom, at, del, ins, changed].
//
//	node record.js DIR    write DIR/postcss.json for DIR/*.css
//
// postcss is installed in a scratch folder and found through NODE_PATH.
const postcss = require('postcss'), fs = require('fs'), path = require('path')

let state = 2155
const rand = n => { state = (state * 48271) % 2147483647; return state % n }
const pick = a => a[rand(a.length)]

// Outside strings: comments and blank runs are one blank, and none is read
// next to a comma or the inside of a parenthesis. A string is kept as written.
const QUOTED = /("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')/
const norm = s => s.replace(new RegExp(QUOTED.source + '|\\/\\*[\\s\\S]*?\\*\\/', 'g'), (_, quoted) => quoted || ' ')
  .split(QUOTED).map((p, i) => i % 2 ? p :
    p.replace(/\s+/g, ' ').replace(/ ?, ?/g, ',').replace(/\( /g, '(').replace(/ \)/g, ')'))
  .join('').trim()

const declarations = n => n.type === 'decl' ? [n.prop, norm(n.value), !!n.important]
  : n.type === 'comment' ? null
  : [n.type, n.selector ? norm(n.selector).replace(/ ?([>+~]) ?/g, '$1') : norm(n.params || ''),
    (n.nodes || []).map(declarations).filter(Boolean)]

// The rules and custom properties in source order.
function targets(src) {
  const out = []
  postcss.parse(src).walk(n => {
    if (n.type === 'rule' || (n.type === 'decl' && n.prop.startsWith('--')))
      out.push({ node: n, custom: n.type === 'decl', start: n.source.start.offset, end: n.source.end.offset,
        read: JSON.stringify(declarations(n)) })
  })
  return out
}

const spots = (text, re) => [...text.matchAll(re)].map(m => m.index)
const filler = () => pick([' ', '  ', '\n', '\n    ', '\t', ' /* note */ ', '\n/* a; b: c } */\n'])

// Each edit is [offset, bytes removed, text inserted] within one target.
const edits = [
  t => { const p = spots(t, /\s/g); return p.length && [pick(p), 0, filler()] },
  t => { const p = spots(t, /(?<=[{;])/g); return p.length && [pick(p), 0, filler()] },
  t => { const p = spots(t, /(?=[;}])/g); return p.length && [pick(p), 0, pick([' ', '\n', ' /* x */'])] },
  t => { const p = [...t.matchAll(/\s{2,}/g)]; if (!p.length) return; const m = pick(p); return [m.index, m[0].length, ' '] },
  t => { const p = spots(t, /(?<=[(,:])|(?=[),!])/g); return p.length && [pick(p), 0, ' '] },
  t => { const m = t.match(/;(\s*)\}$/); if (m) return [m.index, 1, ''] },
  t => { const m = t.match(/[^;{}\s](?=\s*\}$)/); if (m) return [m.index + 1, 0, ';'] },
  t => { const p = spots(t, /[0-9]/g); if (p.length) { const i = pick(p); return [i, 1, String((+t[i] + 1 + rand(8)) % 10)] } },
  t => { const p = spots(t, /(?<=:[^;{}]*)[a-z]/g); if (p.length) return [pick(p), 1, pick(['q', 'z', 'j'])] },
  t => { const p = spots(t, /(?<=[{;]\s*-{0,2})[a-z]/g); if (p.length) return [pick(p), 0, 'x'] },
  t => { const p = [...t.matchAll(/(?<=[{;])\s*[-a-z]+\s*:[^;{}"']*;/g)]; if (p.length) { const m = pick(p); return [m.index, m[0].length, ''] } },
  t => { const p = spots(t, /(?<=[{;])/g); return p.length && [pick(p), 0, pick([' order: 2;', ' --n: 1;', ' color: red !important;'])] },
  t => { const m = t.match(/\s*!important/); if (m) return [m.index, m[0].length, '']; const p = spots(t, /(?<=:[^;{}"'()]+)(?=;)/g); if (p.length) return [pick(p), 0, ' !important'] },
  t => { const p = spots(t, / /g); return p.length && [pick(p), 1, ''] },
  t => { const p = spots(t, /(?<=[-+*/])(?=[0-9v])|(?<=[0-9])(?=[-+])/g); return p.length && [pick(p), 0, ' '] },
  t => { const p = spots(t, /(?<="[^"\n]*) (?=[^"\n]*")/g); return p.length && [pick(p), 0, ' '] },
]

const dir = process.argv[2], rows = {}, seen = new Set()
const files = fs.readdirSync(dir).filter(f => f.endsWith('.css')).sort()
for (const file of files) {
  const src = fs.readFileSync(path.join(dir, file), 'utf8')
  if (/[^\x00-\x7f]/.test(src)) throw new Error('offsets are bytes: ' + file)
  const before = targets(src)
  rows[file] = []
  for (let tries = 0, made = 0; made < 500 && tries < 40000; tries++) {
    const i = rand(before.length), t = before[i]
    // A custom property's text runs to its ";", so that one stays in the edit.
    const e = pick(edits)(src.slice(t.start, t.end))
    if (!e) continue
    const [off, del, ins] = e, at = t.start + off, key = [file, t.start, at, del, ins].join('\0')
    if (seen.has(key) || (t.custom && (off < 1 || off + del >= t.end - t.start))) continue
    let after
    try { after = targets(src.slice(0, at) + ins + src.slice(at + del)) } catch { continue }
    const start = t.start + (at < t.start ? ins.length - del : 0)
    const got = after.find(x => x.start === start && x.custom === t.custom)
    if (!got) continue
    seen.add(key)
    made++
    rows[file].push([start, +t.custom, at, del, ins, +(got.read !== t.read)])
  }
}
fs.writeFileSync(path.join(dir, 'postcss.json'), '{\n' + files.map(f =>
  JSON.stringify(f) + ':[\n' + rows[f].map(r => JSON.stringify(r)).join(',\n') + '\n]').join(',\n') + '\n}\n')
const all = Object.values(rows).flat()
console.log(all.length, all.filter(r => r[5]).length)
