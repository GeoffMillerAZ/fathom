#!/usr/bin/env node
'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const crypto = require('node:crypto');
const { spawnSync } = require('node:child_process');
const side = require('./lx53b-side.cjs');

const [runtime, scratchArg, reader] = process.argv.slice(2);
if (!runtime || !path.isAbsolute(runtime) || !scratchArg || !path.isAbsolute(scratchArg) || !reader || !path.isAbsolute(reader)) {
  throw Error('usage: h4c-controls.cjs <absolute-runtime> <absolute-scratch> <absolute-reader>');
}
process.env.FATHOM_LX54E_RUNTIME = runtime;
const scratch = fs.mkdtempSync(path.join(scratchArg, 'h4c-controls-'));
const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
let passed = 0;
function control(name, fn) {
  fn();
  passed++;
  process.stdout.write(`PASS ${name}\n`);
}
function stop(code, fn) {
  assert.throws(fn, error => error && error.stopCode === code);
}
function transport(value, notes = []) {
  return { syntaxErrorCount: value === undefined ? { present: false, value: null } : { present: true, value }, notes };
}
function base(pathname, probe, left, right, notesLeft = [], notesRight = []) {
  return { kind: 'base', path: pathname, digest: 'a'.repeat(64), probe: { state: probe }, declarations: [],
    inProcess: transport(left, notesLeft), worker: transport(right, notesRight) };
}
function answer(pathname, line, status = 'unknown', complete = false, error = '') {
  return { path: pathname, start: line, end: line, status, complete, error, touched: [], enclosing: null };
}
function atDoc(rows) { return JSON.stringify({ schema_version: 1, queries: rows }); }
function findDoc(unfit = [{ path: 'a.ts', reason: 'unfit-syntax' }], skipped = []) {
  return JSON.stringify({ row: 'summary', skipped, unfit });
}
const controlledReader = path.join(scratch, 'controlled-reader.sh');
fs.writeFileSync(controlledReader, `#!/bin/sh\ncase "$1" in\n  at)\n    shift\n    [ "$1" = "-in-process" ] && shift\n    [ "$1" = "-root" ] || exit 2\n    root=$2\n    shift 2\n    [ "\${root##*/}" = "source" ] || exit 2\n    token=$1\n    file=\${token%:*}\n    line=\${token##*:}\n    printf '{"schema_version":1,"queries":[{"path":"%s","start":%s,"end":%s,"status":"unknown","complete":false,"error":"","touched":[],"enclosing":null}]}\\n' "$file" "$line" "$line"\n    ;;\n  find) printf '{"row":"summary","skipped":[],"unfit":[{"path":"sample.ts","reason":"unfit-syntax"}]}\\n' ;;\n  *) exit 2 ;;\nesac\n`, { mode: 0o700, flag: 'wx' });
const controlledReaderSha = hash(fs.readFileSync(controlledReader));
function makeRunFixture(name, options = {}) {
  const privateDir = path.join(scratch, name);
  const sourceDir = path.join(privateDir, 'source');
  fs.mkdirSync(sourceDir, { recursive: true, mode: 0o700 });
  const source = Buffer.from(options.source || 'function bad( {\n');
  fs.writeFileSync(path.join(sourceDir, 'sample.ts'), source, { mode: 0o600, flag: 'wx' });
  const row = base('sample.ts', 'accepted', 1, 1);
  row.digest = options.rowDigest || hash(source);
  const evidenceBytes = Buffer.from(JSON.stringify(row) + '\n');
  const result = { state: 'pass', reader: { commit: '1'.repeat(40), sha256: options.readerSha || controlledReaderSha } };
  const resultBytes = Buffer.from(JSON.stringify(result) + '\n');
  fs.writeFileSync(path.join(privateDir, 'campaign-result.json'), resultBytes, { mode: 0o600, flag: 'wx' });
  if (!options.missingEvidence) {
    fs.writeFileSync(path.join(privateDir, 'campaign-evidence.jsonl'), evidenceBytes, { mode: 0o600, flag: 'wx' });
  }
  const digestEvidence = options.wrongEvidenceDigest ? '0'.repeat(64) : hash(evidenceBytes);
  const digestResult = options.wrongResultDigest ? '0'.repeat(64) : hash(resultBytes);
  fs.writeFileSync(path.join(privateDir, 'campaign-evidence.sha256'),
    `${digestEvidence}  campaign-evidence.jsonl\n${digestResult}  campaign-result.json\n`, { mode: 0o600, flag: 'wx' });
  if (options.mutateEvidenceAfterDigest) fs.writeFileSync(path.join(privateDir, 'campaign-evidence.jsonl'), '{}\n');
  if (options.mutateResultAfterDigest) fs.writeFileSync(path.join(privateDir, 'campaign-result.json'), '{}\n');
  if (options.existingTarget) fs.writeFileSync(path.join(privateDir, 'lx53b-side.json'), '{}\n', { mode: 0o600, flag: 'wx' });
  return { privateDir, sourceDir, sourcePath: path.join(sourceDir, 'sample.ts') };
}
function assertCleanRun(name) {
  const fixture = makeRunFixture(name);
  side.main(fixture.privateDir, controlledReader);
  const doc = JSON.parse(fs.readFileSync(path.join(fixture.privateDir, 'lx53b-side.json'), 'utf8'));
  assert.equal(doc.state, 'PASS');
  return fixture;
}
function assertNoSideState(fixture) {
  assert.equal(fs.existsSync(path.join(fixture.privateDir, 'lx53b-side.json')), false);
}

control('at classification: clean twin and found/none/error/transport/complete cases', () => {
  const clean = answer('a.ts', 1);
  assert.equal(side.atIssue(clean, answer('a.ts', 1)), null);
  assert.equal(side.atIssue(answer('a.ts', 1, 'found'), answer('a.ts', 1, 'found')), 'at-definite');
  assert.equal(side.atIssue(answer('a.ts', 1, 'none'), answer('a.ts', 1, 'none')), 'at-definite');
  assert.equal(side.atIssue(answer('a.ts', 1, 'unknown', false, 'bad'), answer('a.ts', 1, 'unknown', false, 'bad')), 'at-error');
  assert.equal(side.atIssue(clean, answer('a.ts', 1, 'found')), 'at-transport');
  assert.equal(side.atIssue(answer('a.ts', 1, 'unknown', true), answer('a.ts', 1, 'unknown', true)), 'at-other');
});

control('at exact query set rejects dropped, doubled, reordered and foreign rows', () => {
  const tokens = ['a.ts:1', 'a.ts:2'];
  const rows = [answer('a.ts', 1), answer('a.ts', 2)];
  assert.deepEqual(side.parseAt(atDoc(rows), tokens), rows);
  for (const bad of [rows.slice(0, 1), [...rows, rows[1]], [rows[1], rows[0]], [answer('b.ts', 1), rows[1]]]) {
    stop('at-query-set', () => side.parseAt(atDoc(bad), tokens));
  }
  stop('at-query-set', () => side.parseAt(atDoc([{ ...rows[0], enclosing: [] }, rows[1]]), tokens));
});

control('line counts cover empty, LF-terminated and unterminated bytes', () => {
  assert.equal(side.lineCount(Buffer.alloc(0)), 1);
  assert.equal(side.lineCount(Buffer.from('a\n')), 1);
  assert.equal(side.lineCount(Buffer.from('a\nb')), 2);
});

control('ARG_MAX packing splits whole tokens and refuses an oversized token', () => {
  const file = 'a.ts', root = '/tmp/h4c';
  const fixed = ['reader', 'at', '-in-process', '-root', root];
  const ceiling = side.argCost(fixed, { PATH: '/usr/bin:/bin', LC_ALL: 'C' }) + 8192 + 45;
  const packed = side.packAt(file, Array.from({ length: 12 }, (_, i) => i + 1), root, true, ceiling, 'reader');
  assert.ok(packed.batches.length > 1);
  assert.deepEqual(packed.batches.flat(), Array.from({ length: 12 }, (_, i) => `a.ts:${i + 1}`));
  stop('arg-token', () => side.packAt('x'.repeat(40), [1], root, true, ceiling, 'reader'));
});

control('evidence population handles absent, zero, positive and not-run counts', () => {
  const rows = [base('accepted.ts', 'accepted', undefined, undefined), base('notrun.ts', 'not-run', 1, 0),
    base('refused.ts', 'refused', undefined, 0)];
  const selected = side.population(rows);
  assert.deepEqual(selected.map(item => item.row.path), ['notrun.ts', 'refused.ts']);
  const issues = {};
  selected.forEach(item => side.compareCounts(item, issues));
  assert.equal(issues['count-transport'], 2);
  assert.equal(issues['refused-count-zero'], 1);
});

control('standalone population counter prints one integer from the shared predicate', () => {
  const evidence = path.join(scratch, 'count-evidence.jsonl');
  fs.writeFileSync(evidence, [base('accepted.ts', 'accepted', undefined, undefined),
    base('notrun.ts', 'not-run', 1, 0), base('refused.ts', 'refused', undefined, 0)]
    .map(row => JSON.stringify(row) + '\n').join(''), { mode: 0o600, flag: 'wx' });
  const tool = path.join(__dirname, 'lx53b-side.cjs');
  const r = spawnSync(path.join(runtime, 'node.sh'), [tool, '--population-count', evidence],
    { encoding: 'utf8', env: { PATH: '/usr/bin:/bin', LC_ALL: 'C', FATHOM_LX54E_RUNTIME: runtime }, timeout: 30000 });
  assert.equal(r.status, 0, r.stderr);
  assert.equal(r.stdout, '2\n');
});

control('resource note requires both exact transport notes; count disagreements remain issues', () => {
  const exact = side.RESOURCE_NOTE;
  const both = side.population([base('a.ts', 'refused', 0, 0, [exact], [exact])])[0];
  assert.equal(both.setApart, true);
  const one = side.population([base('a.ts', 'refused', 0, 0, [exact], [])])[0];
  assert.equal(one.setApart, false);
  const typo = side.population([base('a.ts', 'refused', 0, 0, [exact + 'x'], [exact + 'x'])])[0];
  assert.equal(typo.setApart, false);
  const issues = {};
  side.compareCounts(side.population([base('a.ts', 'refused', 0, 1, [exact], [exact])])[0], issues);
  assert.equal(issues['count-transport'], 1);
});

control('find clean twin accepts unfit with skipped empty or null', () => {
  assert.equal(side.parseFind(findDoc(), 'a.ts'), null);
  assert.equal(side.parseFind(findDoc(undefined, null), 'a.ts'), null);
});

control('find classifies missing, wrong reason and per-file skip; tree stops and missing key fail closed', () => {
  assert.equal(side.parseFind(findDoc([]), 'a.ts'), 'find-missing');
  assert.equal(side.parseFind(findDoc([{ path: 'a.ts', reason: 'other' }]), 'a.ts'), 'find-reason');
  assert.equal(side.parseFind(findDoc(undefined, [{ path: 'a.ts', reason: 'not-regular' }]), 'a.ts'), 'find-skipped');
  stop('find-tree-stop', () => side.parseFind(findDoc(undefined, [{ path: '.', reason: 'read-error' }]), 'a.ts'));
  stop('find-tree-stop', () => side.parseFind(findDoc(undefined, [{ path: 'a.ts', reason: 'reader-unavailable' }]), 'a.ts'));
  stop('find-skipped-key', () => side.parseFind(JSON.stringify({ row: 'summary', unfit: [] }), 'a.ts'));
});

control('state precedence keeps issues FAIL ahead of an all-set-apart population', () => {
  assert.equal(side.stateFor({ 'count-transport': 1 }, 1, 1, 0), 'FAIL');
  assert.equal(side.stateFor({}, 0, 0, 0), 'not exercised');
  assert.equal(side.stateFor({}, 1, 1, 0), 'not exercised');
  assert.equal(side.stateFor({}, 1, 0, 1), 'PASS');
  assert.equal(side.stateFor({}, 1, 0, 0), 'FAIL');
});

control('digest input parser accepts only the two ordered named digests', () => {
  const text = `${'a'.repeat(64)}  campaign-evidence.jsonl\n${'b'.repeat(64)}  campaign-result.json\n`;
  assert.deepEqual(side.readEvidenceDigest(text), { evidence: 'a'.repeat(64), result: 'b'.repeat(64) });
  stop('evidence-digest-format', () => side.readEvidenceDigest(text.trimEnd()));
});

control('reader invocation rejects exit 2 and malformed output', () => {
  const fail = path.join(scratch, 'reader-exit-2.sh');
  fs.writeFileSync(fail, '#!/bin/sh\nexit 2\n', { mode: 0o700, flag: 'wx' });
  stop('reader-exit', () => side.runProcess(fail, ['at']));
  stop('at-output', () => side.parseAt('{', ['a.ts:1']));
});

control('runtime inventory and pinned real reader identity are unchanged', () => {
  const digest = side.verifyRuntime(runtime);
  assert.equal(digest, hash(fs.readFileSync(path.join(runtime, 'files.sha256'))));
  const st = fs.lstatSync(reader);
  assert.ok(st.isFile() && (st.mode & 0o111));
  assert.equal(hash(fs.readFileSync(reader)), '3146650af89b3e501c24a225cbb369c7655a52bb8313325926e7b9d1a153c691');
});

control('pinned reader reads flagged ts/mts/cts and clean control', () => {
  function invoke(args) {
    const r = spawnSync(reader, args, { encoding: 'utf8', env: { PATH: '/usr/bin:/bin', LC_ALL: 'C' }, timeout: 30000 });
    assert.equal(r.error, undefined);
    assert.ok([0, 1].includes(r.status), r.stderr);
    return { stdout: r.stdout, status: r.status };
  }
  for (const ext of ['ts', 'mts', 'cts']) {
    const root = path.join(scratch, `real-${ext}`);
    fs.mkdirSync(root, { mode: 0o700 });
    fs.writeFileSync(path.join(root, `sample.${ext}`), 'export const = ;\n', { mode: 0o600, flag: 'wx' });
    for (const extra of [['-in-process'], []]) {
      const out = invoke(['at', ...extra, '-root', root, `sample.${ext}:1`]);
      assert.equal(JSON.parse(out.stdout).queries[0].status, 'unknown');
      assert.equal(JSON.parse(out.stdout).queries[0].complete, false);
      assert.equal(JSON.parse(out.stdout).queries[0].error, '');
    }
    const summary = invoke(['find', '-root', root, '-dialect', 'typescript', '-max', '1', '*']);
    const doc = summary.stdout.trim().split('\n').map(JSON.parse).at(-1);
    assert.ok(doc.unfit.some(item => item.path === `sample.${ext}` && item.reason === 'unfit-syntax'));
    assert.deepEqual(doc.skipped, []);
  }
  const root = path.join(scratch, 'real-clean');
  fs.mkdirSync(root, { mode: 0o700 });
  fs.writeFileSync(path.join(root, 'clean.ts'), 'function cleanName() { return 1; }\n', { mode: 0o600, flag: 'wx' });
  const at = invoke(['at', '-root', root, 'clean.ts:1']);
  assert.equal(JSON.parse(at.stdout).queries[0].status, 'found');
  const found = invoke(['find', '-root', root, '-dialect', 'typescript', '-max', '1', '*']);
  const doc = found.stdout.trim().split('\n').map(JSON.parse).at(-1);
  assert.equal((doc.unfit || []).some(item => item.path === 'clean.ts'), false);
});

control('end-to-end authored fixture passes both transports and emits mode-0600 aggregate', () => {
  const fixture = makeRunFixture('real-reader-fixture');
  side.main(fixture.privateDir, controlledReader);
  assert.equal(fixture.sourceDir, path.join(fixture.privateDir, 'source'));
  const target = path.join(fixture.privateDir, 'lx53b-side.json');
  const st = fs.lstatSync(target);
  assert.ok(st.isFile());
  assert.equal(st.mode & 0o777, 0o600);
  const resultDoc = JSON.parse(fs.readFileSync(target, 'utf8'));
  assert.equal(resultDoc.state, 'PASS');
  assert.equal(resultDoc.population, 1);
  assert.equal(resultDoc.files_passed, 1);
  assert.deepEqual(resultDoc.issues, {});
});

control('missing evidence digest writes withheld without querying', () => {
  const privateDir = path.join(scratch, 'withheld-fixture');
  fs.mkdirSync(privateDir, { mode: 0o700 });
  side.main(privateDir, reader);
  const doc = JSON.parse(fs.readFileSync(path.join(privateDir, 'lx53b-side.json'), 'utf8'));
  assert.equal(doc.state, 'withheld');
  assert.equal(doc.population, 0);
});

control('HC-C9 rejects runtime, evidence/result, reader, and frozen-source mismatches at tool entry', () => {
  const originalRuntime = process.env.FATHOM_LX54E_RUNTIME;
  assertCleanRun('clean-runtime-twin');
  const badRuntime = makeRunFixture('bad-runtime');
  process.env.FATHOM_LX54E_RUNTIME = path.join(scratch, 'absent-runtime');
  stop('runtime-manifest', () => side.main(badRuntime.privateDir, controlledReader));
  assertNoSideState(badRuntime);
  process.env.FATHOM_LX54E_RUNTIME = originalRuntime;

  assertCleanRun('clean-evidence-twin');
  const changedEvidence = makeRunFixture('changed-evidence', { mutateEvidenceAfterDigest: true });
  stop('evidence-digest-mismatch', () => side.main(changedEvidence.privateDir, controlledReader));
  assertNoSideState(changedEvidence);
  assertCleanRun('clean-result-twin');
  const changedResult = makeRunFixture('changed-result', { mutateResultAfterDigest: true });
  stop('evidence-digest-mismatch', () => side.main(changedResult.privateDir, controlledReader));
  assertNoSideState(changedResult);
  assertCleanRun('clean-reader-twin');
  const wrongReader = makeRunFixture('wrong-reader', { readerSha: '0'.repeat(64) });
  stop('reader-digest', () => side.main(wrongReader.privateDir, controlledReader));
  assertNoSideState(wrongReader);
  assertCleanRun('clean-source-twin');
  const wrongFrozen = makeRunFixture('wrong-frozen', { rowDigest: '0'.repeat(64) });
  stop('source-digest', () => side.main(wrongFrozen.privateDir, controlledReader));
  assertNoSideState(wrongFrozen);
});

control('HC-C9 rejects altered/nonregular copies, preexisting output, and missing evidence', () => {
  const originalCopy = fs.copyFileSync;
  assertCleanRun('clean-copy-twin');
  const wrongCopy = makeRunFixture('wrong-copy');
  fs.copyFileSync = (...args) => { originalCopy(...args); fs.appendFileSync(args[1], 'x'); };
  try { stop('copy-digest', () => side.main(wrongCopy.privateDir, controlledReader)); }
  finally { fs.copyFileSync = originalCopy; }
  assertNoSideState(wrongCopy);

  assertCleanRun('clean-nonregular-twin');
  const nonregularCopy = makeRunFixture('nonregular-copy');
  fs.copyFileSync = (_source, target) => fs.symlinkSync(nonregularCopy.sourcePath, target);
  try { stop('copy-not-regular', () => side.main(nonregularCopy.privateDir, controlledReader)); }
  finally { fs.copyFileSync = originalCopy; }
  assertNoSideState(nonregularCopy);

  assertCleanRun('clean-target-twin');
  const existing = makeRunFixture('existing-target', { existingTarget: true });
  stop('private-target-exists', () => side.main(existing.privateDir, controlledReader));
  assert.equal(fs.readFileSync(path.join(existing.privateDir, 'lx53b-side.json'), 'utf8'), '{}\n');
  const missingEvidence = makeRunFixture('present-digest-missing-evidence', { missingEvidence: true });
  stop('evidence-missing', () => side.main(missingEvidence.privateDir, controlledReader));
  assertNoSideState(missingEvidence);
});

process.stdout.write(`H4c controls PASS (${passed} groups)\n`);
