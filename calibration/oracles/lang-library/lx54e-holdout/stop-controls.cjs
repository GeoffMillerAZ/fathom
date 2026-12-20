'use strict';

// T101-R2: an operational stop keeps the withheld LX-53c entry. A controlled reader exits 2 at its first
// B8 call, once during a campaign and once during a regrade of a clean campaign. Usage:
// stop-controls.cjs <runtime> <scratch-dir>
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');
const { lx53cWithheld } = require('./protocol.cjs');

const [runtime, scratch] = process.argv.slice(2);
if (!runtime || !scratch) throw Error('usage: stop-controls.cjs <runtime> <scratch-dir>');
const root = process.env.T184_STOP_FIXTURE_ROOT ? path.resolve(process.env.T184_STOP_FIXTURE_ROOT) : fs.mkdtempSync(path.join(path.resolve(scratch), 'lx54e-stop-'));
if(process.env.T184_STOP_FIXTURE_ROOT) {
  fs.rmSync(root,{recursive:true,force:true});
  fs.mkdirSync(root,{recursive:true});
}
process.on('exit', () => fs.rmSync(root, { recursive: true, force: true }));
const marker = { state: 'withheld', reason: 'T101' };
assert.deepEqual(lx53cWithheld(), marker);

// A synthetic subject with enough declarations for the comparison bars.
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
const git = (...args) => cp.execFileSync('git', ['-C', subject, ...args], { stdio: ['ignore', 'pipe', 'pipe'], env: process.env.T184_STOP_FIXTURE_ROOT ? {
  ...process.env, GIT_AUTHOR_DATE: '2000-01-01T00:00:00Z', GIT_COMMITTER_DATE: '2000-01-01T00:00:00Z',
} : process.env });
git('init', '-q');
git('add', '.');
git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'test fixture');
const manifest = path.join(root, 'manifest.json');
fs.writeFileSync(manifest, JSON.stringify({ subjects: [{ root: subject, commit: git('rev-parse', 'HEAD').toString().trim() }] }));

// The controlled reader: a complete, empty TypeScript envelope for every file, or exit 2 at call STOP_AT.
const bin = path.join(root, 'bin');
fs.mkdirSync(bin);
const reader = path.join(bin, 'reader');
fs.writeFileSync(reader, `#!/bin/sh
n=$(cat "$LX54E_STOP_COUNT" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$LX54E_STOP_COUNT"
[ "\${LX54E_STOP_AT:-0}" = "$n" ] && exit 2
shift; [ "$1" = -in-process ] && shift; shift 2
printf '{"schema_version":1,"files":['; sep=
for f; do printf '%s{"path":"%s","result":{"dialect":"typescript","symbols":[]}}' "$sep" "$f"; sep=,; done
printf ']}\\n'
`, { mode: 0o755 });
// The reader stamp check reads \`go version -m\`; the control answers it for the controlled reader.
const commit = 'a'.repeat(40);
fs.writeFileSync(path.join(bin, 'go'), `#!/bin/sh\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });
const readerIdentity = { commit, sha256: createHash('sha256').update(fs.readFileSync(reader)).digest('hex') };

const count = path.join(root, 'count');
const holdout = (mode, args, stopAt) => {
  fs.writeFileSync(count, '0');
  return cp.spawnSync(path.join(runtime, 'node.sh'), [path.join(__dirname, 'holdout.cjs'), mode, '--runtime', runtime, ...args], {
    encoding: 'utf8',
    env: { ...process.env, PATH: bin + path.delimiter + process.env.PATH, LX54E_STOP_COUNT: count, LX54E_STOP_AT: String(stopAt) },
  });
};
const calls = () => Number(fs.readFileSync(count, 'utf8').trim());
const json = file => JSON.parse(fs.readFileSync(file, 'utf8'));
const dry = name => {
  const dir = path.join(root, name);
  const result = holdout('dry', ['--manifest', manifest, '--private', dir], 0);
  assert.equal(result.status, 0, result.stderr);
  return { dir, receipt: json(path.join(dir, 'preflight.json')) };
};
const run = (cohort, stopAt) => holdout('run', ['--manifest', manifest, '--private', cohort.dir,
  '--reader', reader, '--commit', commit, '--seal', cohort.receipt.plan], stopAt);

// A clean campaign, to count the reader calls and to serve as the regrade's prior.
const clean = dry('clean');
const done = run(clean, 0);
assert.equal(done.status, 0, done.stderr);
const total = calls();
const cleanResult = json(path.join(clean.dir, 'campaign-result.json'));
assert.notEqual(cleanResult.state, 'operational-stop');
assert.deepEqual(cleanResult.bars.b8.lx53c, marker, 'a complete campaign carries the withheld entry');
assert.ok(total >= 4, 'the fixture reaches the reader for a comparison bar before B8');
const b8Call = total - 1; // B8 reads the small base in one batch: two calls, in-process then worker.

// 1. A campaign stop at the first B8 call: the earlier bars are kept, B8 holds only the withheld entry.
const stopped = dry('stopped');
assert.equal(fs.readFileSync(path.join(stopped.dir, 'private-plan.json'), 'utf8'),
  fs.readFileSync(path.join(clean.dir, 'private-plan.json'), 'utf8'), 'both dry stages freeze one plan');
const stop = run(stopped, b8Call);
assert.notEqual(stop.status, 0);
assert.match(stop.stderr, /the sole reader campaign stopped/);
assert.equal(calls(), b8Call);
const stopResult = json(path.join(stopped.dir, 'campaign-result.json'));
assert.equal(stopResult.state, 'operational-stop');
assert.deepEqual(Object.keys(stopResult),
  ['state', 'lx54eVerdict', 'shapeStates', 'reader', 'instrument', 'preflight', 'bars', 'wholeFileWithholds']);
assert.deepEqual(Object.keys(stopResult.bars), ['b2', 'b3', 'b5', 'b6', 'b8']);
assert.equal(JSON.stringify(stopResult.bars.b8), JSON.stringify({ lx53c: marker }), 'B8 on a stop holds the withheld entry and no figure');
assert.deepEqual(stopResult.reader, readerIdentity);
assert.equal(stopResult.preflight, stopped.receipt.plan);
assert.equal(stopResult.instrument, stopped.receipt.instrument);
assert.deepEqual(stopResult.wholeFileWithholds, { native: stopped.receipt.wholeFileWithholds, product: {}, unlisted: {} });
// The earlier bars are the clean campaign's bars before its campaign-wide resource guard annotated them.
for (const key of ['b2', 'b3', 'b5', 'b6']) {
  const { campaignResourceShare, campaignResourceGuard, campaignBaseFileResource, ...before } = cleanResult.bars[key];
  assert.equal(campaignResourceGuard, false);
  if (campaignBaseFileResource) assert.equal(campaignBaseFileResource.tripped, false);
  assert.equal(JSON.stringify(stopResult.bars[key]), JSON.stringify(before), key + ' is unchanged by the stop');
}
if (process.env.T184_CAMPAIGN_CAPTURE_DIR) {
  fs.mkdirSync(process.env.T184_CAMPAIGN_CAPTURE_DIR, { recursive: true });
  for (const [name, cohort] of [['clean', clean], ['stopped', stopped]]) {
    fs.copyFileSync(path.join(cohort.dir, 'campaign-result.json'),
      path.join(process.env.T184_CAMPAIGN_CAPTURE_DIR, name + '.json'));
    const plansDir = path.join(process.env.T184_CAMPAIGN_CAPTURE_DIR, 'plans');
    fs.mkdirSync(plansDir, { recursive: true });
    for (const suffix of ['private-plan.json', 'preflight.json']) {
      fs.copyFileSync(path.join(cohort.dir, suffix), path.join(plansDir, name + '.json.' + suffix));
    }
  }
}

// 2. A regrade of the clean campaign stops at its first B8 call: no bars but the withheld entry.
const regradeDir = path.join(root, 'regrade');
const regrade = holdout('regrade', ['--private', regradeDir, '--prior', clean.dir, '--reader', reader,
  '--commit', commit, '--repair-shapes', 'function'], b8Call);
assert.notEqual(regrade.status, 0);
assert.match(regrade.stderr, /spent cohort regrade stopped operationally/);
assert.equal(calls(), b8Call);
assert.equal(fs.readFileSync(path.join(regradeDir, 'regrade-result.json'), 'utf8'), JSON.stringify(
  { state: 'operational-stop', reader: readerIdentity, preflight: clean.receipt.plan, bars: { b8: { lx53c: marker } } }, null, 2) + '\n');

console.log('Campaign and regrade operational stops keep the withheld LX-53c entry; earlier bars unchanged.');
