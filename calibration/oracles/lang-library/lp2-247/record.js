// Writes, for each hand-written pair in PAIRS, the names whose ordered list of
// declarations postcss reads differently.
//
//	node record.js PAIRS.json    write "changed" into PAIRS.json
//
// postcss is installed in a scratch folder and found through NODE_PATH.
const fs = require('fs')
const {names} = require('./judge.js')

const file = process.argv[2]
const pairs = JSON.parse(fs.readFileSync(file, 'utf8'))
for (const p of pairs) {
  const a = names(p.before).m, b = names(p.after).m
  p.changed = [...new Set([...a.keys(), ...b.keys()])]
    .filter(k => JSON.stringify(a.get(k) || []) !== JSON.stringify(b.get(k) || []))
    .map(k => k.replace('\t', ' ')).sort()
}
fs.writeFileSync(file, '[\n' + pairs.map(p => JSON.stringify(p)).join(',\n') + '\n]\n')
