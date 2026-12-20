'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');
const { execFileSync } = require('node:child_process');
const { writeGeneratedPairs } = require('./holdout.cjs');
const { CampaignEvidence, probeBase, syntaxCount, baseEvidence } = require('./grade.cjs');
const { minima, shapes } = require('./protocol.cjs');
const { readPlan, writeFrame } = require('./plan-reader.cjs');

const here = __dirname;
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'lx54e-t152-'));
const fresh = name => { const dir = path.join(root, name); fs.mkdirSync(dir); return dir; };
function isolatedGradeMutant(name, replacements) {
  const dir = fresh(name);
  fs.cpSync(here, dir, { recursive: true });
  const file = path.join(dir, 'grade.cjs');
  let text = fs.readFileSync(file, 'utf8');
  for (const [before, after] of replacements) {
    assert.equal(text.split(before).length, 2, `${name}: mutation anchor occurs once`);
    text = text.replace(before, after);
  }
  fs.writeFileSync(file, text);
  return require(file);
}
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
function runFixture(name, options = {}) {
  const { missingBase = false, skipPairRow = false, skipBaseRow = false, existingSidecar = false,
    invalidBase, badInstrument = false, badReader = false, olderInstrument = false, twoBases = false, twoPairs = false,
    conflictingBases = false, ownerPair = false, lastBarPair = false, distinctTransport = false, duplicateInProcess = false,
    forceFirstBase = false, declarations = false, extraCaptureKey = false,
    mutateOwnerDigest = false, omitOwnerControl = false, baseAsPathDigest = false,
    reverseBaseRows = false } = options;
  const dir = fresh(name), privateDir = path.join(dir, 'private'), source = path.join(dir, 'source'), bin = path.join(dir, 'bin');
  fs.mkdirSync(privateDir); fs.mkdirSync(source); fs.mkdirSync(bin);
  const files = {
    'source-0-0.ts': Buffer.from('export function base() { return 1; }\n'),
    'source-1-0.ts': Buffer.from('export function otherBase() { return 4; }\n'),
    'variant-0.ts': Buffer.from('export function left() { return 2; }\n'),
    'variant-1.ts': Buffer.from('export function right() { return 3; }\n'),
    'variant-2.ts': Buffer.from('export function nextLeft() { return 5; }\n'),
    'variant-3.ts': Buffer.from('export function nextRight() { return 6; }\n'),
    'variant-4.ts': Buffer.from('export function ownerLeft() { return 7; }\n'),
    'variant-5.ts': Buffer.from('export function ownerRight() { return 8; }\n'),
  };
  const inputDigests = {};
  for (const [name, bytes] of Object.entries(files)) {
    fs.writeFileSync(path.join(source, name), bytes);
    inputDigests[name] = digest(bytes);
  }
  const manifest = path.join(dir, 'manifest.json'); fs.writeFileSync(manifest, '{}\n');
  const manifestDigest = digest(fs.readFileSync(manifest));
  const commit = 'a'.repeat(40), argsCommit = badReader ? 'c'.repeat(40) : commit;
  const reader = path.join(bin, 'reader'), go = path.join(bin, 'go');
  fs.writeFileSync(reader, `#!/usr/bin/env node\nconst fs=require('node:fs');const a=process.argv.slice(2);const i=a.indexOf('-root');const files=a.slice(i+2);const transport=a.includes('-in-process')?'in-process':'worker';if(process.env.T152_CALLS)fs.appendFileSync(process.env.T152_CALLS,'call\\n');const rows=files.map(path=>({path,...(process.env.T152_DISTINCT==='1'?{transport}:{}),...(process.env.T152_EXTRA_CAPTURE_KEY==='1'?{mutantKey:'unexpected'}:{}),result:{dialect:'typescript',symbols:[]}}));if(process.env.T152_EMITS)fs.appendFileSync(process.env.T152_EMITS,JSON.stringify({transport,rows})+'\\n');process.stdout.write(JSON.stringify({schema_version:1,files:rows})+'\\n');\n`, { mode: 0o755 });
  fs.writeFileSync(go, `#!/bin/sh\n[ -n "$T152_GO_CALLS" ] && printf 'call\\n' >> "$T152_GO_CALLS"\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });
  const expected = { file: 'variant-0.ts', span: { start_byte: 1, end_byte: 4, line: 1, col: 1, end_line: 1, end_col: 4 },
    shape: 'function', bodyless: false, wireName: 'f', kinds: ['JSFunc'] };
  const pairFor = (a, b, origin, role, omitBase = false) => ({ a: { ...expected, file: a }, b: { ...expected, file: b },
    ...(!omitBase ? { base: origin } : {}), ...(role ? { role } : {}), expect: { body: 'different', signature: 'equal', context: 'equal' }, changedSpan: true });
  const invalidOrigins = { control: 'variant-0.ts', generated: 'variant-3.ts', unfrozen: 'unfrozen.ts',
    skip: 'variant-1.ts', reason: 'variant-2.ts', logical: 'subject/src/a.ts' };
  let pairRows = [pairFor('variant-0.ts', 'variant-1.ts', invalidOrigins[invalidBase] || invalidBase || 'source-0-0.ts', undefined, missingBase)];
  if (twoPairs) pairRows.push(pairFor('variant-2.ts', 'variant-3.ts', 'source-1-0.ts'));
  if (conflictingBases) pairRows.push(pairFor('variant-0.ts', 'variant-2.ts', 'source-1-0.ts'));
  const ownerRows = ownerPair ? [pairFor('variant-4.ts', 'variant-5.ts', null, 'owner-context')] : [];
  const lastBarRows = lastBarPair ? [pairFor('variant-4.ts', 'variant-5.ts', 'source-0-0.ts')] : [];
  const shape0 = declarations ? [
    { span: { start_byte: 1, end_byte: 4 }, shape: 'function', name: 'base', wireName: 'base' },
    { span: { start_byte: 5, end_byte: 8 }, shape: 'method', name: 'm', wireName: 'Base.m' },
  ] : [];
  const shape1 = declarations ? [{ span: { start_byte: 9, end_byte: 12 }, shape: 'function', name: 'otherBase', wireName: 'otherBase' }] : [];
  const base = [{ filename: 'source-0-0.ts', shape: shape0 }];
  if (twoBases) base.push({ filename: 'source-1-0.ts', shape: shape1 });
  if (invalidBase === 'control') base.push({ filename: 'variant-0.ts', shape: [], control: true });
  if (invalidBase === 'skip') base.push({ filename: 'variant-1.ts', shape: [], skip: 'generated' });
  if (invalidBase === 'reason') base.push({ filename: 'variant-2.ts', shape: [], reason: 'native-parse-refusal', grammatical: false });
  const bars = { b2: pairRows, b3: ownerRows, b5: [], b6: lastBarRows };
  const cappedShapes = { b2: [], b3: [], b5: [], b6: [], b8: [] };
  const planInstrument = olderInstrument ? 'older-instrument-digest' : 'instrument-digest';
  let planText = '';
  writeFrame(part => { planText += part; }, { version: 1, manifest: manifestDigest, runtime: 'runtime-digest', instrument: planInstrument,
    subjects: [], inputDigests: Object.entries(inputDigests), nativeFacts: Object.keys(inputDigests).map(file => [file, []]), bars, base, cappedShapes });
  fs.writeFileSync(path.join(privateDir, 'private-plan.json'), planText);
  const plan = readPlan(path.join(privateDir, 'private-plan.json'), { stage: 'run' });
  const lastB6Path = plan.bars.b6.pathOrder.at(-1);
  const receipt = { version: 1, plan: plan.sha256, manifest: manifestDigest, runtime: 'runtime-digest', instrument: planInstrument,
    minima, shapes, cappedShapes, wholeFileWithholds: {} };
  const args = { manifest, private: privateDir, seal: plan.sha256, reader, commit: argsCommit };
  if (existingSidecar) fs.writeFileSync(path.join(privateDir, 'campaign-evidence.sha256'), 'occupied\n');
  const calls = path.join(dir, 'reader.calls');
  const goCalls = path.join(dir, 'go.calls');
  const emits = path.join(dir, 'reader.emits');
  const oldPath = process.env.PATH;
  process.env.PATH = bin + path.delimiter + oldPath;
  process.env.T152_CALLS = calls;
  process.env.T152_GO_CALLS = goCalls;
  process.env.T152_EMITS = emits;
  if (distinctTransport) process.env.T152_DISTINCT = '1';
  if (extraCaptureKey) process.env.T152_EXTRA_CAPTURE_KEY = '1';
  const run = () => require('./grade.cjs').runCampaign(args, 'runtime-digest', badInstrument ? 'wrong-instrument' : 'instrument-digest', source, receipt, plan);
  let error = null;
  try {
    if (duplicateInProcess || forceFirstBase || mutateOwnerDigest || omitOwnerControl || baseAsPathDigest) {
      const original = CampaignEvidence.prototype.pair;
      CampaignEvidence.prototype.pair = function (row) {
        const changed = { ...row };
        if (duplicateInProcess) changed.worker = row.inProcess;
        if (forceFirstBase && changed.base !== null) {
          changed.base = 'source-0-0.ts';
          changed.baseDigest = inputDigests[changed.base];
        }
        if (mutateOwnerDigest && changed.base === null) changed.baseDigest = 'f'.repeat(64);
        if (omitOwnerControl && changed.base === null) delete changed.control;
        if (baseAsPathDigest && changed.base !== null) changed.pathDigest = changed.baseDigest;
        return original.call(this, changed);
      };
      try { run(); } catch (caught) { error = caught; } finally { CampaignEvidence.prototype.pair = original; }
    } else if (skipPairRow) {
      const original = CampaignEvidence.prototype.pair; let count = 0;
      CampaignEvidence.prototype.pair = function (row) {
        if (row.bar === 'b6' && row.path === lastB6Path) { count++; return; }
        return original.call(this, row);
      };
      try { run(); } catch (caught) { error = caught; } finally { CampaignEvidence.prototype.pair = original; }
    } else if (skipBaseRow) {
      const original = CampaignEvidence.prototype.base;
      CampaignEvidence.prototype.base = function () {};
      try { run(); } catch (caught) { error = caught; } finally { CampaignEvidence.prototype.base = original; }
    } else if (reverseBaseRows) {
      const original = CampaignEvidence.prototype.base, pending = [];
      CampaignEvidence.prototype.base = function (row, shape) {
        pending.push([row, shape]);
        if (pending.length === 2) for (const [entry, declarations] of pending.reverse()) original.call(this, entry, declarations);
      };
      try { run(); } catch (caught) { error = caught; } finally { CampaignEvidence.prototype.base = original; }
    } else if (existingSidecar) {
      try { run(); } catch (caught) { error = caught; }
    } else {
      try { run(); } catch (caught) { error = caught; }
    }
  } finally {
    process.env.PATH = oldPath;
    delete process.env.T152_CALLS;
    delete process.env.T152_GO_CALLS;
    delete process.env.T152_EMITS;
    delete process.env.T152_DISTINCT;
    delete process.env.T152_EXTRA_CAPTURE_KEY;
    plan.close();
  }
  if (!error && (missingBase || invalidBase || conflictingBases || badInstrument || olderInstrument || existingSidecar || skipPairRow || skipBaseRow || reverseBaseRows || forceFirstBase || mutateOwnerDigest || baseAsPathDigest)) {
    throw Error('fixture expected a campaign stop');
  }
  if (error && !(missingBase || invalidBase || conflictingBases || badInstrument || badReader || olderInstrument || existingSidecar || skipPairRow || skipBaseRow || reverseBaseRows || forceFirstBase || mutateOwnerDigest || baseAsPathDigest)) throw error;
  if (process.env.T184_CAMPAIGN_CAPTURE_DIR) {
    const resultFile = path.join(privateDir, 'campaign-result.json');
    if (fs.existsSync(resultFile)) {
      const captureDir = process.env.T184_CAMPAIGN_CAPTURE_DIR;
      fs.mkdirSync(captureDir, { recursive: true });
      const captureName = name.replace(/[^A-Za-z0-9_.-]/g, '_') + '.json';
      fs.copyFileSync(resultFile, path.join(captureDir, captureName));
      const plansDir = path.join(captureDir, 'plans');
      fs.mkdirSync(plansDir, { recursive: true });
      fs.copyFileSync(path.join(privateDir, 'private-plan.json'),
        path.join(plansDir, captureName + '.private-plan.json'));
      fs.writeFileSync(path.join(plansDir, captureName + '.preflight.json'), JSON.stringify(receipt, null, 2) + '\n');
    }
  }
  return { dir, privateDir, calls, goCalls, emits, files, inputDigests, base, bars, error, lastB6Path };
}

function drySupplyFixture(name, generatedPair) {
  const dir = fresh(name), privateDir = path.join(dir, 'private');
  fs.mkdirSync(privateDir);
  const planFile = path.join(privateDir, 'private-plan.json'), receiptFile = path.join(privateDir, 'preflight.json');
  const spool = path.join(privateDir, '.pairs-b2');
  let recorded = false;
  let error = null;
  try {
    writeGeneratedPairs({ bar: 'b2', ext: 'ts', files: [['a.ts', 'a'], ['b.ts', 'b']], pairs: [generatedPair], baseRows,
      start: 0, save: () => {}, writePair: () => { recorded = true; fs.writeFileSync(spool, 'pair\\n'); }, recordPair: () => {} });
    fs.writeFileSync(planFile, 'sealed');
    fs.writeFileSync(receiptFile, 'receipt');
  } catch (caught) { error = caught; }
  return { dir, planFile, receiptFile, spool, recorded, error };
}

const drySubject = fresh('dry-stage-subject');
execFileSync('git', ['init', '-q', drySubject]);
execFileSync('git', ['-C', drySubject, 'config', 'user.name', 'T152 fixture']);
execFileSync('git', ['-C', drySubject, 'config', 'user.email', 't152@example.invalid']);
execFileSync('git', ['-C', drySubject, 'commit', '--allow-empty', '-qm', 'empty frozen subject']);
const dryCommit = execFileSync('git', ['-C', drySubject, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
const dryManifest = path.join(root, 'dry-stage-manifest.json');
fs.writeFileSync(dryManifest, JSON.stringify({ subjects: [{ root: drySubject, commit: dryCommit }] }));
const dryPreload = path.join(root, 'dry-stage-preload.cjs');
fs.writeFileSync(dryPreload, `'use strict';
const Module = require('node:module');
const original = Module._load;
Module._load = function(request, parent, isMain) {
  const loaded = original.call(this, request, parent, isMain);
  if (parent?.filename?.endsWith('/holdout.cjs') && request === './pairs.cjs') {
    loaded.formatPool = async (_inputs, supply) => {
      if (process.env.T152_DRY_GENERATION === '1') {
        const inputs = JSON.parse(process.env.T152_DRY_BASES);
        const side = file => ({ file, shape: 'function', bodyless: false, span: { start_byte: 0, end_byte: 1 } });
        const files = [['a.ts', 'export function a() { return 1; }\\n'], ['b.ts', 'export function b() { return 2; }\\n'],
          ['c.ts', 'export function c() { return 3; }\\n'], ['d.ts', 'export function d() { return 4; }\\n']];
        const bases = process.env.T152_DRY_ALL_FIRST === '1' ? [inputs[0], inputs[0]] : inputs;
        const pairs = [
          { a: side('a.ts'), b: side('b.ts'), base: bases[0], expect: { body: 'equal', signature: 'equal', context: 'equal' }, changedSpan: false },
          { a: side('c.ts'), b: side('d.ts'), base: bases[1], expect: { body: 'equal', signature: 'equal', context: 'equal' }, changedSpan: false },
        ];
        await supply('ts', files, pairs);
        return { refusedFiles: {}, unpaired: {} };
      }
      const fields = JSON.parse(process.env.T152_DRY_PAIR);
      const side = file => ({ file, shape: 'function', bodyless: false, span: { start_byte: 0, end_byte: 1 } });
      await supply('ts', [['a.ts', 'export function a() { return 1; }\\n'], ['b.ts', 'export function b() { return 2; }\\n']],
        [{ ...fields, a: side('a.ts'), b: side('b.ts'), expect: { body: 'equal', signature: 'equal', context: 'equal' }, changedSpan: false }]);
      return { refusedFiles: {}, unpaired: {} };
    };
  }
  if (parent?.filename?.endsWith('/holdout.cjs') && request === './mutations.cjs' && process.env.T152_DRY_GENERATION === '1') {
    loaded.mutation = () => ({ pool: [], rejects: {}, shapeAccept: {}, allocation: {} });
  }
  return loaded;
};
`);
function actualDryStage(name, generatedPair, instrument = here, options = {}) {
  const privateDir = path.join(root, name);
  const result = cp.spawnSync(path.join(process.env.FATHOM_LX54E_RUNTIME, 'node.sh'), [
    '-r', dryPreload, path.join(instrument, 'holdout.cjs'), 'dry', '--manifest', options.manifest || dryManifest,
    '--runtime', process.env.FATHOM_LX54E_RUNTIME, '--private', privateDir,
  ], { encoding: 'utf8', env: { ...process.env, T152_DRY_PAIR: JSON.stringify(generatedPair),
    T152_DRY_GENERATION: options.generation ? '1' : '', T152_DRY_BASES: JSON.stringify(options.bases || []),
    T152_DRY_ALL_FIRST: options.allFirst ? '1' : '' } });
  return { privateDir, result, plan: path.join(privateDir, 'private-plan.json'), receipt: path.join(privateDir, 'preflight.json') };
}

const dryMutantDir = path.join(root, 'dry-mutant-instrument');
fs.cpSync(here, dryMutantDir, { recursive: true });
const dryWriter = path.join(dryMutantDir, 'holdout.cjs');
const dryWriterText = fs.readFileSync(dryWriter, 'utf8');
assert.equal(dryWriterText.split('    validateDryPairBase(input, baseRows);').length, 2);
fs.writeFileSync(dryWriter, dryWriterText.replace('    validateDryPairBase(input, baseRows);', '    // mutant: the dry writer omits base validation'));

const generationSubject = fresh('dry-generation-subject');
execFileSync('git', ['init', '-q', generationSubject]);
execFileSync('git', ['-C', generationSubject, 'config', 'user.name', 'T152 fixture']);
execFileSync('git', ['-C', generationSubject, 'config', 'user.email', 't152@example.invalid']);
fs.writeFileSync(path.join(generationSubject, 'one.ts'), 'export function one() { return 1; }\n');
fs.writeFileSync(path.join(generationSubject, 'two.ts'), 'export function two() { return 2; }\n');
execFileSync('git', ['-C', generationSubject, 'add', '.']);
execFileSync('git', ['-C', generationSubject, 'commit', '-qm', 'two-source frozen subject']);
const generationCommit = execFileSync('git', ['-C', generationSubject, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
const generationManifest = path.join(root, 'dry-generation-manifest.json');
fs.writeFileSync(generationManifest, JSON.stringify({ subjects: [{ root: generationSubject, commit: generationCommit }] }));

// C1: Dry rejects a missing base before the plan/receipt writers can run.
check('C1', () => {
  const result = actualDryStage('c1-dry-current', {});
  assert.notEqual(result.result.status, 0);
  assert.match(result.result.stderr, /generated pair has no base key/);
  assert.equal(fs.existsSync(result.plan), false);
  assert.equal(fs.existsSync(result.receipt), false);
  const mutant = actualDryStage('c1-dry-mutant', {}, dryMutantDir);
  assert.equal(mutant.result.status, 0, 'removing the dry missing-base guard lets the real stage publish');
  assert.equal(fs.existsSync(mutant.plan), true);
  assert.equal(fs.existsSync(mutant.receipt), true);
});
// C2: Only owner-context has null; ordinary roles require an eligible frozen base.
check('C2', () => {
  for (const [name, fields, text] of [
    ['ordinary-null', { base: null }, /generated pair base must be null exactly for owner-context/],
    ['owner-base', { role: 'owner-context', base: 'source-0-0.ts' }, /generated pair base must be null exactly for owner-context/],
  ]) {
    const result = actualDryStage('c2-' + name, fields);
    assert.notEqual(result.result.status, 0);
    assert.match(result.result.stderr, text);
    assert.equal(fs.existsSync(result.plan), false);
    assert.equal(fs.existsSync(result.receipt), false);
  }
  const mutant = actualDryStage('c2-mutant-owner-base', { role: 'owner-context', base: 'source-0-0.ts' }, dryMutantDir);
  assert.equal(mutant.result.status, 0);
  assert.equal(fs.existsSync(mutant.receipt), true);
  const owner = actualDryStage('c2-owner-null', { role: 'owner-context', base: null });
  assert.equal(owner.result.status, 0);
  assert.equal(fs.existsSync(owner.receipt), true);
});
// C3: Missing sealed base is refused before any reader identity or campaign start.
check('C3', () => {
  const result = runFixture('c3', { missingBase: true, badReader: true });
  assert.match(result.error?.message || '', /comparison pair is missing its base key/);
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(result.calls), false, 'reader was not called before the base refusal');
  assert.equal(fs.existsSync(result.goCalls), false, 'reader identity was not checked before the base refusal');
});
// C4: Control, variant, skipped, refused and logical subject paths are not eligible origins.
check('C4', () => {
  for (const name of ['control', 'generated', 'unfrozen', 'skip', 'reason', 'logical']) {
    const result = runFixture('c4-' + name, { invalidBase: name });
    assert.match(result.error?.message || '', /not an eligible frozen base row/);
    assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-started.json')), false, name);
    assert.equal(fs.existsSync(result.calls), false, name);
    assert.equal(fs.existsSync(result.goCalls), false, name);
  }
});
// C5: The instrument seal mismatch is reported before the invalid-base refusal.
check('C5', () => {
  const result = runFixture('c5', { olderInstrument: true, invalidBase: 'control' });
  assert.match(result.error?.message || '', /preflight seal mismatch/);
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(result.calls), false);
});
// C6: Omitting the last pair path prevents completion and therefore produces no digest sidecar.
check('C6', () => {
  const result = runFixture('c6', { skipPairRow: true, lastBarPair: true });
  const outcome = JSON.parse(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json')));
  assert.equal(outcome.state, 'operational-stop');
  const evidence = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(evidence.some(row => row.kind === 'pair' && row.bar === 'b6' && row.path === result.lastB6Path), false);
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-evidence.sha256')), false);
});
// C7: Two actual base rows bind path and digest in plan order; reversing the producer rows stops the run.
check('C7', () => {
  const result = runFixture('c7', { twoBases: true, twoPairs: true, declarations: true });
  const rows = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .filter(row => row.kind === 'base');
  assert.deepEqual(rows.map(row => [row.path, row.digest]), result.base.map(row => [row.filename, result.inputDigests[row.filename]]));
  assert.deepEqual(rows.map(row => row.declarations), result.base.map(row => row.shape.map(({ span, shape, name, wireName }) => ({ span, shape, name, wireName }))));
  const mutant = runFixture('c7-reversed', { twoBases: true, twoPairs: true, declarations: true, reverseBaseRows: true });
  assert.match(mutant.error?.message || '', /sole reader campaign stopped/);
  assert.equal(JSON.parse(fs.readFileSync(path.join(mutant.privateDir, 'campaign-result.json'))).state, 'operational-stop');
  assert.equal(fs.existsSync(path.join(mutant.privateDir, 'campaign-evidence.sha256')), false);
});
// C8: All five base shapes are explicit, and an absent grading bit is never treated as not-run.
check('C8', () => {
  assert.deepEqual(probeBase({ skip: 'generated' }), { state: 'not-run', withheld: 'generated' });
  assert.deepEqual(probeBase({ grammatical: false, reason: 'grammar-refusal' }), { state: 'refused', withheld: 'grammar-refusal' });
  assert.deepEqual(probeBase({ grammatical: true, reason: 'native-parse-refusal' }), { state: 'accepted', withheld: 'native-parse-refusal' });
  assert.deepEqual(probeBase({}), { state: 'accepted', withheld: null });
  for (const invalid of [{ reason: 'missing-grammatical' }, { skip: '' }, { skip: 'generated', reason: 'mixed' },
    { grammatical: false }, { grammatical: true }, { grammatical: 'true', reason: 'bad-bit' },
    { grammatical: false, reason: '' }]) assert.throws(() => probeBase(invalid), /base probe/);
  const mutant = isolatedGradeMutant('c8-absent-grammatical-mutant', [
    ["if (!hasReason) return { state: 'accepted', withheld: null };", "if (!hasReason) return { state: 'not-run', withheld: 'missing-grammatical' };"]
  ]);
  assert.throws(() => assert.deepEqual(mutant.probeBase({}), { state: 'accepted', withheld: null }), assert.AssertionError,
    'the C8 assertion rejects absent grammatical reclassified as not-run');
});
// C9: Syntax count presence is distinct from a present zero.
check('C9', () => {
  assert.deepEqual(syntaxCount({}), { present: false, value: null });
  assert.deepEqual(syntaxCount({ syntax_error_count: 3 }), { present: true, value: 3 });
  assert.notDeepEqual(syntaxCount({}), syntaxCount({ syntax_error_count: 0 }));
  const mutant = isolatedGradeMutant('c9-absent-syntax-mutant', [
    ["return { present, value: present ? result.syntax_error_count : null };", "return { present: true, value: present ? result.syntax_error_count : 0 };"]
  ]);
  assert.throws(() => assert.deepEqual(mutant.syntaxCount({}), { present: false, value: null }), assert.AssertionError,
    'the C9 assertion rejects absent syntax count changed to present zero');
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
  const mutated = runFixture('c10-added-capture-key', { extraCaptureKey: true });
  for (const transport of ['inprocess', 'worker']) {
    assert.throws(() => assert.equal(fs.readFileSync(path.join(mutated.privateDir, `campaign-output-${transport}.jsonl`), 'utf8'), raw),
      assert.AssertionError, `exact capture comparison rejects added key in ${transport} row`);
  }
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
// C12: The production pair producer writes the distinct in-process and worker rows actually emitted.
check('C12', () => {
  const result = runFixture('c12', { distinctTransport: true });
  const evidence = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .filter(row => row.kind === 'pair' && row.bar === 'b2' && row.path === 'variant-0.ts')[0];
  const emissions = fs.readFileSync(result.emits, 'utf8').trim().split('\n').map(JSON.parse);
  const inProcess = emissions.find(item => item.transport === 'in-process').rows.find(row => row.path === 'variant-0.ts');
  const worker = emissions.find(item => item.transport === 'worker').rows.find(row => row.path === 'variant-0.ts');
  assert.notDeepEqual(inProcess, worker);
  assert.deepEqual(evidence.inProcess, inProcess);
  assert.deepEqual(evidence.worker, worker);
  assert.equal(evidence.pathDigest, result.inputDigests[evidence.path]);
  assert.equal(evidence.baseDigest, result.inputDigests[evidence.base]);
  const mutant = runFixture('c12-duplicate-in-process', { distinctTransport: true, duplicateInProcess: true });
  const mutantRow = fs.readFileSync(path.join(mutant.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .find(row => row.kind === 'pair' && row.bar === 'b2' && row.path === 'variant-0.ts');
  const mutantEmissions = fs.readFileSync(mutant.emits, 'utf8').trim().split('\n').map(JSON.parse);
  const actualWorker = mutantEmissions.find(item => item.transport === 'worker').rows.find(row => row.path === 'variant-0.ts');
  assert.notDeepEqual(mutantRow.worker, actualWorker, 'the named one-transport producer mutant is rejected by the exact output comparison');
});
// C13: The run's owner-control pair evidence carries null base digest and the control label.
check('C13', () => {
  const checkOwner = row => {
    assert.equal(row.baseDigest, null, 'owner-context base digest is null');
    assert.equal(row.control, 'owner-context', 'owner-context control label is present');
  };
  const result = runFixture('c13', { ownerPair: true });
  const row = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .find(item => item.kind === 'pair' && item.bar === 'b3');
  checkOwner(row);
  const wrongDigest = runFixture('c13-wrong-null-digest', { ownerPair: true, mutateOwnerDigest: true });
  assert.match(fs.readFileSync(path.join(wrongDigest.privateDir, 'private-error.log'), 'utf8'), /pair evidence base digest differs from the plan/);
  const wrongDigestRow = fs.readFileSync(path.join(wrongDigest.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .find(item => item.kind === 'pair' && item.bar === 'b3');
  assert.throws(() => checkOwner(wrongDigestRow), assert.AssertionError, 'owner assertion rejects a non-null digest');
  const missingControl = runFixture('c13-missing-control', { ownerPair: true, omitOwnerControl: true });
  const missingControlRow = fs.readFileSync(path.join(missingControl.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .find(item => item.kind === 'pair' && item.bar === 'b3');
  assert.throws(() => checkOwner(missingControlRow), assert.AssertionError, 'owner assertion rejects an omitted label');
});
// C14: Per-path origins preserve two distinct accepted base files.
check('C14', () => {
  const result = runFixture('c14', { twoBases: true, twoPairs: true });
  const rows = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .filter(row => row.kind === 'pair' && row.bar === 'b2');
  assert.deepEqual(rows.map(row => [row.path, row.base]), [['variant-0.ts', 'source-0-0.ts'], ['variant-1.ts', 'source-0-0.ts'],
    ['variant-2.ts', 'source-1-0.ts'], ['variant-3.ts', 'source-1-0.ts']]);
  for (const row of rows) {
    assert.equal(row.pathDigest, result.inputDigests[row.path]);
    assert.equal(row.baseDigest, result.inputDigests[row.base]);
  }
  const allFirst = runFixture('c14-all-first-source', { twoBases: true, twoPairs: true, forceFirstBase: true });
  assert.match(allFirst.error?.message || '', /sole reader campaign stopped/);
  assert.equal(fs.existsSync(path.join(allFirst.privateDir, 'campaign-evidence.sha256')), false);
  const generated = actualDryStage('c14-dry-two-sources', {}, here,
    { generation: true, manifest: generationManifest, bases: ['source-0-0.ts', 'source-0-1.ts'] });
  assert.equal(generated.result.status, 0, generated.result.stderr);
  const plan = JSON.parse(fs.readFileSync(generated.plan, 'utf8'));
  assert.deepEqual(plan.bars.b2.map(row => row.base), ['source-0-0.ts', 'source-0-1.ts']);
  const generatedMutant = actualDryStage('c14-dry-all-first', {}, here,
    { generation: true, allFirst: true, manifest: generationManifest, bases: ['source-0-0.ts', 'source-0-1.ts'] });
  assert.equal(generatedMutant.result.status, 0, generatedMutant.result.stderr);
  const mutantPlan = JSON.parse(fs.readFileSync(generatedMutant.plan, 'utf8'));
  assert.deepEqual(mutantPlan.bars.b2.map(row => row.base), ['source-0-0.ts', 'source-0-0.ts']);
  assert.notDeepEqual(mutantPlan.bars.b2.map(row => row.base), plan.bars.b2.map(row => row.base),
    'the all-first-source generation mutant differs from the exact two-source origin assignment');
});
// C15: Omitting the final base row is an operational completeness failure.
check('C15', () => {
  const result = runFixture('c15', { skipBaseRow: true });
  assert.equal(JSON.parse(fs.readFileSync(path.join(result.privateDir, 'campaign-result.json'))).state, 'operational-stop');
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-evidence.sha256')), false);
});
// C16: Actual pair/base evidence binds path digest, base digest and the ordered declarations from both accepted bases.
check('C16', () => {
  const result = runFixture('c16', { twoBases: true, twoPairs: true, declarations: true });
  const rows = fs.readFileSync(path.join(result.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse);
  const pairs = rows.filter(row => row.kind === 'pair');
  const bases = rows.filter(row => row.kind === 'base');
  assert.ok(pairs.length > 0 && bases.length === 2);
  for (const row of pairs) {
    assert.equal(row.pathDigest, result.inputDigests[row.path]);
    assert.equal(row.baseDigest, result.inputDigests[row.base]);
    assert.notEqual(row.pathDigest, row.baseDigest);
  }
  assert.deepEqual(bases.map(row => [row.path, row.declarations]), result.base.map(row => [row.filename,
    row.shape.map(({ span, shape, name, wireName }) => ({ span, shape, name, wireName }))]));
  const dropped = structuredClone(bases[0]); dropped.declarations.pop();
  assert.notDeepEqual(dropped.declarations, result.base[0].shape.map(({ span, shape, name, wireName }) => ({ span, shape, name, wireName })));
  const rejected = new CampaignEvidence(fresh('c16-dropped-declaration'));
  assert.throws(() => rejected.base(dropped, result.base[0].shape), /declarations differ from the sealed shape/);
  rejected.close();
  assert.notEqual(result.inputDigests['variant-0.ts'], result.inputDigests['source-0-0.ts']);
  const digestSlot = runFixture('c16-base-digest-in-path-slot', { twoBases: true, twoPairs: true, declarations: true, baseAsPathDigest: true });
  assert.match(fs.readFileSync(path.join(digestSlot.privateDir, 'private-error.log'), 'utf8'), /pair evidence path digest differs from the plan/);
  const badPair = fs.readFileSync(path.join(digestSlot.privateDir, 'campaign-evidence.jsonl'), 'utf8').trim().split('\n').map(JSON.parse)
    .find(row => row.kind === 'pair');
  assert.notEqual(badPair.pathDigest, digestSlot.inputDigests[badPair.path]);
});
// C17: Two pairs sharing a generated path cannot name different bases.
check('C17', () => {
  const result = runFixture('c17', { twoBases: true, conflictingBases: true });
  assert.match(result.error?.message || '', /comparison path names different bases/);
  assert.equal(fs.existsSync(path.join(result.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(result.calls), false);
});
// C18: Dry rejects non-base origins; run requires absent evidence targets and exclusive mode-0600 output.
check('C18', () => {
  const dry = actualDryStage('c18-dry-ineligible-base', { base: 'source-0-0.ts' });
  assert.notEqual(dry.result.status, 0);
  assert.match(dry.result.stderr, /generated pair base is not an eligible frozen base row/);
  assert.equal(fs.existsSync(dry.plan), false);
  assert.equal(fs.existsSync(dry.receipt), false);
  const mutant = actualDryStage('c18-dry-mutant', { base: 'source-0-0.ts' }, dryMutantDir);
  assert.equal(mutant.result.status, 0);
  assert.equal(fs.existsSync(mutant.receipt), true);
  const invalid = runFixture('c18-invalid', { invalidBase: 'control' });
  assert.match(invalid.error?.message || '', /not an eligible frozen base row/);
  assert.equal(fs.existsSync(path.join(invalid.privateDir, 'campaign-started.json')), false);
  assert.equal(fs.existsSync(invalid.calls), false);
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
