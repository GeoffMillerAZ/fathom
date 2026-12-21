'use strict';

// T227 supplemental authored-fixture controls. No campaign, cohort, private file, or reader process is opened.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');

const [instrumentArg, readerCommitArg, scratchArg] = process.argv.slice(2);
const PINNED_READER_COMMIT = '26521f2cda23fc5a679f84b5d7c2329438829c47';
const EXPECTED_INSTRUMENT = '6b538e7d55fd2f3b10308e9ad235f620b85a5cdf45cf4f42099b2a3bb5f26c1d';
if (!instrumentArg || readerCommitArg !== PINNED_READER_COMMIT || !scratchArg) {
  throw Error('usage: T227-stage6-controls <pinned-instrument-dir> <pinned-reader-commit> <authored-fixture-scratch>');
}
const instrument = path.resolve(instrumentArg);
const scratch = path.resolve(scratchArg);
const runtime = path.resolve(process.env.FATHOM_LX54E_RUNTIME || '');
if (!path.isAbsolute(process.env.FATHOM_LX54E_RUNTIME || '') || !fs.statSync(path.join(runtime, 'bin/grammar-scan')).isFile()) {
  throw Error('pinned FATHOM_LX54E_RUNTIME with grammar-scan is required');
}
fs.mkdirSync(scratch, { recursive: true });

const { gradeNode, comparePairs, identityProven } = require(path.join(instrument, 'grade.cjs'));
const native = require(path.join(instrument, 'native.cjs'));
const { record } = require(path.join(instrument, 'pairs.cjs'));
const { minima, shapes } = require(path.join(instrument, 'protocol.cjs'));
const instrumentFiles = ['holdout.cjs', 'selection.cjs', 'native.cjs', 'pairs.cjs', 'mutations.cjs', 'grade.cjs', 'protocol.cjs', 'skip.cjs'];
if (fs.existsSync(path.join(instrument, 'plan-reader.cjs'))) instrumentFiles.push('plan-reader.cjs');
const digest = createHash('sha256').update(Buffer.concat(instrumentFiles.map(file => fs.readFileSync(path.join(instrument, file))))).digest('hex');
assert.equal(digest, EXPECTED_INSTRUMENT, 'the pinned nine-file instrument digest is unchanged');

const fp = byte => 'v1:sha256:' + byte.repeat(64);
function product(expected, line = 1) {
  return { node: expected.span, name: expected.wireName, kind: expected.kinds[0], line,
    body_fingerprint: fp('a'), signature_fingerprint: fp('b'), context: fp('c') };
}
function row(symbols) { return { result: { dialect: 'typescript', symbols } }; }
function freshStat() { return { issues: {}, shapes: {}, offered: 0, graded: 0, bodyless: 0 }; }
function gradeOne(expected, symbols) {
  const stat = freshStat(), privateLog = [];
  gradeNode(expected, row(symbols), row(symbols), stat, privateLog);
  return { stat, privateLog };
}
function nativeFunction(file, text = 'export function probe() { return 1; }') {
  const parsed = native.parse(file, Buffer.from(text));
  assert.ok(parsed.sf, file + ': pinned native parser accepts authored fixture');
  const entries = native.list(parsed.sf).filter(entry => entry.name === 'probe' && entry.shape === 'function' && !entry.reason);
  assert.equal(entries.length, 1, file + ': native list has one eligible function');
  return { sf: parsed.sf, expected: record(entries[0], parsed.sf, file) };
}

// G1: a clean eligible file passes; the same clean product output cannot excuse an unlisted whole-file reason.
const g1Fixture = nativeFunction('source-0-0.ts');
const g1Expected = { filename: g1Fixture.expected.file, shape: [g1Fixture.expected] };
const g1Product = [product(g1Fixture.expected)];
const g1Clean = gradeOne(g1Expected, g1Product);
assert.deepEqual(g1Clean.stat.issues, {}, 'G1 clean twin has no issues');
assert.equal(g1Clean.stat.graded, 1, 'G1 clean twin grades the authored function');
const g1Leg = gradeOne({ ...g1Expected, reason: 'authored-disallowed-reason', grammatical: true }, g1Product);
assert.deepEqual(g1Leg.stat.issues, { 'unlisted-whole-file-withhold': 1 }, 'G1 unlisted reason raises the named issue');
assert.deepEqual(g1Leg.stat.unlistedWholeFileWithholds, { 'authored-disallowed-reason': 1 }, 'G1 records the exact rejected reason');
console.log('G1: clean=PASS; unlisted whole-file reason=FAIL (unlisted-whole-file-withhold)');

function pairFixture(bar, count) {
  const products = new Map(), pairs = [];
  let index = 0;
  function add(shape, bodyless, count = 1) {
    for (let n = 0; n < count; n++) {
    const id = index++;
    const a = { file: `source-0-${id * 2}.ts`, span: { start_byte: 0, end_byte: 1 }, shape, bodyless,
      wireName: shape === 'method' ? 'Owner.probe' : 'probe', kinds: native.kindSets[shape] };
    const b = { file: `source-0-${id * 2 + 1}.ts`, span: { start_byte: 2, end_byte: 3 }, shape, bodyless,
      wireName: shape === 'method' ? 'Owner.probe' : 'probe', kinds: native.kindSets[shape] };
    const expectedValue = bodyless ? 'absent' : 'equal';
    pairs.push({ a, b, expect: { body: expectedValue, signature: 'equal', context: 'equal' }, changedSpan: false });
    for (const side of [a, b]) {
      const sym = { node: side.span, name: side.wireName, kind: side.kinds[0],
        signature_fingerprint: fp('b'), context: fp('c') };
      if (!bodyless) sym.body_fingerprint = fp('a');
      const spanKey = `${side.span.start_byte}:${side.span.end_byte}`;
      const grouped = { error: undefined, spans: new Map([[spanKey, [sym]]]) };
      products.set(side.file, { inProcess: grouped, worker: structuredClone(grouped), transportMismatch: false, resource: false });
    }
    }
  }
  return { add, pairs, products, bar };
}
function pooledBodylessResult(bar, pooledCount) {
  const target = minima[bar];
  const fixture = pairFixture(bar, target);
  const functionBodyless = 15;
  const methodBodyless = pooledCount - functionBodyless;
  fixture.add('function', true, functionBodyless);
  fixture.add('method', true, methodBodyless);
  fixture.add('function', false, 30 - functionBodyless);
  fixture.add('method', false, 30 - methodBodyless);
  for (let i = 0; i < target - 60; i++) fixture.add('class', false);
  assert.equal(fixture.pairs.length, target, `${bar}: full authored population meets its pooled floor`);
  const stat = comparePairs(fixture.pairs, fixture.products, bar, { minima, cappedShapes: {} });
  return stat;
}
for (const bar of ['b3', 'b5', 'b6']) {
  const clean = pooledBodylessResult(bar, 30);
  const leg = pooledBodylessResult(bar, 29);
  assert.equal(clean.bodylessGroup.graded, 30, `${bar}: clean bodyless group contains 30 function+method pairs`);
  assert.equal(clean.perShape.function.state, 'PASS', `${bar}: clean function twin passes at 30 pooled bodyless pairs`);
  assert.equal(clean.perShape.method.state, 'PASS', `${bar}: clean method twin passes at 30 pooled bodyless pairs`);
  assert.equal(leg.bodylessGroup.graded, 29, `${bar}: leg bodyless group contains 29 function+method pairs`);
  assert.equal(leg.perShape.function.state, 'INCONCLUSIVE', `${bar}: function leg is capped at 29 pooled bodyless pairs`);
  assert.equal(leg.perShape.method.state, 'INCONCLUSIVE', `${bar}: method leg is capped at 29 pooled bodyless pairs`);
}
console.log('G2: B3/B5/B6 each clean=PASS at 30 pooled function+method bodyless pairs; leg=INCONCLUSIVE at 29');

function shapeCap(capped) {
  const bar = 'b3', fixture = pairFixture(bar, minima[bar]);
  fixture.add('function', true, 30);
  fixture.add('function', false, minima[bar] - 30);
  const stat = comparePairs(fixture.pairs, fixture.products, bar,
    { minima, cappedShapes: { b3: capped ? ['function'] : [] } });
  return stat;
}
const g3Clean = shapeCap(false), g3Leg = shapeCap(true);
assert.equal(g3Clean.perShape.function.graded, 300, 'G3 clean twin grades 300 function pairs');
assert.equal(g3Clean.perShape.function.state, 'PASS', 'G3 uncapped clean twin passes');
assert.equal(g3Leg.perShape.function.graded, 300, 'G3 capped leg still grades 300 function pairs');
assert.equal(g3Leg.perShape.function.state, 'INCONCLUSIVE', 'G3 preflight-capped shape stays inconclusive');
console.log('G3: uncapped clean=PASS; preflight-capped leg=INCONCLUSIVE (300 graded)');

// G4: identity projection tolerates repaired fingerprints but retains line identity; one digit mutation breaks proof.
const g4Fixture = nativeFunction('source-0-0.ts');
const g4Base = [{ filename: g4Fixture.expected.file, shape: [g4Fixture.expected] }];
const output = line => ({ schema_version: 1, files: [{ path: g4Fixture.expected.file,
  result: { dialect: 'typescript', symbols: [product(g4Fixture.expected, line)] } }] });
const before = output(1), cleanAfter = output(1), changedAfter = output(2);
const beforeBytes = Buffer.from(JSON.stringify(cleanAfter));
const changedBytes = Buffer.from(JSON.stringify(changedAfter));
assert.equal(beforeBytes.length, changedBytes.length, 'G4 one-byte mutation preserves output length');
assert.equal([...beforeBytes].filter((byte, index) => byte !== changedBytes[index]).length, 1, 'G4 mutation changes exactly one output byte');
const g4Clean = identityProven(before, structuredClone(before), cleanAfter, structuredClone(cleanAfter), g4Base, []);
const g4Leg = identityProven(before, structuredClone(before), changedAfter, structuredClone(changedAfter), g4Base, []);
assert.equal(g4Clean, true, 'G4 byte-identical carried shape has proven identity');
assert.equal(g4Leg, false, 'G4 one-byte line change breaks identity proof');
console.log('G4: byte-identical carried shape=identity proven; one-byte output change=identity not proven');

console.log(`T227 authored-fixture controls passed: four legs with clean twins; instrument ${digest}; reader ${readerCommitArg} identity bound, not invoked.`);
