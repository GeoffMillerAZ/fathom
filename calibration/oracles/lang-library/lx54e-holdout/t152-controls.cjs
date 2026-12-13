'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { createHash } = require('node:crypto');
const { execFileSync } = require('node:child_process');
const { validateDryPairBase } = require('./holdout.cjs');
const { validatePairBases, validateRunSeal, CampaignEvidence, probeBase, syntaxCount, baseEvidence } = require('./grade.cjs');
const { minima, shapes } = require('./protocol.cjs');
const { readPlan, writeFrame } = require('./plan-reader.cjs');

const root = fs.mkdtempSync(path.join(os.tmpdir(), 'lx54e-t152-'));
const fresh = name => { const dir = path.join(root, name); fs.mkdirSync(dir); return dir; };
const baseRows = [
  { filename: 'source-0-0.ts', shape: [{ span: { start_byte: 1, end_byte: 3 }, shape: 'function', name: 'f', wireName: 'f' }] },
  { filename: 'source-1-0.ts', shape: [] },
  { filename: 'variant-0.ts', shape: [], control: true },
  { filename: 'variant-1.ts', shape: [], skip: 'generated' },
  { filename: 'variant-2.ts', shape: [], reason: 'native-parse-refusal' },
];
const pair = (a, b, base, role) => ({ a: { file: a }, b: { file: b }, base, ...(role ? { role } : {}) });
const controls = [];
function check(id, fn) { fn(); controls.push(id); }
const digest = bytes => createHash('sha256').update(bytes).digest('hex');
function runFixture(name, { missingBase = false, skipPairRow = false, skipBaseRow = false, existingSidecar = false } = {}) {
  const dir = fresh(name), privateDir = path.join(dir, 'private'), source = path.join(dir, 'source'), bin = path.join(dir, 'bin');
  fs.mkdirSync(privateDir); fs.mkdirSync(source); fs.mkdirSync(bin);
  const files = {
    'source-0-0.ts': Buffer.from('export function base() { return 1; }\n'),
    'variant-0.ts': Buffer.from('export function left() { return 2; }\n'),
    'variant-1.ts': Buffer.from('export function right() { return 3; }\n'),
  };
  const inputDigests = {};
  for (const [name, bytes] of Object.entries(files)) {
    fs.writeFileSync(path.join(source, name), bytes);
    inputDigests[name] = digest(bytes);
  }
  const manifest = path.join(dir, 'manifest.json'); fs.writeFileSync(manifest, '{}\n');
  const manifestDigest = digest(fs.readFileSync(manifest));
  const commit = 'a'.repeat(40), reader = path.join(bin, 'reader'), go = path.join(bin, 'go');
  fs.writeFileSync(reader, `#!/usr/bin/env node\nconst fs=require('node:fs');const a=process.argv.slice(2);const i=a.indexOf('-root');const files=a.slice(i+2);if(process.env.T152_CALLS)fs.appendFileSync(process.env.T152_CALLS,'call\\n');process.stdout.write(JSON.stringify({schema_version:1,files:files.map(path=>({path,result:{dialect:'typescript',symbols:[]}}))})+'\\n');\n`, { mode: 0o755 });
  fs.writeFileSync(go, `#!/bin/sh\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });
  const expected = { file: 'variant-0.ts', span: { start_byte: 1, end_byte: 4, line: 1, col: 1, end_line: 1, end_col: 4 },
    shape: 'function', bodyless: false, wireName: 'f', kinds: ['JSFunc'] };
  const pair = { a: { ...expected, file: 'variant-0.ts' }, b: { ...expected, file: 'variant-1.ts' },
    ...(missingBase ? {} : { base: 'source-0-0.ts' }), expect: { body: 'different', signature: 'equal', context: 'equal' }, changedSpan: true };
  const base = [{ filename: 'source-0-0.ts', shape: [] }];
  const bars = { b2: [pair], b3: [], b5: [], b6: [] };
  const cappedShapes = { b2: [], b3: [], b5: [], b6: [], b8: [] };
  let planText = '';
  writeFrame(part => { planText += part; }, { version: 1, manifest: manifestDigest, runtime: 'runtime-digest', instrument: 'instrument-digest',
    subjects: [], inputDigests: Object.entries(inputDigests), nativeFacts: Object.keys(inputDigests).map(file => [file, []]), bars, base, cappedShapes });
  fs.writeFileSync(path.join(privateDir, 'private-plan.json'), planText);
  const plan = readPlan(path.join(privateDir, 'private-plan.json'), { stage: 'run' });
  const receipt = { version: 1, plan: plan.sha256, manifest: manifestDigest, runtime: 'runtime-digest', instrument: 'instrument-digest',
    minima, shapes, cappedShapes, wholeFileWithholds: {} };
  const args = { manifest, private: privateDir, seal: plan.sha256, reader, commit };
  if (existingSidecar) fs.writeFileSync(path.join(privateDir, 'campaign-evidence.sha256'), 'occupied\n');
  const calls = path.join(dir, 'reader.calls');
  const oldPath = process.env.PATH;
  process.env.PATH = bin + path.delimiter + oldPath;
  process.env.T152_CALLS = calls;
  const run = () => require('./grade.cjs').runCampaign(args, 'runtime-digest', 'instrument-digest', source, receipt, plan);
  try {
    if (skipPairRow) {
      const original = CampaignEvidence.prototype.pair; let count = 0;
      CampaignEvidence.prototype.pair = function (row) { if (++count === 2) return; return original.call(this, row); };
      try { assert.throws(run, /sole reader campaign stopped/); } finally { CampaignEvidence.prototype.pair = original; }
    } else if (skipBaseRow) {
      const original = CampaignEvidence.prototype.base;
      CampaignEvidence.prototype.base = function () {};
      try { assert.throws(run, /sole reader campaign stopped/); } finally { CampaignEvidence.prototype.base = original; }
    } else {
      if (existingSidecar) assert.throws(run, /campaign evidence target already exists/);
      else if (missingBase) assert.throws(run, /comparison pair is missing its base key/);
      else run();
    }
  } finally {
    process.env.PATH = oldPath;
    delete process.env.T152_CALLS;
    plan.close();
  }
  return { dir, privateDir, calls, files };
}

// C1: Dry rejects a missing base before the plan/receipt writers can run.
check('C1', () => assert.throws(() => validateDryPairBase(pair('variant-3.ts', 'variant-4.ts', undefined), baseRows), /base/));
// C2: Only owner-context has null; ordinary roles require an eligible frozen base.
check('C2', () => {
  assert.equal(validateDryPairBase(pair('owner-a.ts', 'owner-b.ts', null, 'owner-context'), baseRows), null);
  assert.throws(() => validateDryPairBase(pair('variant-3.ts', 'variant-4.ts', null), baseRows), /owner-context/);
  assert.throws(() => validateDryPairBase(pair('owner-a.ts', 'owner-b.ts', 'source-0-0.ts', 'owner-context'), baseRows), /owner-context/);
});
// C3: Missing sealed base is refused before any reader identity or campaign start.
check('C3', () => {
  const result = runFixture('c3', { missingBase: true });
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(result.calls), false, 'reader was not called before the base refusal');
});
// C4: Control, variant, skipped, refused and logical subject paths are not eligible origins.
check('C4', () => {
  for (const name of ['variant-0.ts', 'variant-1.ts', 'variant-2.ts', 'subject/src/a.ts']) {
    assert.throws(() => validateDryPairBase(pair('variant-3.ts', 'variant-4.ts', name), baseRows), /base/);
  }
});
// C5: Instrument identity is a prerequisite to the four origin refusals (covered by runCampaign controls).
check('C5', () => {
  const manifest = path.join(root, 'manifest.json');
  fs.writeFileSync(manifest, '{}\n');
  const digest = createHash('sha256').update(fs.readFileSync(manifest)).digest('hex');
  const plan = { version: 1, sha256: 'plan', manifest: digest, runtime: 'runtime', instrument: 'old', cappedShapes: {} };
  const receipt = { version: 1, plan: 'plan', manifest: digest, runtime: 'runtime', instrument: 'old',
    minima, shapes, cappedShapes: {} };
  assert.throws(() => validateRunSeal(plan, receipt, { seal: 'plan', manifest }, 'runtime', 'new'), /preflight seal mismatch/);
});
// C6: Omitting the last pair path prevents completion and therefore produces no digest sidecar.
check('C6', () => {
  const result = runFixture('c6', { skipPairRow: true });
  assert.equal(JSON.parse(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json'))).state, 'operational-stop');
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-evidence.jsonl')), true);
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-evidence.sha256')), false);
});
// C7: Base evidence must match each sealed base path and digest in its recorded order.
check('C7', () => {
  const evidence = new CampaignEvidence(fresh('c7'));
  evidence.base({ path: 'source-1-0.ts', digest: 'wrong', probe: {}, declarations: [], counts: {}, notes: {} });
  const bars = Object.fromEntries(['b2','b3','b5','b6'].map(bar => [bar, { pathOrder: [] }]));
  assert.throws(() => evidence.assertComplete({ bars, baseEvidenceFiles: ['source-0-0.ts', 'source-1-0.ts'], inputDigests: { 'source-0-0.ts': 'a', 'source-1-0.ts': 'b' }, pairBasesByPath: new Map() }), /base evidence/);
  evidence.close();
});
// C8: All five base shapes are explicit, and an absent grading bit is never treated as not-run.
check('C8', () => {
  assert.deepEqual(probeBase({ skip: 'generated' }), { state: 'not-run', withheld: 'generated' });
  assert.deepEqual(probeBase({ grammatical: false, reason: 'grammar-refusal' }), { state: 'refused', withheld: 'grammar-refusal' });
  assert.deepEqual(probeBase({ grammatical: true, reason: 'native-parse-refusal' }), { state: 'accepted', withheld: 'native-parse-refusal' });
  assert.deepEqual(probeBase({}), { state: 'accepted', withheld: null });
  assert.throws(() => probeBase({ reason: 'missing-grammatical' }), /base probe/);
});
// C9: Syntax count presence is distinct from a present zero.
check('C9', () => {
  assert.deepEqual(syntaxCount({}), { present: false, value: null });
  assert.deepEqual(syntaxCount({ syntax_error_count: 3 }), { present: true, value: 3 });
  assert.notDeepEqual(syntaxCount({}), syntaxCount({ syntax_error_count: 0 }));
});
// C10: Capture rows remain exactly the raw main rows; no evidence fields enter them.
check('C10', () => {
  const a = { path: 'source-0-0.ts', result: { dialect: 'typescript', symbols: [] } };
  const b = structuredClone(a);
  const row = baseEvidence('source-0-0.ts', 'digest', baseRows[0], a, b);
  assert.deepEqual(a, { path: 'source-0-0.ts', result: { dialect: 'typescript', symbols: [] } });
  assert.deepEqual(b, a);
  assert.deepEqual(row.inProcess, { syntaxErrorCount: { present: false, value: null }, notes: [] });
  assert.deepEqual(row.worker, { syntaxErrorCount: { present: false, value: null }, notes: [] });
  const result = runFixture('c10');
  const raw = JSON.stringify({ path: 'source-0-0.ts', result: { dialect: 'typescript', symbols: [] } }) + '\n';
  assert.equal(fs.readFileSync(path.join(result.privateDir, 'campaign-output-inprocess.jsonl'), 'utf8'), raw);
  assert.equal(fs.readFileSync(path.join(result.privateDir, 'campaign-output-worker.jsonl'), 'utf8'), raw);
  const evidenceFile = path.join(result.privateDir, 'campaign-evidence.jsonl');
  const rows = fs.readFileSync(evidenceFile, 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(rows.filter(item => item.kind === 'pair').length, 2);
  assert.equal(rows.filter(item => item.kind === 'base').length, 1);
  assert.equal(rows[0].inProcess.path, rows[0].path);
  assert.equal(rows[0].worker.path, rows[0].path);
  assert.equal(JSON.parse(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json'))).evidenceDigest, undefined);
  assert.equal(fs.statSync(path.join(result.privateDir, 'campaign-evidence.jsonl')).mode & 0o777, 0o600);
  assert.equal(fs.statSync(path.join(result.privateDir, 'campaign-evidence.sha256')).mode & 0o777, 0o600);
  const sums = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.sha256'), 'utf8').trim().split('\n');
  assert.equal(sums[0], digest(fs.readFileSync(evidenceFile)) + '  campaign-evidence.jsonl');
  assert.equal(sums[1], digest(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json'))) + '  campaign-result.json');
});
// C11: Existing carry-controls.cjs is run unchanged alongside this suite.
check('C11', () => execFileSync(process.execPath, [path.join(__dirname, 'carry-controls.cjs'), root], { stdio: 'pipe' }));
// C12: Each (bar,path) evidence key is emitted once; the two raw transports remain distinct.
check('C12', () => {
  const evidence = new CampaignEvidence(fresh('c12'));
  evidence.pair({ bar: 'b2', path: 'variant-0.ts', pathDigest: 'p', base: 'source-0-0.ts', baseDigest: 'b', inProcess: { v: 1 }, worker: { v: 2 } });
  assert.throws(() => evidence.pair({ bar: 'b2', path: 'variant-0.ts', pathDigest: 'p', base: 'source-0-0.ts', baseDigest: 'b', inProcess: { v: 1 }, worker: { v: 2 } }), /duplicate pair evidence/);
  evidence.close();
});
// C13: Owner evidence carries null base digest and its control label.
check('C13', () => {
  const evidence = new CampaignEvidence(fresh('c13'));
  evidence.pair({ bar: 'b3', path: 'owner-a.ts', pathDigest: 'p', base: null, baseDigest: null, control: 'owner-context', inProcess: {}, worker: {} });
  const row = JSON.parse(fs.readFileSync(evidence.file, 'utf8').trim());
  assert.equal(row.baseDigest, null);
  assert.equal(row.control, 'owner-context');
  evidence.close();
});
// C14: Per-path origins preserve two distinct accepted base files.
check('C14', () => {
  const evidence = new CampaignEvidence(fresh('c14'));
  evidence.pair({ bar: 'b2', path: 'variant-0.ts', pathDigest: 'p0', base: 'source-0-0.ts', baseDigest: 'b0', inProcess: {}, worker: {} });
  evidence.pair({ bar: 'b2', path: 'variant-1.ts', pathDigest: 'p1', base: 'source-1-0.ts', baseDigest: 'b1', inProcess: {}, worker: {} });
  const rows = fs.readFileSync(evidence.file, 'utf8').trim().split('\n').map(JSON.parse);
  assert.deepEqual(rows.map(r => r.base), ['source-0-0.ts', 'source-1-0.ts']);
  evidence.close();
});
// C15: Omitting the final base row is an operational completeness failure.
check('C15', () => {
  const result = runFixture('c15', { skipBaseRow: true });
  assert.equal(JSON.parse(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json'))).state, 'operational-stop');
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-evidence.sha256')), false);
});
// C16: Base digest is separate from path digest and declarations are copied from row.shape.
check('C16', () => {
  const raw = { path: 'source-0-0.ts', result: { dialect: 'typescript', syntax_error_count: 0 } };
  const row = baseEvidence('source-0-0.ts', 'base-digest', baseRows[0], raw, raw);
  assert.equal(row.digest, 'base-digest');
  assert.deepEqual(row.declarations, baseRows[0].shape);
  assert.notEqual(row.digest, 'variant-digest');
});
// C17: Two pairs sharing a generated path cannot name different bases.
check('C17', () => assert.throws(() => validatePairBases({
  eligibleBaseNames: new Set(['source-0-0.ts', 'source-1-0.ts']),
  pairBaseRecords: [
    { hasBase: true, base: 'source-0-0.ts', role: undefined },
    { hasBase: true, base: 'source-1-0.ts', role: undefined },
  ],
  pairBasesByPath: new Map([['variant-0.ts', ['source-0-0.ts', 'source-1-0.ts']]]),
}), /different bases/));
// C18: Dry rejects non-base origins; run requires absent evidence targets and exclusive mode-0600 output.
check('C18', () => {
  assert.throws(() => validateDryPairBase(pair('variant-3.ts', 'variant-4.ts', 'variant-0.ts'), baseRows), /base/);
  const run = runFixture('c18-run', { existingSidecar: true });
  assert.equal(fs.existsSync(path.join(run.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(run.calls), false, 'pre-existing target is rejected before the reader call');
  const dir = fresh('c18'), evidence = new CampaignEvidence(dir);
  assert.equal(fs.statSync(evidence.file).mode & 0o777, 0o600);
  evidence.close();
  assert.throws(() => new CampaignEvidence(dir), /already exists/);
});

fs.rmSync(root, { recursive: true, force: true });
console.log('T152 controls passed: ' + controls.join(', '));
