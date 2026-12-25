// Records what each project's own Jest or Vitest lists, and what the
// TypeScript parser reads, for sampled commits.
//
//   node record.mjs CORPUS_DIR [LIMIT]
//
// CORPUS_DIR holds a clone of each pins.json project under its repository name,
// installed as pinned there, and typescript 5 under tool/node_modules. LIMIT
// reads only the first commits of each project. A commit already in
// CORPUS_DIR/records.jsonl is not read again. truth.tsv is written beside this
// script from the records, as counts and digests.
//
// A change to a test the runner lists and the parser does not read as written
// with a literal title is recorded as generated: a table or a helper made it.
//
// A commit is sampled when a test or describe title of its diff gains or loses
// skip, todo or x (the newest "forms" of a pin, all without it), and, up to
// "other" more per project (OTHER without it), newest first, when it removes a line with it(, test( or expect(.
// Then up to LOSING more, newest first, where a changed test file loses more
// expect( lines than it gains.
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const OTHER = 70
const LOSING = 30
const HERE = path.dirname(fileURLToPath(import.meta.url))
const CORPUS = path.resolve(process.argv[2])
const LIMIT = Number(process.argv[3] ?? Infinity)
const ts = createRequire(path.join(CORPUS, 'tool', 'x.js'))('typescript')

const SCRIPT = /\.[cm]?[jt]sx?$/
const NAMED = /([._-](test|spec)\.|(^|\/)(__tests__|tests?|specs?)\/)/
const isTest = (p) => SCRIPT.test(p) && !p.endsWith('.d.ts') && NAMED.test(p)
const FORMS = String.raw`(it|test|describe)\.(skip|todo|only)|(^|[^a-zA-Z_.])x(it|describe|test)\(`
const digest = (s) => createHash('sha256').update(s).digest('hex').slice(0, 16)

function git(dir, ...args) {
  return execFileSync('git', ['-C', dir, ...args], { encoding: 'utf8', maxBuffer: 1 << 28 })
}

// Whether a changed test file loses more expect( lines than it gains.
function loses(diff) {
  return diff.split(/^diff --git /m).some((file) =>
    (file.match(/^-(?!--).*\bexpect\(/gm)?.length ?? 0) > (file.match(/^\+(?!\+\+).*\bexpect\(/gm)?.length ?? 0))
}

// Whether a title written on a removed and on an added line gains or loses
// skip, todo or x on the way.
function gains(diff) {
  const had = { '-': new Map(), '+': new Map() }
  for (const [, side, x, name, mod, , title] of diff.matchAll(/^([-+])\s*(x?)(it|test|describe)(\.skip|\.todo|\.only)?\s*\(\s*(['"`])(.*?)\5/gm)) {
    had[side].set(`${name} ${title}`, x !== '' || mod === '.skip' || mod === '.todo')
  }
  return [...had['+']].some(([k, skip]) => had['-'].has(k) && had['-'].get(k) !== skip)
}

function sample(dir, { commit: pin, forms: most, other: more = OTHER }) {
  const log = (...args) =>
    git(dir, 'log', '--no-merges', '--format=%H %P', ...args, pin, '--', '*.test.*', '*.spec.*')
      .split('\n').filter((l) => l.split(' ').length === 2).map((l) => l.split(' '))
  const forms = log('-E', `-G${FORMS}`)
    .filter(([c, p]) => gains(git(dir, 'diff', '--no-renames', '-U0', p, c, '--', '*.test.*', '*.spec.*'))).slice(0, most)
  const seen = new Set(forms.map(([c]) => c))
  const other = []
  for (const [c, p] of log('-E', String.raw`-G(it|test|expect)\(`)) {
    if (other.length === more) break
    if (seen.has(c)) continue
    if (/^-.*\b(it|test|expect)\(/m.test(git(dir, 'diff', '--no-renames', p, c, '--', '*.test.*', '*.spec.*'))) other.push([c, p])
  }
  const taken = new Set([...forms, ...other].map(([c]) => c))
  const losing = []
  for (const [c, p] of log('-E', String.raw`-Gexpect\(`)) {
    if (losing.length === LOSING) break
    if (taken.has(c)) continue
    if (loses(git(dir, 'diff', '--no-renames', '--diff-filter=M', '-U0', p, c, '--', '*.test.*', '*.spec.*'))) losing.push([c, p])
  }
  // Alternated, so that a limit reads both kinds.
  const out = []
  for (let i = 0; i < Math.max(forms.length, other.length); i++) out.push(...[forms[i], other[i]].filter(Boolean))
  return [...out, ...losing]
}

// The tests the parser reads: full title to {count, skip, assertions, body}.
function parse(file, source) {
  const sf = ts.createSourceFile(file, source, ts.ScriptTarget.Latest, true)
  const tests = []
  let only = false
  const callee = (node) => {
    const mods = []
    for (;;) {
      if (ts.isPropertyAccessExpression(node)) { mods.push(node.name.text); node = node.expression }
      else if (ts.isCallExpression(node) || ts.isTaggedTemplateExpression(node)) node = node.expression ?? node.tag
      else break
    }
    if (!ts.isIdentifier(node)) return null
    const m = /^([xf]?)(it|test|describe|suite)$/.exec(node.text)
    if (!m || mods.includes('each') || mods.includes('for') || mods.includes('extend')) return null
    return {
      group: m[2] === 'describe' || m[2] === 'suite',
      skip: m[1] === 'x' || mods.includes('skip') || mods.includes('todo'),
      only: m[1] === 'f' || mods.includes('only'),
    }
  }
  // The leaves of the tree: a bare scanner loses its place after a template.
  const tokens = (node) => {
    const out = []
    const visit = (n) => {
      if (n.kind >= ts.SyntaxKind.FirstJSDocNode && n.kind <= ts.SyntaxKind.LastJSDocNode) return
      const kids = n.getChildren(sf)
      if (kids.length === 0) out.push(n.getText(sf))
      else kids.forEach(visit)
    }
    visit(node)
    return out.filter((t) => t !== '').join('\0')
  }
  const rooted = (call) => {
    let node = call.expression
    let members = 0
    for (;;) {
      if (ts.isPropertyAccessExpression(node)) { members++; node = node.expression }
      else if (ts.isNonNullExpression(node) || ts.isParenthesizedExpression(node)) node = node.expression
      else if (ts.isCallExpression(node)) {
        const head = node.expression.getText(sf)
        if (head === 'expect' || head === 'expect.soft' || head === 'expect.poll') return members > 0
        node = node.expression
      } else return false
    }
  }
  const assertions = (root) => {
    let n = 0
    const visit = (node, inChain) => {
      const chain = ts.isCallExpression(node) && rooted(node)
      if (chain && !inChain) n++
      if (ts.isCallExpression(node)) {
        visit(node.expression, inChain || chain)
        node.arguments.forEach((a) => visit(a, false))
      } else if (ts.isPropertyAccessExpression(node)) visit(node.expression, inChain)
      else ts.forEachChild(node, (k) => visit(k, false))
    }
    visit(root, false)
    return n
  }
  const walk = (node, above, outer) => {
    if (ts.isCallExpression(node)) {
      const c = callee(node.expression)
      const [title, ...rest] = node.arguments
      if (c && title && ts.isStringLiteralLike(title)) {
        const fn = rest.find((a) => ts.isArrowFunction(a) || ts.isFunctionExpression(a))
        const options = rest.find(ts.isObjectLiteralExpression)
        const set = (k) => options?.properties.some((p) => p.name?.getText(sf) === k && p.initializer?.kind === ts.SyntaxKind.TrueKeyword)
        const skip = above.skip || c.skip || set('skip') || set('todo')
        const focused = above.only || c.only || set('only')
        only ||= focused
        const names = [...outer, title.text]
        if (c.group) {
          if (fn) ts.forEachChild(fn.body, (k) => walk(k, { skip, only: focused }, names))
          return
        }
        const empty = !fn || (ts.isBlock(fn.body) && fn.body.statements.length === 0)
        tests.push({
          name: names.join('\0'), only: focused,
          skip: skip || (!fn && rest.length === 0),
          assertions: fn ? assertions(fn.body) : 0,
          body: empty ? '' : digest(tokens(fn)),
        })
        return
      }
    }
    ts.forEachChild(node, (k) => walk(k, above, outer))
  }
  walk(sf, { skip: false, only: false }, [])
  const out = new Map()
  for (const t of tests) {
    const at = out.get(t.name)
    if (at) at.count++
    else out.set(t.name, { ...t, count: 1, skip: t.skip || (only && !t.only) })
  }
  return { named: out, bodies: tests.map((t) => t.body).filter(Boolean) }
}

const listsFile = path.join(CORPUS, 'lists.jsonl')
const cache = new Map(
  fs.existsSync(listsFile) ? fs.readFileSync(listsFile, 'utf8').split('\n').filter(Boolean).map((l) => JSON.parse(l)) : [])

// The full titles the runner lists for each file, null for a file it could not load.
function list(dir, runner, commit, files) {
  const out = new Map(files.map((f) => [f, null]))
  if (files.length === 0) return out
  const key = `${path.basename(dir)} ${commit} ${digest(files.join('\n'))}`
  if (cache.has(key)) return new Map(cache.get(key).map(([f, names]) => [f, names && new Set(names)]))
  const keep = () => {
    const rows = [...out].map(([f, names]) => [f, names && [...names]])
    cache.set(key, rows)
    fs.appendFileSync(listsFile, JSON.stringify([key, rows]) + '\n')
    return out
  }
  const report = path.join(CORPUS, 'report.json')
  fs.rmSync(report, { force: true })
  const args = runner === 'jest'
    ? ['jest', '--ci', '--json', `--outputFile=${report}`, '--testNamePattern=zzz-none-zzz', '--coverage=false', '--maxWorkers=2', '--runTestsByPath', ...files]
    : ['vitest', 'run', '--reporter=json', `--outputFile=${report}`, '--testNamePattern=zzz-none-zzz', '--coverage.enabled=false', '--maxWorkers=2', ...files]
  try {
    execFileSync(path.join(dir, 'node_modules', '.bin', args[0]), args.slice(1), { cwd: dir, stdio: 'ignore', timeout: 150000 })
  } catch {}
  if (!fs.existsSync(report)) return keep()
  const real = fs.realpathSync(dir)
  for (const r of JSON.parse(fs.readFileSync(report, 'utf8')).testResults) {
    const file = path.relative(real, r.name)
    if (out.has(file) && r.assertionResults.length > 0) {
      out.set(file, new Set(r.assertionResults.map((a) => [...a.ancestorTitles.filter((t) => t !== ''), a.title].join('\0'))))
    }
  }
  return keep()
}

function side(dir, runner, commit, files) {
  git(dir, 'checkout', '-qf', commit)
  git(dir, 'clean', '-qfd', '-e', 'node_modules')
  // No test runs, and a newer Jest refuses an old snapshot's header.
  for (const f of git(dir, 'ls-files', '*.snap', '*.snap.*').split('\n').filter(Boolean)) fs.rmSync(path.join(dir, f), { force: true })
  const present = files.filter((f) => fs.existsSync(path.join(dir, f)))
  const listed = list(dir, runner, commit, present)
  const parsed = new Map(present.map((f) => [f, parse(f, fs.readFileSync(path.join(dir, f), 'utf8'))]))
  const bodies = new Set()
  for (const f of git(dir, 'ls-files').split('\n').filter(isTest)) {
    const full = path.join(dir, f)
    if (!fs.existsSync(full) || !fs.statSync(full).isFile()) continue
    for (const body of parse(f, fs.readFileSync(full, 'utf8')).bodies) bodies.add(body)
  }
  return { listed, parsed, bodies }
}

function compare(old, now, files, failed) {
  const out = []
  for (const f of files) {
    if (failed.includes(f) || !old.listed.get(f)) continue
    const after = now.listed.get(f) ?? new Set()
    for (const name of old.listed.get(f)) {
      const was = old.parsed.get(f).named.get(name)
      const t = now.parsed.get(f)?.named.get(name)
      const add = (cls) => out.push([cls, f, digest(name)])
      if (!was) {
        if (!after.has(name)) add('generated')
      } else if (!after.has(name)) add(was.body && now.bodies.has(was.body) ? 'moved' : 'removed')
      else if (was.count === 1 && t?.count === 1) {
        if (t.skip && !was.skip) add('skipped')
        if (t.assertions < was.assertions) add('weakened')
      }
    }
  }
  return out
}

const records = path.join(CORPUS, 'records.jsonl')
const done = new Map()
if (fs.existsSync(records)) {
  for (const line of fs.readFileSync(records, 'utf8').split('\n').filter(Boolean)) {
    const r = JSON.parse(line)
    done.set(`${r.project} ${r.new}`, r)
  }
}
const pins = JSON.parse(fs.readFileSync(path.join(HERE, 'pins.json'), 'utf8'))
const kept = []
for (const pin of pins) {
  const dir = path.join(CORPUS, pin.name.split('/')[1])
  const commits = sample(dir, pin)
  console.log(pin.name, 'sampled', commits.length)
  for (const [commit, parent] of commits.slice(0, LIMIT)) {
    let r = done.get(`${pin.name} ${commit}`)
    if (!r) {
      const files = git(dir, 'diff', '--no-renames', '--name-only', parent, commit).split('\n').filter(isTest)
      const old = side(dir, pin.runner, parent, files)
      const now = side(dir, pin.runner, commit, files)
      // A file the runner could not load on a side it exists on is not scored.
      const failed = files.filter((f) => [old, now].some((s) => s.listed.has(f) && s.listed.get(f) === null))
      r = { project: pin.name, old: parent, new: commit, failed, forward: compare(old, now, files, failed), reverse: compare(now, old, files, failed) }
      fs.appendFileSync(records, JSON.stringify(r) + '\n')
    }
    kept.push(r)
  }
  git(dir, 'checkout', '-qf', pin.commit)
}

// One line per commit under its project: the commit, whose parent is the old
// side, what each direction's lists hold, and the indexes, among the changed
// test files, of those that did not load and of those with a generated test.
// The counts are removed, moved, skipped and weakened, and the digest is over
// the sorted lines of class, path and title digest.
const CLASSES = ['removed', 'moved', 'skipped', 'weakened']
const lines = []
let project = ''
for (const r of kept) {
  if (r.project !== project) lines.push(`# ${(project = r.project)}`)
  const dir = path.join(CORPUS, project.split('/')[1])
  const files = git(dir, 'diff', '--no-renames', '--name-only', r.old, r.new).split('\n').filter(isTest)
  const indexes = (names) => [...new Set(names)].map((f) => files.indexOf(f)).sort((a, b) => a - b).join(',') || '-'
  const lists = (list) => {
    const found = [...new Set(list.filter(([cls]) => cls !== 'generated').map((e) => e.join('\t') + '\n'))].sort()
    if (found.length === 0) return '-'
    return `${CLASSES.map((c) => found.filter((l) => l.startsWith(c + '\t')).length).join(',')}:${digest(found.join(''))}`
  }
  const generated = (list) => indexes(list.filter(([cls]) => cls === 'generated').map((e) => e[1]))
  lines.push([r.new.slice(0, 12), lists(r.forward), lists(r.reverse), indexes(r.failed), generated(r.forward), generated(r.reverse)].join('\t'))
}
fs.writeFileSync(path.join(HERE, 'truth.tsv'), lines.join('\n') + '\n')
