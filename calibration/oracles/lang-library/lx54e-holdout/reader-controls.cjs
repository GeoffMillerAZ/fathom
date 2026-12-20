'use strict';

// F209 controls for the plan reader, outside the instrument's files and with no hook inside it. Usage:
//   reader-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> [c1]
// The earlier instrument is the commit the repair sits on. Every leg runs on this instrument and must pass;
// each "able to fail" leg runs the same check on the earlier instrument or on a mutant built in scratch and
// must fail there.
//   a1  parse parity on the same bytes at chunk sizes 1, 2, 3, 7, 64 and 8 MiB (F208-R6 a), with mutants m1 to m4;
//       the line reader and the streamed identity against the earlier readJsonLines and identityProven.
//   R5  strictness at the frame: each case is built from each commit's own sealed fixture with the same edit and
//       sealed again (receipt and seal), so the earlier grader accepts it and this one refuses it before
//       campaign-started; the no-deeper cases are accepted by both. Writer bytes: the earlier instrument's plan
//       of the same fixture equals this plan with only the head's instrument value swapped.
//   R2 f the controlled reader changes the plan on a chosen call (bars, base and native facts, in a run and in a
//       regrade); a preload changes the prior plan of a carry proof between its reads, and a capture after its
//       read. Each reads the named reason and the count of product calls that took a value from the change.
//   c1  (with the argument c1) a plan above the string limit, built from the fixture with no subject opened: the
//       earlier grader stops on the string limit and this one writes campaign-started.
// LX54E_KEEP_PLANS=<dir> copies each fixture's sealed plan and receipt there, for the lane's swap check.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');
const { isDeepStrictEqual } = require('node:util');
const { constants: bufferConstants } = require('node:buffer');

const [runtime, scratch, earlierArg, extra] = process.argv.slice(2);
if (!runtime || !scratch || !earlierArg) throw Error('usage: reader-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> [c1]');
const here = __dirname, earlier = path.resolve(earlierArg);
assert.ok(fs.existsSync(path.join(earlier, 'grade.cjs')), 'the earlier instrument has no grade.cjs');
assert.ok(!fs.existsSync(path.join(earlier, 'plan-reader.cjs')), 'the earlier instrument already has a plan reader');
const root = fs.mkdtempSync(path.join(path.resolve(scratch), 'lx54e-reader-'));
process.on('exit', () => fs.rmSync(root, { recursive: true, force: true }));
const keep = process.env.LX54E_KEEP_PLANS && path.resolve(process.env.LX54E_KEEP_PLANS);
const t188Capture = process.env.T188_CAPTURE_DIR && path.resolve(process.env.T188_CAPTURE_DIR);
const t188StageOrder = {
  'readerControls.deeperCases': [
    'deeper:element key order',
    'deeper:white space inside an element',
    'deeper:an escape spelling inside an element',
    'deeper:a repeated key inside an element',
  ],
  'stopInRun.bars': ['run'],
  'stopInRun.base': ['run'],
  'stopInRun.nativeFacts': ['run'],
  stopInRegrade: ['clean-run', 'regrade'],
  stopInCarry: ['clean-run', 'clean-regrade', 'carry-run'],
  captureInCarry: ['clean-run', 'clean-regrade', 'carry-run'],
  captureInRegrade: ['clean-run', 'regrade'],
};
let t188Context = null;
const t188Records = [];
const instrumentFiles = ['holdout.cjs', 'selection.cjs', 'native.cjs', 'pairs.cjs', 'mutations.cjs', 'grade.cjs', 'protocol.cjs', 'skip.cjs'];
const sha = b => createHash('sha256').update(b).digest('hex');
const read = f => fs.readFileSync(f, 'utf8');
const json = f => JSON.parse(fs.readFileSync(f));
const failures = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failures.push(what); };
// An "able to fail" leg: the checks run silently and at least one must fail.
function mustFail(label, run) {
  const lines = [];
  const sink = (ok, what) => lines.push([ok, what]);
  let thrown = null;
  try { run(sink); } catch (error) { thrown = error; }
  const failed = lines.filter(([ok]) => !ok).map(([, what]) => what);
  const shown = thrown ? 'threw: ' + thrown.message.split('\n')[0] : failed.length + ' of ' + lines.length + ' lines fail, first: ' + (failed[0] || '-');
  check(thrown !== null || failed.length > 0, label + ' fails (' + shown + ')');
}
const resourceReason = "the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";

// ---- Fixture subject, manifest, controlled reader ----
const subject = path.join(root, 'subject');
fs.mkdirSync(subject);
fs.writeFileSync(path.join(subject, 'widgets.ts'), `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
  shrink(n: number): number { return this.size - n; }
}
export enum Color { Red, Green }
export function plain(a: number, b: number): number { return a + b; }
export function other(a: string): string { return a; }
export const arrow = (x: number): number => x * 2;
export interface Shape { area(): number }
export type Id = string | number;
export let answer = 42;
`);
fs.writeFileSync(path.join(subject, 'ambient.ts'), 'declare const ambientProbe: string;\n');
const git = (...args) => cp.execFileSync('git', ['-C', subject, ...args], { stdio: ['ignore', 'pipe', 'pipe'], env: {
  ...process.env, GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z', GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
} });
git('init', '-q');
git('add', '.');
git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'test fixture');
const manifest = path.join(root, 'manifest.json');
fs.writeFileSync(manifest, JSON.stringify({ subjects: [{ root: 'subject', commit: git('rev-parse', 'HEAD').toString().trim() }] }));

const bin = path.join(root, 'bin');
fs.mkdirSync(bin);
const reader = path.join(bin, 'reader');
// Counts its calls, logs each argv, changes LX54E_FLIP_FILE at call LX54E_FLIP_AT, exits 2 at call
// LX54E_STOP_AT, and otherwise answers a complete TypeScript envelope with no symbols for every file, or a
// resource refusal on both transports for the file LX54E_REFUSE.
fs.writeFileSync(reader, `#!/bin/sh
n=$(cat "$LX54E_COUNT" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$LX54E_COUNT"
printf '%s\\n' "$*" >> "$LX54E_ARGV"
if [ "\${LX54E_FLIP_AT:-0}" = "$n" ]; then printf '%s' "$LX54E_FLIP_BYTES" | dd of="$LX54E_FLIP_FILE" bs=1 seek="$LX54E_FLIP_OFFSET" conv=notrunc 2>/dev/null; fi
[ "\${LX54E_STOP_AT:-0}" = "$n" ] && exit 2
shift; [ "$1" = -in-process ] && shift; shift 2
printf '{"schema_version":1,"files":['; sep=
for f; do
  if [ "$f" = "\${LX54E_REFUSE:-}" ]; then printf '%s{"path":"%s","result":{"dialect":"typescript","incomplete":true,"notes":["extractor error: %s"],"symbols":[]}}' "$sep" "$f" "$LX54E_REASON"
  else printf '%s{"path":"%s","result":{"dialect":"typescript","symbols":[]}}' "$sep" "$f"; fi
  sep=,
done
printf ']}\\n'
`, { mode: 0o755 });
const commit = 'a'.repeat(40);
fs.writeFileSync(path.join(bin, 'go'), `#!/bin/sh\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });
const count = path.join(root, 'count'), argvLog = path.join(root, 'argv');

let serial = 0;
const fresh = name => path.join(root, name + '-' + (serial++));
function holdout(inst, mode, args, env = {}, pre = []) {
  const privateAt = args.indexOf('--private');
  const priorAt = args.indexOf('--prior');
  const sourceDir = mode === 'regrade' && priorAt >= 0 ? args[priorAt + 1] : privateAt >= 0 ? args[privateAt + 1] : null;
  const planPath = sourceDir && path.join(sourceDir, 'private-plan.json');
  const receiptPath = sourceDir && path.join(sourceDir, 'preflight.json');
  const initialPlan = mode === 'dry' || !planPath || !fs.existsSync(planPath) ? null : fs.readFileSync(planPath);
  const initialReceipt = mode === 'dry' || !receiptPath || !fs.existsSync(receiptPath) ? null : fs.readFileSync(receiptPath);
  fs.writeFileSync(count, '0');
  fs.writeFileSync(argvLog, '');
  const result = cp.spawnSync(path.join(runtime, 'node.sh'), [...pre, path.join(inst, 'holdout.cjs'), mode, '--runtime', runtime, ...args], {
    encoding: 'utf8',
    env: { ...process.env, PATH: bin + path.delimiter + process.env.PATH, LX54E_COUNT: count, LX54E_ARGV: argvLog, LX54E_REASON: resourceReason, ...env },
  });
  const out = { ...result, calls: Number(read(count).trim()), argv: read(argvLog).split('\n').filter(Boolean) };
  if (t188Capture && t188Context && inst === here && (mode === 'run' || mode === 'regrade')) {
    const { control, stages, index } = t188Context;
    if (index >= stages.length) throw Error('T188 unexpected invocation ' + control + '/' + mode);
    const stage = stages[index];
    t188Context.index++;
    if (!initialPlan || !initialReceipt) throw Error('T188 missing seal-time plan or receipt for ' + control + '/' + stage);
    const resultName = mode === 'regrade' ? 'regrade-result.json' : 'campaign-result.json';
    const resultPath = privateAt >= 0 ? path.join(args[privateAt + 1], resultName) : null;
    const dir = path.join(t188Capture, control, stage);
    fs.mkdirSync(path.dirname(dir), { recursive: true });
    fs.mkdirSync(dir);
    fs.writeFileSync(path.join(dir, 'private-plan.json'), initialPlan);
    fs.writeFileSync(path.join(dir, 'preflight.json'), initialReceipt);
    const present = Boolean(resultPath && fs.existsSync(resultPath));
    if (present) fs.copyFileSync(resultPath, path.join(dir, resultName));
    const absenceAssertion = !present && control === 'stopInCarry' && stage === 'carry-run'
      ? 'prior base in a carry: 0 product calls and no campaign-started' : null;
    const record = { control, stage, mode, resultName, resultPresent: present, absenceAssertion };
    fs.writeFileSync(path.join(dir, 'record.json'), JSON.stringify(record, null, 2) + '\n');
    t188Records.push(record);
  }
  return out;
}

function runT188Control(control, run) {
  if (!t188Capture) return run();
  if (t188Context) throw Error('nested T188 capture');
  const stages = t188StageOrder[control];
  if (!stages) throw Error('unknown T188 control ' + control);
  t188Context = { control, stages, index: 0 };
  try {
    run();
  } finally {
    const used = t188Context.index;
    t188Context = null;
    if (used !== stages.length) throw Error('T188 invocation count for ' + control + ': ' + used + ' of ' + stages.length);
  }
}
function dry(inst, name) {
  const dir = fresh(name);
  const result = holdout(inst, 'dry', ['--manifest', manifest, '--private', dir]);
  assert.equal(result.status, 0, result.stderr);
  if (keep) {
    fs.mkdirSync(keep, { recursive: true });
    const tag = path.basename(dir) + (inst === here ? '-repair' : inst === earlier ? '-earlier' : '-mutant');
    fs.copyFileSync(path.join(dir, 'private-plan.json'), path.join(keep, tag + '.plan.json'));
    fs.copyFileSync(path.join(dir, 'preflight.json'), path.join(keep, tag + '.preflight.json'));
  }
  return cohort(dir);
}
const cohort = dir => ({ dir, plan: path.join(dir, 'private-plan.json'), receipt: json(path.join(dir, 'preflight.json')) });
const runCohort = (inst, c, env = {}, pre = [], extraArgs = []) => holdout(inst, 'run', ['--manifest', manifest, '--private', c.dir,
  '--reader', reader, '--commit', commit, '--seal', c.receipt.plan, ...extraArgs], env, pre);
const regradeCohort = (inst, prior, env = {}, pre = []) => {
  const dir = fresh('regrade');
  return { dir, result: holdout(inst, 'regrade', ['--private', dir, '--prior', prior.dir, '--reader', reader, '--commit', commit, '--repair-shapes', 'function'], env, pre) };
};
// A sealed copy of a pristine dry directory with its plan bytes replaced: receipt.plan and the seal follow.
function sealedCopy(pristine, name, bytes) {
  const dir = fresh(name);
  fs.cpSync(pristine.dir, dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'private-plan.json'), bytes);
  const receipt = json(path.join(dir, 'preflight.json'));
  receipt.plan = sha(bytes);
  fs.writeFileSync(path.join(dir, 'preflight.json'), JSON.stringify(receipt, null, 2) + '\n');
  return cohort(dir);
}
const started = c => fs.existsSync(path.join(c.dir, 'campaign-started.json'));

function mutant(name, edits) {
  const dir = path.join(root, 'mutant-' + name);
  fs.cpSync(here, dir, { recursive: true });
  for (const [file, from, to] of edits) {
    const target = path.join(dir, file), text = read(target);
    assert.equal(text.split(from).length, 2, 'mutant ' + name + ': the edit site is not found exactly once');
    fs.writeFileSync(target, text.replace(from, to));
  }
  return dir;
}

// ---- a1: parse parity on the same bytes ----
const MiB8 = 8 * 1024 * 1024;
const L = s => Buffer.from(s, 'latin1');
function frameBytes(parts) { return Buffer.concat(parts.map(p => typeof p === 'string' ? Buffer.from(p) : p)); }
// Adversarial plans in the frame: strings holding structural bytes and escapes, U+2028/9, astral characters, a
// lone surrogate escape, invalid UTF-8, empty arrays and objects, deep nesting, white space inside elements,
// a __proto__ key, an escaped key, more than one grain of base.
const weird = ['a"b', 'c\\d', '\\"', ']', '}', ',', '{', ':', '[', '  ', '\u{1F600}'];
function adversarial(broken) {
  const keys = ['"source-0-0.ts"', '"__proto__"', '"a\\u0062.ts"', '"\u{1F600}.ts"', '"constructor"'];
  const facts = ['[{"wireName":"f","span":{"start_byte":1,"end_byte":4},"note":"]},{"}]', '[]', '[ {"k" : [1, 2] } ]', '[{"x":"\\ud800"}]', '[]'];
  const subjects = [...weird.map(w => JSON.stringify(w)), '"\\ud800"', L('"x\xff\xc3"'), L('"y\xe2\x82"'),
    '['.repeat(400) + ']'.repeat(400), '[]', '{}', '[1, 2]', '{"a":1,"a":2}', '-0', '1e400'];
  const pair = (a, b, note) => '{"a":{"file":' + a + ',"span":{"start_byte":1,"end_byte":4}},"b":{"file":' + b + '},"note":' + JSON.stringify(note) + '}';
  const b2 = [pair('"source-0-0.ts"', '"__proto__"', ']},{'), pair('"constructor"', '"ab.ts"', '\\"'), pair('"source-0-0.ts"', '"constructor"', ' ')];
  if (broken) b2.push('{"a":null,"b":{"file":"x"}}');
  const b5 = [pair('"\u{1F600}.ts"', '"source-0-0.ts"', '{')];
  const b6 = broken ? [pair('"missing.ts"', '"source-0-0.ts"', 'x')] : [];
  const base = [];
  for (let i = 0; i < 30; i++) base.push(JSON.stringify({ filename: i % 3 ? 'source-0-0.ts' : 'ab.ts', control: i % 7 === 0, shape: [{ shape: 'function', note: weird[i % weird.length] }] }));
  base.push('{"filename":"\u{1F600}.ts","k":"]","shape":[]}', '{"filename" : "constructor", "shape" : [ ]}');
  if (broken) base.push('null', '{"filename":"missing.ts"}');
  const join = items => items.reduce((acc, item, i) => acc.concat(i ? [',', item] : [item]), []);
  return frameBytes(['{"version":1,"manifest":"m","runtime":"r","instrument":"i","subjects":[', ...join(subjects),
    '],"inputDigests":{', ...join(keys.map((k, i) => k + ':"d' + i + '"')), '},"nativeFacts":{', ...join(keys.map((k, i) => k + ':' + facts[i])),
    '},"bars":{"b2":[', ...join(b2), '],"b3":[],"b5":[', ...join(b5), '],"b6":[', ...join(b6), ']},"base":[', ...join(base),
    '],"cappedShapes":{"b2":[],"b3":["function"],"b5":[],"b6":[],"b8":["enum"]}}\n']);
}
const emptyPlan = frameBytes(['{"version":1,"manifest":"m","runtime":"r","instrument":"i","subjects":[],"inputDigests":{},"nativeFacts":{},',
  '"bars":{"b2":[],"b3":[],"b5":[],"b6":[]},"base":[],"cappedShapes":{"b2":[],"b3":[],"b5":[],"b6":[],"b8":[]}}\n']);
const earlierGrade = require(path.join(earlier, 'grade.cjs'));
// The checks of today's run loops (grade.cjs 668 to 671 at the earlier commit), on a parsed plan.
function todaysDeferred(plan) {
  try {
    for (const batch of Object.values(plan.bars)) for (const p of batch) for (const side of [p.a, p.b]) {
      if (!(side.file in plan.inputDigests)) throw Error('comparison references an unfrozen file');
    }
    for (const b of plan.base) if (!(b.filename in plan.inputDigests)) throw Error('coverage references an unfrozen file');
  } catch (error) { return error.constructor.name + ': ' + error.message; }
  return null;
}
function todaysSelected(plan) {
  try {
    const selected = new Set((plan?.base || []).filter(item => !item.control).map(item => item.filename));
    for (const pairs of Object.values(plan?.bars || {})) for (const pair of pairs) { selected.add(pair.a.file); selected.add(pair.b.file); }
    return [...selected].sort();
  } catch (error) { return error.constructor.name + ': ' + error.message; }
}
function a1(mod, files, sink) {
  for (const [label, file] of files) {
    const bytes = fs.readFileSync(file), parsed = JSON.parse(bytes);
    for (const chunk of [1, 2, 3, 7, 64, MiB8]) {
      const tag = label + ' chunk ' + chunk;
      let view;
      try { view = mod.readPlan(file, { chunk }); } catch (error) { sink(false, tag + ': read: ' + error.message); continue; }
      try {
        const nativeFacts = {};
        for (const key of view.nativeFacts.entries.keys()) Object.defineProperty(nativeFacts, key, { value: view.nativeFacts.lookup(key), writable: true, enumerable: true, configurable: true });
        const material = { version: view.version, manifest: view.manifest, runtime: view.runtime, instrument: view.instrument, subjects: view.subjects,
          inputDigests: view.inputDigests, nativeFacts, bars: Object.fromEntries(Object.entries(view.bars).map(([k, s]) => [k, [...s]])),
          base: [...view.base], cappedShapes: view.cappedShapes };
        sink(JSON.stringify(material) === JSON.stringify(parsed) && isDeepStrictEqual(material, parsed), tag + ': the streamed plan equals JSON.parse of the bytes');
        sink(view.sha256 === sha(bytes) && view.size === bytes.length, tag + ': SHA-256 and size of the bytes');
        const frozen = ['b2', 'b3', 'b5', 'b6'].map(k => [view.bars[k].frozen, parsed.bars[k]]).concat([[view.base.frozen, parsed.base]]);
        sink(frozen.every(([mine, rows]) => isDeepStrictEqual(mine, earlierGrade.bindFrozenPopulation({}, rows).frozenPopulation)),
          tag + ': the five frozen-population digests equal the earlier bindFrozenPopulation');
        sink(['b2', 'b3', 'b5', 'b6'].every(k => {
          let mine, today;
          try { mine = view.bars[k].paths; } catch (error) { mine = error.constructor.name + ': ' + error.message; }
          try { today = [...new Set(parsed.bars[k].flatMap(p => [p.a.file, p.b.file]))]; } catch (error) { today = error.constructor.name + ': ' + error.message; }
          return isDeepStrictEqual(mine, today);
        }), tag + ': each bar\'s path order');
        let selected;
        try { selected = [...view.selected].sort(); } catch (error) { selected = error.constructor.name + ': ' + error.message; }
        sink(isDeepStrictEqual(selected, todaysSelected(parsed)), tag + ': the selected-file set');
        const deferred = view.deferred ? view.deferred.constructor.name + ': ' + view.deferred.message : null;
        sink(deferred === todaysDeferred(parsed), tag + ': the deferred unfrozen-file check (' + deferred + ')');
        sink(isDeepStrictEqual(Object.keys(view.inputDigests), Object.keys(parsed.inputDigests)), tag + ': inputDigests key order');
        const names = [...Object.keys(parsed.nativeFacts), 'toString', 'constructor', '__proto__', 'hasOwnProperty', 'absent.ts', 5];
        sink(names.every(name => { const mine = view.nativeFacts.lookup(name), today = parsed.nativeFacts[name];
          return mine === today || (typeof today === 'object' && today !== null && isDeepStrictEqual(mine, today)); }), tag + ': nativeFacts answers every name as the parsed object does');
      } catch (error) { sink(false, tag + ': ' + error.message); }
      finally { view.close(); }
    }
  }
}

// ---- The line reader and the streamed identity against the earlier code ----
const todaysReadJsonLines = file => fs.readFileSync(file, 'utf8').split('\n').filter(Boolean).map(line => JSON.parse(line));
function linesAndIdentity(gradeMod, readerMod, sink) {
  const dir = fresh('identity');
  fs.mkdirSync(dir);
  const span = { start_byte: 1, end_byte: 4 };
  const expected = { shape: 'function', wireName: 'f', kinds: ['function'], span };
  const base = [{ filename: 'source-0-0.ts', shape: [expected] }, { filename: 'source-0-1.ts', shape: [] }, { filename: 'variant-0.ts', control: true, shape: [] }];
  const planFile = path.join(dir, 'plan.json');
  fs.writeFileSync(planFile, JSON.stringify({ version: 1, manifest: 'm', runtime: 'r', instrument: 'i', subjects: [], inputDigests: {}, nativeFacts: {},
    bars: { b2: [], b3: [], b5: [], b6: [] }, base, cappedShapes: { b2: [], b3: [], b5: [], b6: [], b8: [] } }) + '\n');
  const symbol = (node, name = 'f') => ({ node: { ...span, ...node }, name, kind: 'function', body_fingerprint: 'b', signature_fingerprint: 's', context: 'c' });
  const row = (p, symbols) => JSON.stringify({ path: p, result: { dialect: 'typescript', symbols } });
  const good = [row('source-0-0.ts', [symbol({}), symbol({ start_byte: 9, end_byte: 12 }, 'g')]), row('source-0-1.ts', [])];
  const moved = [row('source-0-0.ts', [symbol({ line: 7 }), symbol({ start_byte: 9, end_byte: 12 }, 'g')]), row('source-0-1.ts', [])];
  const other = [row('source-0-0.ts', [symbol({}, 'h')]), row('source-0-1.ts', [])];
  const files = {
    good: good.join('\n') + '\n', moved: moved.join('\n') + '\n', other: other.join('\n') + '\n',
    bom: '﻿' + good.join('\n') + '\n', crlf: good.join('\r\n') + '\r\n', blank: '\n\n' + good.join('\n\n') + '\n\n\n',
    invalid: Buffer.concat([L(row('source-0-0.ts', []).replace('typescript', 'type\xff\xe2\x82') + '\n'), Buffer.from(good[1] + '\n')]),
    missing: good[0] + '\n', duplicate: good.concat(good[0]).join('\n') + '\n', unfrozen: good.concat(row('variant-9.ts', [])).join('\n') + '\n',
    nullRow: 'null\n' + good.join('\n') + '\n', badSymbols: row('source-0-0.ts', 'abc') + '\n' + good[1] + '\n',
    parseError: good[0] + '\n{"path":\n', control: good.concat(row('variant-0.ts', [])).join('\n') + '\n', empty: '',
  };
  const fileOf = name => { const f = path.join(dir, name + '.jsonl'); if (!fs.existsSync(f)) fs.writeFileSync(f, files[name]); return f; };
  const outcome = fn => { try { return { value: fn() }; } catch (error) { return { error: error.constructor.name + ': ' + error.message }; } };
  // The line reader alone, at several read sizes, on every file.
  for (const name of Object.keys(files)) for (const chunk of [1, 2, 3, 7, 64, MiB8]) {
    const today = outcome(() => todaysReadJsonLines(fileOf(name)));
    const rows = [];
    const mine = outcome(() => { const r = readerMod.readJsonLinesOnce(fileOf(name), row => rows.push(row), chunk); if (r.error) throw r.error;
      if (r.sha256 !== sha(fs.readFileSync(fileOf(name)))) throw Error('hash differs'); return rows; });
    sink(isDeepStrictEqual(mine, today), 'lines ' + name + ' chunk ' + chunk + ': the same rows or the same parse error');
  }
  // identityProven against the earlier code, on four captures and two repaired-shape lists.
  const cases = [
    ['good', 'good', 'good', 'good'], ['good', 'good', 'moved', 'good'], ['good', 'good', 'other', 'good'], ['good', 'good', 'good', 'other'],
    ['good', 'good', 'other', 'missing'], ['good', 'missing', 'other', 'good'], ['missing', 'good', 'good', 'good'], ['duplicate', 'good', 'good', 'good'],
    ['unfrozen', 'good', 'good', 'good'], ['nullRow', 'good', 'good', 'good'], ['badSymbols', 'good', 'good', 'good'], ['good', 'good', 'parseError', 'good'],
    ['bom', 'good', 'good', 'good'], ['crlf', 'blank', 'invalid', 'good'], ['control', 'good', 'good', 'good'], ['empty', 'empty', 'empty', 'empty'],
    ['good', 'parseError', 'nullRow', 'missing'],
  ];
  const view = readerMod.readPlan(planFile, { stage: 'carry', baseLabel: 'prior base' });
  try {
    for (const repaired of [['function'], [], 5]) for (const names of cases) {
      const today = outcome(() => earlierGrade.identityProven(...names.map(n => ({ schema_version: 1, files: todaysReadJsonLines(fileOf(n)) })),
        base.filter(item => !item.control), repaired));
      const projector = gradeMod.identityProjector(view.nonControlIndex(), repaired);
      const mine = outcome(() => { const caps = names.map(n => gradeMod.captureOnce(fileOf(n), projector)); view.nonControlBase();
        return gradeMod.identityProvenFrom(...caps.map(c => c.rows())); });
      sink(isDeepStrictEqual(mine, today), 'identity ' + names.join(',') + ' repaired ' + JSON.stringify(repaired) + ': ' + JSON.stringify(today));
    }
  } finally { view.close(); }
}

// ---- The plan's text, for edits and for change offsets ----
const latin = buf => buf.toString('latin1');
const topEntries = text => {
  const plan = JSON.parse(text);
  return Object.keys(plan).map(k => [JSON.stringify(k), JSON.stringify(plan[k])]);
};
const objectEntries = value => Object.keys(value).map(k => [JSON.stringify(k), JSON.stringify(value[k])]);
const build = entries => '{' + entries.map(([k, v]) => k + ':' + v).join(',') + '}';
const replaceValue = (entries, key, value) => entries.map(([k, v]) => k === JSON.stringify(key) ? [k, value] : [k, v]);
function strictCases(text) {
  const plan = JSON.parse(text), top = topEntries(text);
  const bars = objectEntries(plan.bars), facts = objectEntries(plan.nativeFacts), digests = objectEntries(plan.inputDigests), caps = objectEntries(plan.cappedShapes);
  const swap = (list, i, j) => { const copy = list.slice(); [copy[i], copy[j]] = [copy[j], copy[i]]; return copy; };
  const bodyNoLF = build(top);
  return [
    ['a repeated top-level key with the same value', build([top[0], top[0], ...top.slice(1)]) + '\n'],
    ['top-level sections reordered', build(swap(top, 1, 2)) + '\n'],
    ['bars reordered', build(replaceValue(top, 'bars', build(swap(bars, 0, 1)))) + '\n'],
    ['a repeated bar key', build(replaceValue(top, 'bars', build([...bars, bars[0]]))) + '\n'],
    ['nativeFacts keys reordered', build(replaceValue(top, 'nativeFacts', build(swap(facts, 0, 1)))) + '\n'],
    ['a nativeFacts key missing', build(replaceValue(top, 'nativeFacts', build(facts.slice(0, -1)))) + '\n'],
    ['an extra nativeFacts key', build(replaceValue(top, 'nativeFacts', build([...facts, ['"extra.ts"', '[]']]))) + '\n'],
    ['a repeated inputDigests key with the same value', build(replaceValue(replaceValue(top, 'inputDigests', build([...digests, digests[0]])),
      'nativeFacts', build([...facts, facts[0]]))) + '\n'],
    ['a repeated cappedShapes key with the same value', build(replaceValue(top, 'cappedShapes', build([...caps, caps[0]]))) + '\n'],
    ['cappedShapes keys reordered', build(replaceValue(top, 'cappedShapes', build(swap(caps, 0, 1)))) + '\n'],
    ['white space between top-level entries', '{' + top.map(([k, v]) => k + ':' + v).join(', ') + '}\n'],
    ['white space after a colon of the frame', bodyNoLF.replace('"base":[', '"base": [') + '\n'],
    ['white space before the first element of a section', bodyNoLF.replace('"base":[', '"base":[ ') + '\n'],
    ['two final line feeds', bodyNoLF + '\n\n'],
    ['no final line feed', bodyNoLF],
    ['a final CRLF', bodyNoLF + '\r\n'],
    ['an escaped frame key', bodyNoLF.replace('{"version":', '{"vers\\u0069on":') + '\n'],
    ['an escaped bar key', bodyNoLF.replace('"bars":{"b2":', '"bars":{"b\\u0032":') + '\n'],
    ['an unknown top-level key', build([...top, ['"extra"', '1']]) + '\n'],
    ['a missing bar', build(replaceValue(top, 'bars', build(bars.filter(([k]) => k !== '"b6"')))) + '\n'],
  ];
}
function deeperCases(text) {
  const plan = JSON.parse(text), top = topEntries(text);
  const i = plan.base.findIndex(item => !item.control), item = plan.base[i], itemText = JSON.stringify(item);
  const withItem = replacement => build(replaceValue(top, 'base', '[' + plan.base.map((b, j) => j === i ? replacement : JSON.stringify(b)).join(',') + ']')) + '\n';
  const reversed = JSON.stringify(Object.fromEntries(Object.entries(item).reverse()));
  assert.notEqual(reversed, itemText);
  return [
    ['element key order', withItem(reversed)],
    ['white space inside an element', withItem(JSON.stringify(item, null, 1))],
    ['an escape spelling inside an element', withItem(itemText.replace('"filename":"s', '"filename":"\\u0073'))],
    ['a repeated key inside an element', withItem('{"filename":' + JSON.stringify(item.filename) + ',' + itemText.slice(1))],
  ];
}

// ---- R2 f: a change between reads ----
// Calls per bar in a fixture: two per batch of 32 paths.
function callsPerBar(plan) {
  return Object.fromEntries(['b2', 'b3', 'b5', 'b6'].map(k => [k, 2 * Math.ceil(new Set(plan.bars[k].flatMap(p => [p.a.file, p.b.file])).size / 32)]));
}
const Q = n => 'Q'.repeat(n);
// Offsets of a value inside the plan text: the first match of `needle` at or after the first match of `after`.
function offsetOf(text, after, needle) {
  const from = text.indexOf(after);
  assert.ok(from >= 0, 'no ' + after);
  const at = text.indexOf(needle, from);
  assert.ok(at >= 0, 'no ' + needle + ' after ' + after);
  return at + needle.length;
}
function changeSpecs(c) {
  const text = latin(fs.readFileSync(c.plan)), plan = JSON.parse(text), calls = callsPerBar(plan);
  const bar = ['b2', 'b3', 'b5', 'b6'].find(k => plan.bars[k].length);
  assert.ok(bar, 'the fixture has a comparison bar');
  const before = ['b2', 'b3', 'b5', 'b6'].slice(0, ['b2', 'b3', 'b5', 'b6'].indexOf(bar)).reduce((n, k) => n + calls[k], 0);
  const allBars = Object.values(calls).reduce((a, b) => a + b, 0);
  const pairFile = plan.bars[bar][0].a.file;
  const barAt = offsetOf(text, '"bars":{', '"' + bar + '":[{');
  const fileAt = offsetOf(text.slice(0, barAt + 4096), '"' + bar + '":[{', '"file":"');
  const item = plan.base.find(b => !b.control && b.shape.length);
  const baseAt = offsetOf(text, '"base":[', '"filename":"' + item.filename);
  const factAt = offsetOf(text, '"nativeFacts":{"', JSON.stringify(pairFile) + ':[');
  const wireAt = offsetOf(text.slice(0, factAt + 65536), JSON.stringify(pairFile) + ':[', '"wireName":"');
  const wire = plan.nativeFacts[pairFile][0].wireName;
  return {
    plan, bar, before, allBars,
    bars: { section: 'bars.' + bar, at: before + 1, offset: fileAt, bytes: Q(pairFile.length), token: Q(pairFile.length) },
    base: { section: 'base', at: allBars, offset: baseAt - item.filename.length, bytes: Q(item.filename.length), token: Q(item.filename.length) },
    nativeFacts: { section: 'nativeFacts', at: before + 1, offset: wireAt, bytes: 'Q', token: 'Q' + wire.slice(1), refuse: pairFile },
    item,
  };
}
function stopInRun(inst, which, sink) {
  const c = dry(inst, 'stop-' + which), spec = changeSpecs(c), s = spec[which];
  sink(s.at >= 1, which + ': the change is made at product call ' + s.at);
  const r = runCohort(inst, c, { LX54E_FLIP_AT: String(s.at), LX54E_FLIP_FILE: c.plan, LX54E_FLIP_OFFSET: String(s.offset), LX54E_FLIP_BYTES: s.bytes,
    ...(s.refuse ? { LX54E_REFUSE: s.refuse } : {}) });
  const reason = 'the private plan changed between reads (stage run, section ' + s.section + ')';
  const tainted = r.argv.filter((line, i) => i >= s.at && line.includes(s.token)).length;
  console.log('  ' + which + ' run: exit ' + r.status + ', ' + r.calls + ' product calls, change at call ' + s.at + ', calls with a changed value ' + tainted +
    ', stderr ' + JSON.stringify(r.stderr.trim().split('\n').pop()));
  sink(r.status !== 0 && r.stderr.includes(reason), which + ': the run stops with "' + reason + '"');
  sink(tainted === 0, which + ': 0 product calls took a value from the changed range (' + tainted + ')');
  const result = fs.existsSync(path.join(c.dir, 'campaign-result.json')) ? json(path.join(c.dir, 'campaign-result.json')) : {};
  sink(result.state === 'operational-stop', which + ': the stop writes the operational-stop result');
  sink(!fs.existsSync(path.join(c.dir, 'private-findings.json')) && !fs.existsSync(path.join(c.dir, '.findings')), which + ': no findings file and no spool are left');
}
function cleanChain(inst, name, withCarry) {
  const prior = dry(inst, name + '-prior');
  const done = runCohort(inst, prior);
  assert.equal(done.status, 0, done.stderr);
  const rg = regradeCohort(inst, prior);
  assert.equal(rg.result.status, 0, rg.result.stderr);
  return { prior, regrade: rg.dir, next: withCarry ? dry(inst, name + '-next') : null };
}
function stopInRegrade(inst, sink) {
  const prior = dry(inst, 'stop-regrade-prior');
  assert.equal(runCohort(inst, prior).status, 0);
  const spec = changeSpecs(prior), s = spec.base;
  const original = fs.readFileSync(prior.plan);
  const rg = regradeCohort(inst, prior, { LX54E_FLIP_AT: String(s.at), LX54E_FLIP_FILE: prior.plan, LX54E_FLIP_OFFSET: String(s.offset), LX54E_FLIP_BYTES: s.bytes });
  const reason = 'the private plan changed between reads (stage regrade, section base)';
  const tainted = rg.result.argv.filter((line, i) => i >= s.at && line.includes(s.token)).length;
  console.log('  base regrade: exit ' + rg.result.status + ', ' + rg.result.calls + ' product calls, calls with a changed value ' + tainted + ', stderr ' +
    JSON.stringify(rg.result.stderr.trim().split('\n').pop()));
  sink(rg.result.status !== 0 && rg.result.stderr.includes(reason), 'base in a regrade: the regrade stops with "' + reason + '"');
  sink(tainted === 0, 'base in a regrade: 0 product calls took a value from the changed range (' + tainted + ')');
  sink(!fs.readdirSync(rg.dir).some(f => f.startsWith('.capture-')), 'base in a regrade: the capture spools are removed');
  fs.writeFileSync(prior.plan, original);
}
function stopInCarry(inst, sink) {
  const chain = cleanChain(inst, 'carry-base', true);
  const offset = offsetOf(latin(fs.readFileSync(chain.prior.plan)), '"base":[', '"wireName":"');
  const r = runCohort(inst, chain.next, { LX54E_CHANGE_FILE: chain.prior.plan, LX54E_CHANGE_OFFSET: String(offset), LX54E_CHANGE_BYTES: 'Q' },
    ['--require', path.join(here, 'change-preload.cjs')], ['--carry', path.join(chain.regrade, 'identity-check.json')]);
  const reason = 'the private plan changed between reads (stage carry, section prior base)';
  console.log('  prior base carry: exit ' + r.status + ', ' + r.calls + ' product calls, stderr ' + JSON.stringify(r.stderr.trim().split('\n')));
  sink(/change-preload: changed 1 bytes/.test(r.stderr), 'prior base in a carry: the preload changed the prior plan after its first read');
  sink(r.status !== 0 && r.stderr.includes(reason), 'prior base in a carry: the run stops with "' + reason + '"');
  sink(r.calls === 0 && !started(chain.next), 'prior base in a carry: 0 product calls and no campaign-started');
}
function captureInCarry(inst, sink) {
  const chain = cleanChain(inst, 'carry-capture', true);
  const capture = path.join(chain.prior.dir, 'campaign-output-inprocess.jsonl');
  const offset = latin(fs.readFileSync(capture)).indexOf('typescript') + 9;
  const r = runCohort(inst, chain.next, { LX54E_CHANGE_FILE: capture, LX54E_CHANGE_OFFSET: String(offset), LX54E_CHANGE_BYTES: 'Q', LX54E_STOP_AT: '1' },
    ['--require', path.join(here, 'change-preload.cjs')], ['--carry', path.join(chain.regrade, 'identity-check.json')]);
  console.log('  capture carry: exit ' + r.status + ', ' + r.calls + ' product calls, stderr ' + JSON.stringify(r.stderr.trim().split('\n')));
  sink(/change-preload: changed 1 bytes/.test(r.stderr), 'capture in a carry: the preload changed the prior capture after its first read');
  sink(!/does not recompute/.test(r.stderr) && started(chain.next), 'capture in a carry: the proof is computed from the bytes it hashed (campaign-started written)');
  sink(r.argv.filter(line => line.includes('typescripQ')).length === 0, 'capture in a carry: 0 product calls took a value from the changed range');
}
function captureInRegrade(inst, sink) {
  const prior = dry(inst, 'regrade-capture-prior');
  assert.equal(runCohort(inst, prior).status, 0);
  const capture = path.join(prior.dir, 'campaign-output-inprocess.jsonl'), originalSha = sha(fs.readFileSync(capture));
  const offset = latin(fs.readFileSync(capture)).indexOf('typescript') + 9;
  const rg = regradeCohort(inst, prior, { LX54E_CHANGE_FILE: capture, LX54E_CHANGE_OFFSET: String(offset), LX54E_CHANGE_BYTES: 'Q' },
    ['--require', path.join(here, 'change-preload.cjs')]);
  const proof = fs.existsSync(path.join(rg.dir, 'identity-check.json')) ? json(path.join(rg.dir, 'identity-check.json')) : {};
  console.log('  capture regrade: exit ' + rg.result.status + ', identity ' + proof.identityProven + ', prior capture digest bound ' +
    (proof.prior?.inProcess === originalSha ? 'the bytes read' : 'other bytes') + ', stderr ' + JSON.stringify(rg.result.stderr.trim().split('\n')));
  sink(/change-preload: changed 1 bytes/.test(rg.result.stderr), 'capture in a regrade: the preload changed the prior capture after its first read');
  sink(rg.result.status === 0 && proof.identityProven === true && proof.prior?.inProcess === originalSha,
    'capture in a regrade: the identity check binds the digest of the bytes its identity read');
  sink(rg.result.argv.filter(line => line.includes('typescripQ')).length === 0, 'capture in a regrade: 0 product calls took a value from the changed range');
}

// ================= Run =================
console.log('== a1: parse parity on the same bytes');
const a1Dir = fresh('a1');
fs.mkdirSync(a1Dir);
const fixture = dry(here, 'fixture');
const a1Files = [['fixture', fixture.plan], ['empty', path.join(a1Dir, 'empty.json')], ['adversarial', path.join(a1Dir, 'adversarial.json')],
  ['adversarial-broken', path.join(a1Dir, 'broken.json')]];
fs.writeFileSync(a1Files[1][1], emptyPlan);
fs.writeFileSync(a1Files[2][1], adversarial(false));
fs.writeFileSync(a1Files[3][1], adversarial(true));
for (const [, file] of a1Files) JSON.parse(fs.readFileSync(file));
const readerMod = require('./plan-reader.cjs'), gradeMod = require('./grade.cjs');
a1(readerMod, a1Files, check);
linesAndIdentity(gradeMod, readerMod, check);
const mutantReader = (name, from, to) => { const dir = mutant(name, [['plan-reader.cjs', from, to]]); return require(path.join(dir, 'plan-reader.cjs')); };
mustFail('a1 on mutant m1 (a backslash that does not escape)', sink => a1(mutantReader('m1',
  'if (inString) {\n          if (escaped) escaped = false;\n          else if (c === BACKSLASH) escaped = true;',
  'if (inString) {\n          if (escaped) escaped = false;\n          else if (false) escaped = true;'), a1Files, sink));
mustFail('a1 on mutant m2 (a decode per chunk)', sink => a1(mutantReader('m2',
  'const bytes = parts.length === 1 ? parts[0] : Buffer.concat(parts);',
  "const bytes = Buffer.from(parts.map(part => part.toString('utf8')).join(''));"), a1Files, sink));
mustFail('a1 on mutant m3 (the last element before a bracket dropped)', sink => a1(mutantReader('m3',
  '    handle(el, index, key);\n', '    if (el.term === COMMA) handle(el, index, key);\n'), a1Files, sink));
mustFail('a1 on mutant m4 (the frozen digest over raw bytes)', sink => a1(mutantReader('m4',
  "this.frozenHash.update((this.count ? ',' : '') + JSON.stringify(value));",
  "this.frozenHash.update(Buffer.concat([Buffer.from(this.count ? ',' : ''), el.bytes]));"), a1Files, sink));

console.log('== R5: strictness at the frame, per commit on its own sealed fixture');
const pristine = { repair: fixture, earlier: dry(earlier, 'fixture') };
const fixtureText = latin(fs.readFileSync(fixture.plan));
assert.equal(fixtureText, JSON.stringify(JSON.parse(fixtureText)) + '\n', 'the fixture plan is JSON.stringify of its value plus LF');
{
  const mine = fs.readFileSync(fixture.plan), theirs = fs.readFileSync(pristine.earlier.plan);
  const replaceBaseKeys = value => {
    if (Array.isArray(value)) return value.map(replaceBaseKeys);
    if (!value || typeof value !== 'object') return value;
    const result = {};
    for (const [key, child] of Object.entries(value)) {
      if (key === 'base' && Object.hasOwn(value, 'a') && Object.hasOwn(value, 'b')) continue;
      result[key] = replaceBaseKeys(child);
    }
    return result;
  };
  const current = JSON.parse(latin(mine)), baseline = JSON.parse(latin(theirs));
  const eligible = new Set(current.base.filter(row => !row.control && !Object.hasOwn(row, 'skip') && !Object.hasOwn(row, 'reason')).map(row => row.filename));
  const pairs = Object.values(current.bars).flat();
  const originsValid = pairs.length > 0 && pairs.every(pair => Object.hasOwn(pair, 'base') &&
    (pair.role === 'owner-context' ? pair.base === null : typeof pair.base === 'string' && eligible.has(pair.base)));
  current.instrument = baseline.instrument;
  check(originsValid && JSON.stringify(replaceBaseKeys(current)) === JSON.stringify(replaceBaseKeys(baseline)) &&
    fixture.receipt.instrument !== pristine.earlier.receipt.instrument,
    'writer bytes: after removing only the ruled pair base keys and swapping instrument, the plan matches the earlier fixture (' + sha(theirs).slice(0, 8) + ', ' + theirs.length + ' B)');
}
const strictLeg = (inst, c, sink) => {
  for (const [name, edited] of strictCases(latin(fs.readFileSync(c.plan)))) {
    const copy = sealedCopy(c, 'strict', L(edited));
    const r = runCohort(inst, copy, { LX54E_STOP_AT: '1' });
    if (inst === earlier) sink(started(copy), 'earlier grader accepts: ' + name);
    else sink(r.status !== 0 && /does not match the sealed frame/.test(r.stderr) && !started(copy) && r.calls === 0,
      'repair refuses before campaign-started: ' + name + ' (' + r.stderr.trim().split('\n').pop().replace(/^TypeScript holdout: /, '') + ')');
  }
};
strictLeg(earlier, pristine.earlier, check);
strictLeg(here, pristine.repair, check);
mustFail('the strict cases with the earlier grader in the repair\'s place', sink => {
  for (const [name, edited] of strictCases(latin(fs.readFileSync(pristine.earlier.plan)))) {
    const copy = sealedCopy(pristine.earlier, 'strict-swap', L(edited));
    const r = runCohort(earlier, copy, { LX54E_STOP_AT: '1' });
    sink(r.status !== 0 && /does not match the sealed frame/.test(r.stderr) && !started(copy), name);
  }
});
for (const [label, inst] of [['earlier', earlier], ['repair', here]]) {
  const cases = deeperCases(latin(fs.readFileSync(pristine[label].plan)));
  const runCases = () => {
    for (const [name, edited] of cases) {
      const copy = sealedCopy(pristine[label], 'deeper', L(edited));
      runCohort(inst, copy, { LX54E_STOP_AT: '1' });
      check(started(copy), label + ' accepts the no-deeper case: ' + name);
    }
  };
  if (label === 'repair') runT188Control('readerControls.deeperCases', runCases);
  else runCases();
}

console.log('== R2 f: bytes are checked before use');
const noCheck = mutant('nocheck', [
  ['plan-reader.cjs', '    if (sha(bytes) !== grain.sha256) throw new PlanChanged(this.stage, section.label);\n', '\n'],
  ['plan-reader.cjs', '    if (sha(bytes) !== entry.sha256) throw new PlanChanged(this.stage, label);\n', '\n'],
]);
for (const which of ['bars', 'base', 'nativeFacts']) {
  runT188Control('stopInRun.' + which, () => stopInRun(here, which, check));
  mustFail(which + ' on the earlier grader', sink => stopInRun(earlier, which, sink));
  mustFail(which + ' on the mutant without the check', sink => stopInRun(noCheck, which, sink));
}
runT188Control('stopInRegrade', () => stopInRegrade(here, check));
mustFail('base in a regrade on the earlier grader', sink => stopInRegrade(earlier, sink));
mustFail('base in a regrade on the mutant without the check', sink => stopInRegrade(noCheck, sink));
runT188Control('stopInCarry', () => stopInCarry(here, check));
mustFail('prior base in a carry on the earlier grader', sink => stopInCarry(earlier, sink));
mustFail('prior base in a carry on the mutant without the check', sink => stopInCarry(noCheck, sink));
runT188Control('captureInCarry', () => captureInCarry(here, check));
mustFail('capture in a carry on the earlier grader', sink => captureInCarry(earlier, sink));
runT188Control('captureInRegrade', () => captureInRegrade(here, check));
mustFail('capture in a regrade on the earlier grader', sink => captureInRegrade(earlier, sink));

if (extra === 'c1') {
  console.log('== c1: a plan above the string limit, opening no subject');
  const limit = bufferConstants.MAX_STRING_LENGTH;
  console.log('  MAX_STRING_LENGTH ' + limit);
  check(limit === 536870888, 'the pinned runtime\'s string limit is 536,870,888 characters');
  for (const [label, inst] of [['earlier', earlier], ['repair', here]]) {
    const c = pristine[label], text = latin(fs.readFileSync(c.plan)), plan = JSON.parse(text);
    const bar = ['b3', 'b2', 'b5', 'b6'].find(k => plan.bars[k].length), pairText = JSON.stringify(plan.bars[bar][0]);
    const barText = '"' + bar + '":' + JSON.stringify(plan.bars[bar]), cut = text.indexOf(barText) + barText.length - 1;
    const dir = fresh('c1-' + label);
    fs.cpSync(c.dir, dir, { recursive: true });
    const file = path.join(dir, 'private-plan.json'), fd = fs.openSync(file, 'w', 0o600), hash = createHash('sha256');
    let size = 0;
    const put = b => { hash.update(b); for (let at = 0; at < b.length;) { const n = fs.writeSync(fd, b, at); if (!(n > 0)) throw Error('short write'); at += n; } size += b.length; };
    put(L(text.slice(0, cut)));
    const block = L((',' + pairText).repeat(Math.ceil(4 * 1024 * 1024 / (pairText.length + 1))));
    while (size + text.length - cut <= 600000000) put(block);
    put(L(text.slice(cut)));
    fs.closeSync(fd);
    const receipt = json(path.join(dir, 'preflight.json'));
    receipt.plan = hash.digest('hex');
    fs.writeFileSync(path.join(dir, 'preflight.json'), JSON.stringify(receipt, null, 2) + '\n');
    const big = cohort(dir);
    const r = runCohort(inst, big, { LX54E_STOP_AT: '1' });
    console.log('  ' + label + ': plan ' + size + ' B (' + (size / limit).toFixed(3) + ' x the limit), exit ' + r.status + ', ' + r.calls + ' product calls, stderr ' +
      JSON.stringify(r.stderr.trim().split('\n').pop()));
    check(size > limit, label + ': the plan is above the string limit');
    if (label === 'earlier') check(r.status !== 0 && /Cannot create a string longer than 0x1fffffe8 characters/.test(r.stderr) && !started(big) && r.calls === 0,
      'earlier: run stops on the string limit before campaign-started');
    else check(started(big) && r.calls === 1 && /the sole reader campaign stopped/.test(r.stderr), 'repair: every plan check passes, campaign-started is written and the stop comes at the first product call');
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

if (t188Capture) {
  const expected = Object.entries(t188StageOrder).flatMap(([control, stages]) => stages.map(stage => control + '/' + stage));
  const actual = t188Records.map(record => record.control + '/' + record.stage);
  if (actual.length !== expected.length || actual.some((key, index) => key !== expected[index])) {
    throw Error('T188 inventory mismatch: expected ' + expected.join(',') + ' got ' + actual.join(','));
  }
  fs.writeFileSync(path.join(t188Capture, 'inventory.json'), JSON.stringify({ records: t188Records }, null, 2) + '\n');
}

if (failures.length) { console.log(failures.length + ' reader control line(s) failed'); process.exitCode = 1; }
else console.log('Plan reader: parse parity, frame strictness, writer bytes and checked re-reads hold; every able-to-fail leg failed.');
