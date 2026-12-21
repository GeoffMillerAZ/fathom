'use strict';

// Authored-output controls for T225. No holdout input, private capture, or reader output is opened.
const assert = require('node:assert/strict');
const { spawnSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');

const [instrumentArg, readerCommitArg, scratchArg] = process.argv.slice(2);
if (!instrumentArg || readerCommitArg !== '26521f2cda23fc5a679f84b5d7c2329438829c47' || !scratchArg) {
  throw Error('usage: T225-stage5-controls <pinned-instrument-dir> <pinned-reader-commit> <authored-fixture-scratch>');
}
const instrument = path.resolve(instrumentArg);
const scratch = path.resolve(scratchArg);
const { gradeNode, applyCampaignResourceGuard } = require(path.join(instrument, 'grade.cjs'));
const { shapes, cellVerdict } = require(path.join(instrument, 'protocol.cjs'));
const native = require(path.join(instrument, 'native.cjs'));
const { record } = require(path.join(instrument, 'pairs.cjs'));
const runtime = path.resolve(process.env.FATHOM_LX54E_RUNTIME || '');
if (!runtime || !fs.statSync(path.join(runtime, 'bin/grammar-scan')).isFile()) throw Error('pinned grammar scanner is missing');
fs.mkdirSync(scratch, { recursive: true });

const fp = c => 'v1:sha256:' + c.repeat(64);
const product = (entry, overrides = {}) => ({
  node: entry.span, name: entry.wireName, kind: entry.kinds[0], body_fingerprint: fp('a'),
  signature_fingerprint: fp('b'), context: fp('c'), ...overrides,
});
function grade(expected, symbols) {
  const stat = { issues: {}, separatorFiles: {}, separatorControls: {}, offered: 0, graded: 0,
    bodyless: 0, shapes: {}, shapeStats: {} };
  const privateLog = [];
  const out = { result: { dialect: 'typescript', symbols } };
  gradeNode(expected, out, structuredClone(out), stat, privateLog);
  return { stat, privateLog };
}
function cleanThenMutation(label, expected, cleanSymbols, mutatedSymbols, issue) {
  const clean = grade(expected, cleanSymbols);
  assert.deepEqual(clean.stat.issues, {}, label + ': clean twin has no grader issue');
  assert.equal(clean.stat.graded, expected.shape.length, label + ': clean twin grades every native eligible node');
  const mutated = grade(expected, mutatedSymbols);
  assert.equal(mutated.stat.issues[issue], 1, label + ': mutation fails through gradeNode');
  return { clean: 'PASS (graded, no issues)', mutated: 'FAIL (' + issue + ')' };
}
function nativeFixture(file, text, wantedName) {
  const parsed = native.parse(file, Buffer.from(text));
  assert.ok(parsed.sf, file + ': pinned native parser accepts authored source');
  const entries = native.list(parsed.sf);
  const matching = entries.filter(entry => entry.name === wantedName && entry.shape === 'function');
  assert.equal(matching.length, 1, file + ': native list has one target function');
  const entry = matching[0];
  assert.equal(entry.reason, undefined, file + ': target function is eligible');
  return { parsed, entry, expected: record(entry, parsed.sf, file) };
}

const reports = [];
const plain = nativeFixture('t225-move.ts', 'export function probe() { return 1; }', 'probe');
const plainExpected = { filename: plain.expected.file, shape: [plain.expected] };
const plainProduct = product(plain.expected);
reports.push(['one-byte node move', cleanThenMutation('move', plainExpected, [plainProduct],
  [product(plain.expected, { node: { start_byte: plain.expected.span.start_byte + 1,
    end_byte: plain.expected.span.end_byte + 1 } })], 'missing-span')]);

reports.push(['node deletion', cleanThenMutation('delete', plainExpected, [plainProduct], [], 'missing-span')]);

const addBase = { filename: 't225-add.ts', shape: [] };
const added = { node: { start_byte: 7, end_byte: 12 }, name: 'extra', kind: 'JSFunc',
  body_fingerprint: fp('a'), signature_fingerprint: fp('b'), context: fp('c') };
reports.push(['grader-path addition', cleanThenMutation('add', addBase, [], [added], 'unexpected-fingerprint')]);

reports.push(['duplicate product span', cleanThenMutation('duplicate', plainExpected, [plainProduct],
  [plainProduct, structuredClone(plainProduct)], 'duplicate-span')]);

const unicodeText = '// é\nexport function probe() { return 1; }';
const unicode = nativeFixture('t225-unicode.ts', unicodeText, 'probe');
const unicodeCodeUnitStart = unicode.entry.start;
assert.equal(unicodeCodeUnitStart, unicodeText.indexOf('export function'), 'native node begins at declaration');
assert.equal(unicode.expected.span.start_byte, Buffer.byteLength(unicodeText.slice(0, unicodeCodeUnitStart)),
  'pairs.record supplies the expected UTF-8 byte offset');
assert.equal(unicode.expected.span.start_byte, unicodeCodeUnitStart + 1,
  'the preceding é makes code-unit and UTF-8 byte offsets differ by one');
reports.push(['non-ASCII offset conversion', cleanThenMutation('unicode',
  { filename: unicode.expected.file, shape: [unicode.expected] }, [product(unicode.expected)],
  [product(unicode.expected, { node: { start_byte: unicode.entry.start, end_byte: unicode.entry.end } })], 'missing-span')]);

const bomBytes = Buffer.from('\uFEFFexport function probe() { return 1; }');
const bomDir = fs.mkdtempSync(path.join(scratch, 't225-bom-'));
let bomResult;
try {
  const bomPath = path.join(bomDir, 't225-bom.ts');
  fs.writeFileSync(bomPath, bomBytes, { flag: 'wx' });
  const scan = spawnSync(path.join(runtime, 'bin/grammar-scan'), [], {
    input: bomPath + '\n', encoding: 'utf8', timeout: 10000,
  });
  assert.equal(scan.error, undefined, 'pinned grammar scan completed');
  assert.equal(scan.status, 0, 'pinned grammar scan exited cleanly');
  const fields = scan.stdout.trimEnd().split('\t');
  assert.equal(fields[0], '0', 'grammar receipt belongs to the authored BOM fixture');
  assert.equal(fields[1], '0', 'pinned probe accepts authored BOM fixture');
  const bom = nativeFixture('t225-bom.ts', bomBytes, 'probe');
  assert.equal(bom.expected.span.start_byte, 3, 'pairs.record retains all three BOM bytes');
  bomResult = cleanThenMutation('bom', { filename: bom.expected.file, shape: [bom.expected] },
    [product(bom.expected)], [product(bom.expected, { node: { start_byte: bom.expected.span.start_byte - 3,
      end_byte: bom.expected.span.end_byte - 3 } })], 'missing-span');
} finally {
  fs.rmSync(bomDir, { recursive: true, force: true });
}
reports.push(['BOM three-byte offset', bomResult]);

const ambientText = 'declare const ambientProbe: string;\n';
const ambientParsed = native.parse('t225-ambient.ts', Buffer.from(ambientText));
assert.ok(ambientParsed.sf, 'pinned native parser accepts ambient fixture');
const ambientEntries = native.list(ambientParsed.sf).filter(entry => entry.name === 'ambientProbe');
assert.equal(ambientEntries.length, 1, 'pinned native list finds the ambient variable');
const ambientEntry = ambientEntries[0];
assert.equal(ambientEntry.shape, 'variable', 'native ambient declaration has variable shape');
assert.equal(ambientEntry.reason, 'no-initializer', 'pinned native list excludes the declaration without an initializer');
assert.equal(native.isAmbient(ambientEntry.node, ambientParsed.sf), true, 'native ambient predicate agrees');
const ambientRecord = record(ambientEntry, ambientParsed.sf, 't225-ambient.ts');
const ambientBase = { filename: ambientRecord.file, shape: [] };
reports.push(['ambient variable fingerprint', cleanThenMutation('ambient', ambientBase, [],
  [product(ambientRecord)], 'unexpected-fingerprint')]);

function guardBars(refused) {
  const perShape = () => Object.fromEntries(shapes.map(name => [name, { state: 'PASS' }]));
  return Object.fromEntries(['b2', 'b3', 'b5', 'b6', 'b8'].map(name => [name,
    { files: 101, resourceFiles: name === 'b8' ? Object.fromEntries(refused.map(file => [file, 1])) : {},
      state: 'pass', perShape: perShape() }]));
}
const plan = { base: Array.from({ length: 101 }, (_, i) => ({ filename: `source-0-${i}.ts` })), bars: {} };
function cellFor(refused) {
  const bars = guardBars(refused);
  const guard = applyCampaignResourceGuard(bars, plan);
  const states = Object.fromEntries(shapes.map(name => [name, bars.b8.perShape[name].state]));
  return { guard, cell: cellVerdict(states, {}, false, guard.baseFileTripped) };
}
const guardClean = cellFor(['source-0-0.ts']);
assert.equal(guardClean.guard.baseFileTripped, false, 'one of 101 files is strictly below the 1% guard');
assert.equal(guardClean.cell, 'PASS', 'clean guard twin keeps campaign cell PASS');
const guardMutant = cellFor(['source-0-0.ts', 'source-0-1.ts']);
assert.equal(guardMutant.guard.baseFileTripped, true, 'two of 101 files exceed the 1% guard');
assert.equal(guardMutant.cell, 'INCONCLUSIVE', 'guard mutation caps campaign cell');
reports.push(['cohort over 1% cell cap', { clean: 'PASS (cell PASS, guard clear)', mutated: 'INCONCLUSIVE (cell capped)' }]);

for (const [label, result] of reports) console.log(`${label}: clean=${result.clean}; mutated=${result.mutated}`);
console.log('T225 authored-fixture controls passed: eight legs, eight clean twins; instrument 4b4c80f8c; reader 26521f2c identity bound, not invoked.');
