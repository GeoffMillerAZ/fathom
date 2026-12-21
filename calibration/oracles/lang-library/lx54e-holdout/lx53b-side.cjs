'use strict';

// HC-D1 to HC-D10. Reads only a completed run's evidence/result and frozen base files.
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const { spawnSync } = require('node:child_process');
const pins = require('./runtime.json');

const RESOURCE_NOTE = "extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const ENV = Object.freeze({ PATH: '/usr/bin:/bin', LC_ALL: 'C' });
const RESERVE = 8192;
const TOKEN_CAP = 16384;
const sha = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const own = (obj, key) => Object.prototype.hasOwnProperty.call(obj, key);
const stop = code => { const e = new Error('typed stop'); e.stopCode = code; throw e; };

function canonical(value) {
  if (Array.isArray(value)) return value.map(canonical);
  if (value && typeof value === 'object') return Object.fromEntries(Object.keys(value).sort().map(k => [k, canonical(value[k])]));
  return value;
}
const equal = (a, b) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b));

function readRegular(file, stopCode) {
  let st;
  try { st = fs.lstatSync(file); } catch { stop(stopCode); }
  if (!st.isFile()) stop(stopCode);
  try { return fs.readFileSync(file); } catch { stop(stopCode); }
}

function verifyRuntime(runtimeDir) {
  if (!path.isAbsolute(runtimeDir)) stop('runtime-path');
  let dir, listing, expected;
  try {
    dir = fs.realpathSync(runtimeDir);
    listing = readRegular(path.join(dir, 'files.sha256'), 'runtime-manifest');
    expected = fs.readFileSync(path.join(__dirname, 'runtime-file-list.sha256'), 'utf8').trim();
  } catch { stop('runtime-manifest'); }
  if (sha(listing) !== expected) stop('runtime-manifest-digest');
  for (const line of listing.toString('utf8').trimEnd().split('\n')) {
    const m = /^([a-f0-9]{64})  ([-_a-zA-Z0-9./@]+)$/.exec(line);
    if (!m || m[2].startsWith('/') || m[2].split('/').includes('..')) stop('runtime-entry');
    let target;
    try { target = fs.realpathSync(path.join(dir, m[2])); } catch { stop('runtime-file'); }
    if (!target.startsWith(dir + path.sep) || sha(readRegular(target, 'runtime-file')) !== m[1]) stop('runtime-file-digest');
  }
  try {
    if (process.version !== pins.node.version || process.platform !== pins.node.platform || process.arch !== pins.node.arch ||
        fs.realpathSync(process.execPath) !== fs.realpathSync(path.join(dir, 'bin/node')) ||
        sha(readRegular(process.execPath, 'runtime-node')) !== pins.node.sha256 ||
        process.env.DYLD_LIBRARY_PATH !== path.join(dir, 'lib')) stop('runtime-node-identity');
  } catch { stop('runtime-node-identity'); }
  return sha(listing);
}

function readEvidenceDigest(text) {
  const m = /^([a-f0-9]{64})  campaign-evidence\.jsonl\n([a-f0-9]{64})  campaign-result\.json\n$/.exec(text);
  if (!m) stop('evidence-digest-format');
  return { evidence: m[1], result: m[2] };
}
function parseJson(bytes, code) {
  try { return JSON.parse(bytes.toString('utf8')); } catch { stop(code); }
}
function parseEvidence(bytes) {
  const rows = [];
  for (const line of bytes.toString('utf8').split('\n')) {
    if (!line) continue;
    rows.push(parseJson(Buffer.from(line), 'evidence-json'));
  }
  return rows;
}
function countOf(transport) {
  const v = transport?.syntaxErrorCount;
  if (!v || v.present === false) return 0;
  if (v.present !== true || !Number.isSafeInteger(v.value) || v.value < 0) stop('syntax-count');
  return v.value;
}
function countPresent(transport) { return transport?.syntaxErrorCount?.present === true; }
function hasResourceNote(transport) {
  return Array.isArray(transport?.notes) && transport.notes.includes(RESOURCE_NOTE);
}
function population(rows) {
  const selected = [], seen = new Set();
  for (const row of rows) {
    if (row?.kind !== 'base' || row.control === true) continue;
    if (typeof row.path !== 'string' || !row.path || path.basename(row.path) !== row.path || row.path === '.' || row.path === '..' ||
        !/^[A-Za-z0-9._-]+$/.test(row.path) || !/^[a-f0-9]{64}$/.test(row.digest)) stop('base-row');
    if (seen.has(row.path)) stop('duplicate-base');
    seen.add(row.path);
    const left = countOf(row.inProcess), right = countOf(row.worker);
    const probe = row.probe?.state;
    if (!['accepted', 'refused', 'not-run'].includes(probe)) stop('probe-state');
    if (!Array.isArray(row.declarations)) stop('base-declarations');
    if (probe === 'refused' || left > 0 || right > 0) {
      const item = { row, left, right, leftPresent: countPresent(row.inProcess), rightPresent: countPresent(row.worker), probe,
        setApart: hasResourceNote(row.inProcess) && hasResourceNote(row.worker) };
      selected.push(item);
    }
  }
  return selected;
}

function compareCounts(item, issues) {
  if (item.left !== item.right || item.leftPresent !== item.rightPresent) issues['count-transport'] = (issues['count-transport'] || 0) + 1;
  if (item.probe === 'refused' && (item.left <= 0 || item.right <= 0) && !item.setApart) {
    issues['refused-count-zero'] = (issues['refused-count-zero'] || 0) + 1;
  }
}
function lineCount(bytes) {
  let lf = 0;
  for (const byte of bytes) if (byte === 10) lf++;
  if (bytes.length === 0) return 1;
  return lf + (bytes[bytes.length - 1] === 10 ? 0 : 1);
}
function argCost(args, env) {
  const argvBytes = args.reduce((n, value) => n + Buffer.byteLength(value, 'utf8') + 1, 0);
  const envValues = Object.entries(env).map(([key, value]) => `${key}=${value}`);
  const envBytes = envValues.reduce((n, value) => n + Buffer.byteLength(value, 'utf8') + 1, 0);
  const pointerSlots = 8 * (args.length + 1 + envValues.length + 1);
  return argvBytes + envBytes + pointerSlots;
}
function argMax() {
  const r = spawnSync('/usr/bin/getconf', ['ARG_MAX'], { encoding: 'utf8', env: ENV, timeout: 5000 });
  const n = Number(String(r.stdout || '').trim());
  if (r.error || r.status !== 0 || !Number.isSafeInteger(n) || n <= RESERVE) stop('arg-max');
  return n;
}
function packAt(file, lines, root, inProcess, maximum, reader) {
  const fixed = ['at', ...(inProcess ? ['-in-process'] : []), '-root', root];
  const baseCost = argCost([reader, ...fixed], ENV);
  const tokenBudget = Math.min(TOKEN_CAP, maximum - RESERVE - baseCost);
  if (tokenBudget < 1) stop('arg-budget');
  const batches = [];
  let batch = [], used = 0;
  for (const line of lines) {
    const token = `${file}:${line}`;
    const cost = Buffer.byteLength(token, 'utf8') + 1 + 8;
    if (cost > tokenBudget) stop('arg-token');
    if (used + cost > tokenBudget && batch.length) { batches.push(batch); batch = []; used = 0; }
    batch.push(token); used += cost;
  }
  if (batch.length) batches.push(batch);
  return { fixed, batches, tokenBudget };
}
function runProcess(reader, args, timeout = 60000) {
  const result = spawnSync(reader, args, { encoding: 'utf8', env: ENV, timeout, maxBuffer: 64 * 1024 * 1024 });
  if (result.error || ![0, 1].includes(result.status)) stop('reader-exit');
  return { status: result.status, stdout: result.stdout };
}
function parseAt(stdout, tokens) {
  const doc = parseJson(Buffer.from(stdout), 'at-output');
  if (doc.schema_version !== 1 || !Array.isArray(doc.queries) || doc.queries.length !== tokens.length) stop('at-query-set');
  const answers = [];
  for (let i = 0; i < tokens.length; i++) {
    const split = tokens[i].lastIndexOf(':');
    if (split <= 0) stop('at-query-set');
    const file = tokens[i].slice(0, split), rawLine = tokens[i].slice(split + 1);
    const line = Number(rawLine), row = doc.queries[i];
    if (!row || row.path !== file || row.start !== line || row.end !== line ||
        !['found', 'none', 'unknown'].includes(row.status) || typeof row.complete !== 'boolean' ||
        typeof row.error !== 'string' || !Array.isArray(row.touched) || !(row.enclosing === null ||
        (typeof row.enclosing === 'object' && !Array.isArray(row.enclosing)))) stop('at-query-set');
    answers.push(row);
  }
  return answers;
}
function atIssue(a, b) {
  if (!equal(a, b)) return 'at-transport';
  if (a.status === 'found' || a.status === 'none') return 'at-definite';
  if (a.error !== '') return 'at-error';
  if (a.status !== 'unknown' || a.complete !== false) return 'at-other';
  return null;
}
function parseFind(stdout, basename) {
  const lines = stdout.split('\n').filter(Boolean);
  if (!lines.length) stop('find-output');
  const rows = lines.map(line => parseJson(Buffer.from(line), 'find-output'));
  const summaries = rows.filter(row => row.row === 'summary');
  if (summaries.length !== 1 || rows[rows.length - 1] !== summaries[0]) stop('find-summary');
  const summary = summaries[0];
  if (!own(summary, 'skipped') || !(summary.skipped === null || Array.isArray(summary.skipped))) stop('find-skipped-key');
  const skipped = summary.skipped || [];
  if (skipped.some(row => row.path === '.' || row.reason === 'reader-unavailable')) stop('find-tree-stop');
  if (skipped.some(row => row.path === basename)) return 'find-skipped';
  const unfit = summary.unfit || [];
  const found = unfit.find(row => row.path === basename);
  if (!found) return 'find-missing';
  if (found.reason !== 'unfit-syntax') return 'find-reason';
  if (skipped.length) return 'find-skipped';
  return null;
}
function stateFor(issues, populationCount, setApart, passed) {
  if (Object.values(issues).some(n => n > 0)) return 'FAIL';
  if (populationCount === setApart) return 'not exercised';
  return passed === populationCount - setApart ? 'PASS' : 'FAIL';
}
function writeNew(file, bytes) {
  let fd;
  try { fd = fs.openSync(file, 'wx', 0o600); fs.writeFileSync(fd, bytes); fs.fsyncSync(fd); }
  catch { if (fd !== undefined) fs.closeSync(fd); stop('private-output'); }
  fs.closeSync(fd);
}
function aggregateShape({ state, baseRowsRead = 0, populationCount = 0, probeRefused = 0, setApart = 0, filesPassed = 0,
  issues = {}, linesAsked = 0, atCallsPerTransport = 0, tool, reader = null, evidenceDigest = null, maxLine }) {
  return { state, base_rows_read: baseRowsRead, population: populationCount, probe_refused: probeRefused,
    set_apart: setApart, files_passed: filesPassed, issues, lines_asked: linesAsked,
    at_calls_per_transport: atCallsPerTransport, tool_sha256: tool,
    reader_commit: reader?.commit || null, reader_sha256: reader?.sha256 || null,
    evidence_sha256: evidenceDigest, max_line_count: maxLine?.lines || 0,
    max_line_at_calls_per_transport: maxLine?.calls || 0, max_line_find_reads: maxLine?.findReads || 0,
    max_line_product_reads: maxLine?.productReads || 0, max_query_token_bytes: maxLine?.tokenBudget || TOKEN_CAP,
    arg_max: maxLine?.argMax || 0 };
}
function main(privateArg, readerArg) {
  if (!path.isAbsolute(privateArg) || !path.isAbsolute(readerArg)) stop('absolute-arguments');
  const privateDir = path.resolve(privateArg), readerPath = path.resolve(readerArg);
  let privateStat;
  try { privateStat = fs.lstatSync(privateDir); } catch { stop('private-directory'); }
  if (!privateStat.isDirectory()) stop('private-directory');
  const target = path.join(privateDir, 'lx53b-side.json');
  try { fs.lstatSync(target); stop('private-target-exists'); } catch (e) { if (e.stopCode) throw e; }
  const toolSha = sha(readRegular(__filename, 'tool-read'));
  const digestPath = path.join(privateDir, 'campaign-evidence.sha256');
  let digestStat;
  try { digestStat = fs.lstatSync(digestPath); } catch {}
  if (!digestStat) {
    const summary = aggregateShape({ state: 'withheld', tool: toolSha });
    writeNew(target, Buffer.from(JSON.stringify({ ...summary, files: [] }) + '\n'));
    process.stdout.write(JSON.stringify(summary) + '\n');
    return;
  }
  if (!digestStat.isFile()) stop('evidence-digest-type');
  const digestRecord = readEvidenceDigest(readRegular(digestPath, 'evidence-digest-read').toString('utf8'));
  const evidenceBytes = readRegular(path.join(privateDir, 'campaign-evidence.jsonl'), 'evidence-missing');
  const resultBytes = readRegular(path.join(privateDir, 'campaign-result.json'), 'result-missing');
  if (sha(evidenceBytes) !== digestRecord.evidence || sha(resultBytes) !== digestRecord.result) stop('evidence-digest-mismatch');
  const runtimeDir = process.env.FATHOM_LX54E_RUNTIME;
  const runtimeDigest = verifyRuntime(runtimeDir || '');
  const result = parseJson(resultBytes, 'result-json');
  if (!['pass', 'fail', 'inconclusive'].includes(result.state)) stop('result-not-complete');
  if (!result.reader || !/^[0-9a-f]{40}$/.test(result.reader.commit || '') || !/^[0-9a-f]{64}$/.test(result.reader.sha256 || '')) stop('reader-record');
  const readerStat = fs.lstatSync(readerPath);
  if (!readerStat.isFile() || (readerStat.mode & 0o111) === 0) stop('reader-file');
  const readerBytes = readRegular(readerPath, 'reader-file');
  const reader = { commit: result.reader.commit, sha256: sha(readerBytes) };
  if (reader.sha256 !== result.reader.sha256) stop('reader-digest');
  const records = parseEvidence(evidenceBytes);
  const baseRows = records.filter(row => row?.kind === 'base' && row.control !== true);
  const selected = population(records);
  const issues = {};
  selected.forEach(item => compareCounts(item, issues));
  const setApartCount = selected.filter(item => item.setApart).length;
  const checkedSources = new Map();
  const sourceRoot = path.join(privateDir, 'source');
  for (const item of selected) {
    const sourcePath = path.join(sourceRoot, item.row.path);
    const source = readRegular(sourcePath, 'source-read');
    if (sha(source) !== item.row.digest) stop('source-digest');
    checkedSources.set(item.row.path, source);
  }
  let linesAsked = 0, callsPerTransport = 0, filesPassed = 0;
  let maxLine = { lines: 0, calls: 0, findReads: 1, productReads: 1, tokenBudget: TOKEN_CAP, argMax: 0 };
  const privateFiles = [];
  const allToQuery = selected.filter(item => !item.setApart);
  const maximum = argMax();
  for (const item of allToQuery) {
    const { row } = item, file = row.path, sourcePath = path.join(sourceRoot, file);
    const source = checkedSources.get(file);
    if (!source || sha(readRegular(sourcePath, 'source-read')) !== row.digest) stop('source-digest');
    const lines = Array.from({ length: lineCount(source) }, (_, i) => i + 1);
    const inPlan = packAt(file, lines, sourceRoot, true, maximum, readerPath);
    const workerPlan = packAt(file, lines, sourceRoot, false, maximum, readerPath);
    const inAnswers = [], workerAnswers = [];
    for (const batch of inPlan.batches) {
      inAnswers.push(...parseAt(runProcess(readerPath, [...inPlan.fixed, ...batch]).stdout, batch));
    }
    for (const batch of workerPlan.batches) {
      workerAnswers.push(...parseAt(runProcess(readerPath, [...workerPlan.fixed, ...batch]).stdout, batch));
    }
    if (inAnswers.length !== lines.length || workerAnswers.length !== lines.length) stop('at-output-count');
    const fileIssues = {};
    for (let i = 0; i < lines.length; i++) {
      const issue = atIssue(inAnswers[i], workerAnswers[i]);
      if (issue) fileIssues[issue] = (fileIssues[issue] || 0) + 1;
    }
    let copyIssue = null;
    const copyDir = path.join(privateDir, `lx53b-copy-${String(privateFiles.length + 1).padStart(6, '0')}`);
    try { fs.mkdirSync(copyDir, { mode: 0o700 }); } catch { stop('copy-directory'); }
    let copied;
    try {
      fs.copyFileSync(sourcePath, path.join(copyDir, file), fs.constants.COPYFILE_EXCL);
      const st = fs.lstatSync(path.join(copyDir, file));
      if (!st.isFile()) stop('copy-not-regular');
      copied = fs.readFileSync(path.join(copyDir, file));
    } catch (e) { if (e.stopCode) throw e; stop('copy-write'); }
    if (sha(copied) !== row.digest) stop('copy-digest');
    const findArgs = ['find', '-root', copyDir, '-dialect', 'typescript', '-max', '1', '*'];
    copyIssue = parseFind(runProcess(readerPath, findArgs).stdout, file);
    if (copyIssue) fileIssues[copyIssue] = (fileIssues[copyIssue] || 0) + 1;
    for (const [key, count] of Object.entries(fileIssues)) issues[key] = (issues[key] || 0) + count;
    if (Object.keys(fileIssues).length === 0) filesPassed++;
    privateFiles.push({ path: file, lines: lines.length, at_issues: Object.fromEntries(Object.entries(fileIssues).filter(([k]) => k.startsWith('at-'))),
      find_issue: copyIssue, passed: Object.keys(fileIssues).length === 0 });
    linesAsked += lines.length;
    callsPerTransport += inPlan.batches.length;
    const calls = Math.max(inPlan.batches.length, workerPlan.batches.length);
    if (lines.length > maxLine.lines) maxLine = { lines: lines.length, calls,
      findReads: 1, productReads: calls * 2 + 1, tokenBudget: Math.min(inPlan.tokenBudget, workerPlan.tokenBudget), argMax: maximum };
  }
  const probeRefused = selected.filter(item => item.probe === 'refused').length;
  const state = stateFor(issues, selected.length, setApartCount, filesPassed);
  const summary = aggregateShape({ state, baseRowsRead: baseRows.length, populationCount: selected.length,
    probeRefused, setApart: setApartCount, filesPassed, issues, linesAsked, atCallsPerTransport: callsPerTransport,
    tool: toolSha, reader, evidenceDigest: digestRecord.evidence, maxLine });
  const privateDoc = { ...summary, runtime_sha256: runtimeDigest, files: privateFiles };
  writeNew(target, Buffer.from(JSON.stringify(privateDoc) + '\n'));
  process.stdout.write(JSON.stringify(summary) + '\n');
}

if (require.main === module) {
  try {
    const args = process.argv.slice(2);
    if (args[0] === '--population-count') {
      if (args.length !== 2 || !path.isAbsolute(args[1])) stop('count-arguments');
      const rows = parseEvidence(readRegular(args[1], 'count-evidence').toString('utf8'));
      process.stdout.write(String(population(rows).length) + '\n');
    } else {
      if (args.length !== 2) stop('arguments');
      main(args[0], args[1]);
    }
  } catch (error) {
    process.stderr.write(`lx53b-side: ${error.stopCode || 'typed-stop'}\n`);
    process.exitCode = 2;
  }
}

module.exports = { RESOURCE_NOTE, population, compareCounts, lineCount, argCost, packAt, parseAt, atIssue, parseFind, stateFor,
  readRegular, readEvidenceDigest, parseEvidence, verifyRuntime, runProcess, main };
