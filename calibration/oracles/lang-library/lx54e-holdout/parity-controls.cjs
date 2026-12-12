'use strict';

// F208-R6 a and F209-R6 a and b, outside the instrument's files. Usage:
//   parity-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> <real-reader>
// a2: graded-result parity on plans each commit seals itself. A synthetic subject goes through dry, run,
//     regrade, a second dry and a carry run at each commit, read by the real product through a wrapper that
//     makes matching, mismatching, missing, duplicate-span, resource-refused, unexpected and transport-mismatched
//     outputs from fixed file names. Every output file must be byte-equal after only each commit's instrument
//     digest, plan digest, the digests of files that hold them, and the directories are replaced by placeholders
//     (F209-R6 d). The findings file is compared byte for byte (R6 b). Mutants that keep one hit per span or
//     change the findings indent must fail it.
// R6 a: span trimming is struck. The case: a refused file arrives in a later batch than its partner, the
//     partner is not refused and holds a third symbol at a referenced span and a symbol at a span no pair
//     references. gradePairs here and at the earlier commit give the same stat and findings; the plan's
//     original trimming rule, as a mutant, does not.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');

const [runtime, scratch, earlierArg, realArg] = process.argv.slice(2);
if (!runtime || !scratch || !earlierArg || !realArg) throw Error('usage: parity-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> <real-reader>');
const here = __dirname, earlier = path.resolve(earlierArg), real = path.resolve(realArg);
fs.accessSync(real, fs.constants.X_OK);
const root = fs.mkdtempSync(path.join(path.resolve(scratch), 'lx54e-parity-'));
process.on('exit', () => fs.rmSync(root, { recursive: true, force: true }));
const sha = b => createHash('sha256').update(b).digest('hex');
const json = f => JSON.parse(fs.readFileSync(f));
const failures = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failures.push(what); };
const resourceReason = "the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const node = path.join(runtime, 'node.sh');

function mutant(name, base, edits) {
  const dir = path.join(root, 'mutant-' + name);
  fs.cpSync(base, dir, { recursive: true });
  for (const [file, from, to] of edits) {
    const target = path.join(dir, file), text = fs.readFileSync(target, 'utf8');
    assert.equal(text.split(from).length, 2, 'mutant ' + name + ': the edit site is not found exactly once');
    fs.writeFileSync(target, text.replace(from, to));
  }
  return dir;
}

// ---- a2 fixture ----
const subject = path.join(root, 'subject');
fs.mkdirSync(subject);
fs.writeFileSync(path.join(subject, 'widgets.ts'), `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
  shrink(n: number): number { return this.size - n; }
  reset(): void { this.size = 1; }
}
export enum Color { Red, Green, Blue }
export function plain(a: number, b: number): number { return a + b; }
export function other(a: string): string { return a; }
export function third(a: boolean): boolean { return !a; }
export const arrow = (x: number): number => x * 2;
export const twice = (x: number): number => x + x;
export interface Shape { area(): number }
export type Id = string | number;
export let answer = 42;
`);
fs.writeFileSync(path.join(subject, 'shapes.ts'), `export class Square {
  constructor(private side: number) {}
  area(): number { return this.side * this.side; }
  perimeter(): number { return 4 * this.side; }
}
export class Circle {
  radius = 2;
  area(): number { return 3 * this.radius * this.radius; }
}
export function total(items: number[]): number { return items.reduce((a, b) => a + b, 0); }
export enum Kind { Square, Circle }
export type Pair = [number, number];
export interface Named { name: string }
export const label = (n: Named): string => n.name;
export var legacy = 'x';
`);
fs.writeFileSync(path.join(subject, 'ambient.ts'), 'declare const ambientProbe: string;\nexport function overload(a: string): string;\nexport function overload(a: any) { return a; }\n');
const git = (...args) => cp.execFileSync('git', ['-C', subject, ...args], { stdio: ['ignore', 'pipe', 'pipe'] });
git('init', '-q');
git('add', '.');
git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'test fixture');
const manifest = path.join(root, 'manifest.json');
fs.writeFileSync(manifest, JSON.stringify({ subjects: [{ root: subject, commit: git('rev-parse', 'HEAD').toString().trim() }] }));

const bin = path.join(root, 'bin'), tmp = path.join(root, 'tmp');
fs.mkdirSync(bin);
fs.mkdirSync(tmp);
const filter = path.join(root, 'filter.cjs');
// The perturbation of each file is fixed by a digest of its name, the same at both commits.
fs.writeFileSync(filter, `'use strict';
const fs = require('node:fs');
const { createHash } = require('node:crypto');
const [file, mode] = process.argv.slice(2);
const envelope = JSON.parse(fs.readFileSync(file));
const reason = ${JSON.stringify(resourceReason)};
for (const row of envelope.files || []) {
  const symbols = row.result?.symbols;
  if (!Array.isArray(symbols) || !symbols.length) continue;
  const h = createHash('sha256').update(row.path).digest()[0] % 13;
  const at = symbols.findIndex(symbol => symbol.node && symbol.body_fingerprint);
  if (at < 0) continue;
  const first = symbols[at];
  if (h === 1) symbols.push(structuredClone(first));
  else if (h === 2) { row.result.incomplete = true; row.result.incompleteReason = reason; }
  else if (h === 3) symbols.push({ ...structuredClone(first), name: 'zz', node: { ...first.node, start_byte: first.node.start_byte + 1, end_byte: first.node.end_byte + 1 } });
  else if (h === 4) first.body_fingerprint = 'v1:sha256:' + '0'.repeat(64);
  else if (h === 5) symbols.splice(at, 1);
  else if (h === 6) symbols.push(structuredClone(first), structuredClone(first), { ...structuredClone(first), node: { ...first.node, start_byte: 900000, end_byte: 900010 } });
  else if (h === 7 && mode === 'in') first.name = first.name + 'X';
}
process.stdout.write(JSON.stringify(envelope) + '\\n');
`);
const reader = path.join(bin, 'reader');
fs.writeFileSync(reader, `#!/bin/sh
out="${tmp}/out.$$"
"${real}" "$@" > "$out"; st=$?
mode=worker; [ "$2" = -in-process ] && mode=in
"${node}" "${filter}" "$out" "$mode" || st=3
rm -f "$out"
exit $st
`, { mode: 0o755 });
const commit = 'b'.repeat(40);
fs.writeFileSync(path.join(bin, 'go'), `#!/bin/sh\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });

function holdout(inst, mode, args) {
  const r = cp.spawnSync(node, [path.join(inst, 'holdout.cjs'), mode, '--runtime', runtime, ...args],
    { encoding: 'utf8', env: { ...process.env, PATH: bin + path.delimiter + process.env.PATH } });
  return r;
}
function sequence(label, inst) {
  const dir = path.join(root, label);
  fs.mkdirSync(dir);
  const d1 = path.join(dir, 'd1'), r1 = path.join(dir, 'r1'), d2 = path.join(dir, 'd2');
  const steps = [];
  const step = (name, r, okExit = [0]) => {
    steps.push(name + ':' + r.status);
    const log = [d1, d2].map(d => path.join(d, 'private-error.log')).filter(f => fs.existsSync(f)).map(f => fs.readFileSync(f, 'utf8').split('\n').slice(0, 3).join(' | '));
    assert.ok(okExit.includes(r.status), label + ' ' + name + ' exit ' + r.status + ': ' + r.stderr + log.join('; '));
  };
  step('dry', holdout(inst, 'dry', ['--manifest', manifest, '--private', d1]));
  const seal = json(path.join(d1, 'preflight.json')).plan;
  step('run', holdout(inst, 'run', ['--manifest', manifest, '--private', d1, '--reader', reader, '--commit', commit, '--seal', seal]));
  step('regrade', holdout(inst, 'regrade', ['--private', r1, '--prior', d1, '--reader', reader, '--commit', commit, '--repair-shapes', 'function']));
  step('dry2', holdout(inst, 'dry', ['--manifest', manifest, '--private', d2]));
  const seal2 = json(path.join(d2, 'preflight.json')).plan;
  const carry = holdout(inst, 'run', ['--manifest', manifest, '--private', d2, '--reader', reader, '--commit', commit, '--seal', seal2,
    '--carry', path.join(r1, 'identity-check.json')]);
  step('carry', carry);
  const instrument = json(path.join(d1, 'preflight.json')).instrument;
  const masks = [[instrument, '<INSTRUMENT>'], [seal, '<PLAN>'], [seal2, '<PLAN2>'],
    [sha(fs.readFileSync(path.join(d1, 'preflight.json'))), '<D1-RECEIPT>'], [sha(fs.readFileSync(path.join(d1, 'campaign-result.json'))), '<D1-RESULT>'],
    [sha(fs.readFileSync(path.join(r1, 'regrade-result.json'))), '<R1-RESULT>'], [sha(fs.readFileSync(path.join(d2, 'preflight.json'))), '<D2-RECEIPT>'],
    [d1, '<D1>'], [r1, '<R1>'], [d2, '<D2>']];
  return { label, dir, masks, steps, seal, findings: json(path.join(d1, 'private-findings.json')), result: json(path.join(d1, 'campaign-result.json')),
    carried: json(path.join(d2, 'campaign-result.json')) };
}
function walk(dir, rel = '') {
  const out = [];
  for (const name of fs.readdirSync(path.join(dir, rel)).sort()) {
    const r = rel ? rel + '/' + name : name;
    if (fs.lstatSync(path.join(dir, r)).isDirectory()) out.push(...walk(dir, r)); else out.push(r);
  }
  return out;
}
function masked(run, file) {
  let text = fs.readFileSync(path.join(run.dir, file)).toString('latin1');
  for (const [value, mark] of run.masks) text = text.split(value).join(mark);
  return text;
}
function compare(a, b, sink) {
  const fa = walk(a.dir), fb = walk(b.dir);
  sink(JSON.stringify(fa) === JSON.stringify(fb), a.label + ' and ' + b.label + ': the same ' + fa.length + ' files, spools included');
  const differ = fa.filter(f => fb.includes(f) && masked(a, f) !== masked(b, f));
  sink(differ.length === 0, a.label + ' and ' + b.label + ': every file byte-equal after the placeholders' + (differ.length ? ' (differ: ' + differ.join(', ') + ')' : ''));
  return differ;
}

console.log('== a2: graded results on plans each commit seals itself');
const before = sequence('earlier', earlier), after = sequence('repair', here);
console.log('  steps ' + before.steps.join(' ') + ' | ' + after.steps.join(' '));
const errors = {};
for (const entry of after.findings) { const key = entry.error || (entry.extra ? 'extra' : entry.nativeRefused ? 'native-refused' : 'other'); errors[key] = (errors[key] || 0) + 1; }
console.log('  findings ' + after.findings.length + ' entries ' + JSON.stringify(errors));
console.log('  result ' + after.result.state + ' cell ' + after.result.cell + ', b8 resource files ' + Object.keys(after.result.bars.b8.resourceFiles).length +
  ', carry identity ' + after.carried.identityCarryVerified);
check(['duplicate-span', 'resource-refusal-excluded', 'unexpected-fingerprint', 'wrong-body', 'missing-span', 'transport-mismatch'].every(e => after.findings.some(f => f.error === e)),
  'the outputs reach duplicate-span, resource refusal, unexpected, wrong-body, missing-span and transport-mismatch');
check(after.result.state !== 'operational-stop' && after.carried.identityCarryVerified === true, 'the run completes and the carry proof verifies at the repair');
const differ = compare(before, after, check);
for (const f of differ.slice(0, 3)) {
  const x = masked(before, f), y = masked(after, f);
  let i = 0; while (i < x.length && x[i] === y[i]) i++;
  console.log('  first difference in ' + f + ' at ' + i + ': ' + JSON.stringify(x.slice(Math.max(0, i - 80), i + 80)) + ' vs ' + JSON.stringify(y.slice(Math.max(0, i - 80), i + 80)));
}
const oneHit = mutant('one-hit', here, [['grade.cjs', '    entries.push(s);\n', '    if(!entries.length) entries.push(s);\n']]);
const indent = mutant('indent', here, [['grade.cjs', "text.replace(/\\n/g,'\\n  ')", "text.replace(/\\n/g,'\\n   ')"]]);
for (const [name, dir] of [['one hit per span', oneHit], ['the findings indent', indent]]) {
  const run = sequence('mutant-' + path.basename(dir), dir);
  const lines = [];
  compare(before, run, (ok, what) => lines.push([ok, what]));
  const failed = lines.filter(([ok]) => !ok);
  check(failed.length > 0, 'a2 on the mutant that changes ' + name + ' fails (' + (failed[0]?.[1] || '-').slice(0, 160) + ')');
}

console.log('== R6 a: span trimming struck; the refused-partner case');
{
  const caseDir = path.join(root, 'r6a');
  fs.mkdirSync(caseDir);
  const fp = c => 'v1:sha256:' + c.repeat(64);
  const side = (file, start) => ({ file, shape: 'function', bodyless: false, span: { start_byte: start, end_byte: start + 10 }, wireName: 'f' + start,
    kinds: ['function'], native: { body: fp('a'), signature: fp('b'), context: fp('c') } });
  const symbol = (s, start = s.span.start_byte) => ({ node: { start_byte: start, end_byte: start + 10 }, name: s.wireName, kind: 'function',
    body_fingerprint: fp('a'), signature_fingerprint: fp('b'), context: fp('c') });
  const pair = (a, b) => ({ a, b, expect: { body: 'equal', signature: 'equal', context: 'equal' }, changedSpan: false });
  const A = side('source-0-0.ts', 10), R = side('source-0-1.ts', 30);
  const fillers = Array.from({ length: 31 }, (_, i) => side('variant-' + i + '.ts', 50 + i * 20));
  const pairs = [pair(A, fillers[0])];
  for (let i = 1; i < 31; i += 2) pairs.push(pair(fillers[i], fillers[i + 1]));
  pairs.push(pair({ ...R }, { ...A }));
  const outputs = {};
  // The partner A: three symbols at its referenced span and one at a span no pair references.
  outputs[A.file] = { path: A.file, result: { dialect: 'typescript', symbols: [symbol(A), symbol(A), symbol(A), symbol(A, 700)] } };
  outputs[R.file] = { path: R.file, result: { dialect: 'typescript', incomplete: true, incompleteReason: resourceReason, symbols: [symbol(R)] } };
  for (const f of fillers) outputs[f.file] = { path: f.file, result: { dialect: 'typescript', symbols: [symbol(f)] } };
  const outFile = path.join(caseDir, 'outputs.json');
  fs.writeFileSync(outFile, JSON.stringify(outputs));
  const mapReader = path.join(caseDir, 'map-reader.cjs');
  fs.writeFileSync(mapReader, `'use strict';
const outputs = JSON.parse(require('node:fs').readFileSync(${JSON.stringify(outFile)}));
const args = process.argv.slice(2); args.shift(); if (args[0] === '-in-process') args.shift(); args.splice(0, 2);
process.stdout.write(JSON.stringify({ schema_version: 1, files: args.map(f => outputs[f]) }) + '\\n');
`);
  const caseReader = path.join(caseDir, 'reader');
  fs.writeFileSync(caseReader, `#!/bin/sh\nexec "${node}" "${mapReader}" "$@"\n`, { mode: 0o755 });
  const paths = [...new Set(pairs.flatMap(p => [p.a.file, p.b.file]))];
  check(paths.indexOf(A.file) < 32 && paths.indexOf(R.file) >= 32, 'the refused file arrives in a later batch than its partner (' + paths.indexOf(A.file) + ', ' + paths.indexOf(R.file) + ')');
  const nativeFacts = { [A.file]: [A], [R.file]: [R] };
  const receipt = { minima: { b2: 1, b3: 1, b5: 1, b6: 1, b8: 1 }, shapes: require('./protocol.cjs').shapes, cappedShapes: {} };
  const earlierCopy = mutant('earlier-export', earlier, [['grade.cjs', '\nmodule.exports={run,', '\nmodule.exports={gradePairs,run,']]);
  const planRule = mutant('plan-trim-rule', here, [['grade.cjs',
    '      products.set(file,{inProcess:{error:ar.error,spans:group(ar.symbols),skip,resource},transportMismatch,resource});',
    `      let spans=group(ar.symbols);
      if(!resource) { const kept=new Map(); for(const p of pairs) for(const s of [p.a,p.b]) if(s.file===file) {
        const k=s.span.start_byte+':'+s.span.end_byte; if(spans.has(k)) kept.set(k,spans.get(k).slice(0,2)); } spans=kept; }
      products.set(file,{inProcess:{error:ar.error,spans,skip,resource},transportMismatch,resource});`]]);
  const grade = dir => {
    const log = [];
    const stat = require(path.join(dir, 'grade.cjs')).gradePairs(structuredClone(pairs), 'b3', { reader: caseReader, nativeFacts }, caseDir, receipt, log);
    return JSON.stringify({ stat, log });
  };
  const today = grade(earlierCopy), repair = grade(here), rule = grade(planRule);
  const issues = JSON.parse(today).stat.issues;
  console.log('  earlier issues ' + JSON.stringify(issues) + '; plan rule issues ' + JSON.stringify(JSON.parse(rule).stat.issues));
  check(issues['unexpected-fingerprint'] >= 4, 'the case reaches every symbol of the partner (unexpected-fingerprint ' + issues['unexpected-fingerprint'] + ')');
  check(repair === today, 'R6 a: the repair\'s gradePairs gives the earlier stat and findings byte for byte');
  check(rule !== today, 'R6 a: the plan\'s original trimming rule, as a mutant, does not');
}

if (failures.length) { console.log(failures.length + ' parity control line(s) failed'); process.exitCode = 1; }
else console.log('Graded results, findings bytes and the refused-partner case equal the earlier commit; the mutants fail.');
