'use strict';

// F194-R4 a, b and e: the dry stage's counted writes complete or stop, and the plan digest is read back.
// Usage: write-controls.cjs <runtime> <scratch-dir> [instrument-dir]
// The instrument dir defaults to this one. Given the instrument of an earlier commit, the control shows
// whether that instrument has the defect: it fails there if the writers return normally on a short write.
//
// The short-write case is a lane reconstruction of the foreman's limited-write.cjs (ESCALATE-148), which the
// lane did not have: the exact writer source of holdout.cjs, a regular file, and an operating-system file size
// limit of 1,024 bytes (RLIMIT_FSIZE through bash `ulimit -f 1`). Node ignores SIGXFSZ, so a write that crosses
// the limit returns a short count and the next write fails with EFBIG; the child checks that before it starts.
// From F209 the writer writes the frame of plan-reader.cjs one element at a time (copySpool copies a bar); an
// instrument with plan-reader.cjs is called with the sections form, an earlier one with its head and tail.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');
const sha = b => createHash('sha256').update(b).digest('hex');
const LIMIT = 1024;

function writers(instrument) {
  const src = fs.readFileSync(path.join(instrument, 'holdout.cjs'), 'utf8');
  const fn = name => {
    const at = src.indexOf('\nfunction ' + name + '(');
    if (at < 0) return '';
    const end = src.indexOf('\n}\n', at);
    assert.ok(end > at, 'unterminated ' + name);
    return src.slice(at, end + 3);
  };
  const plan = fn('writePlan');
  assert.ok(plan, 'holdout.cjs has no writePlan');
  const currentSpool = /^\s*writePair:\s*\(name, input\)\s*=>\s*(writeAll\(spool\[name\]\.fd,\s*Buffer\.from\(JSON\.stringify\(input\)\s*\+\s*'\\n'\)\)),?\s*$/m.exec(src);
  const legacySpool = /^\s*(fs\.writeSync\(spool\[bar\]\.fd,\s*JSON\.stringify\(input\)\s*\+\s*'\\n'\);)\s*$/m.exec(src);
  assert.ok(currentSpool || legacySpool, 'holdout.cjs has no supported pair writer');
  const framed = src.includes("require('./plan-reader.cjs')");
  const writeFrame = framed ? require(path.join(instrument, 'plan-reader.cjs')).writeFrame : undefined;
  const helpers = new Function('fs', 'createHash', 'writeFrame', fn('writeAll') + fn('readBack') + fn('copySpool') + plan +
    '\nreturn { writePlan, writeAll: typeof writeAll === "function" ? writeAll : null };')(fs, createHash, writeFrame);
  const spoolWrite = currentSpool
    ? new Function('writeAll', 'spool', 'name', 'input', 'return ' + currentSpool[1] + ';')
    : new Function('fs', 'spool', 'bar', 'input', 'return ' + legacySpool[1]);
  return { framed, checkedWrites: !!helpers.writeAll, ...helpers, spoolWrite: currentSpool
    ? (spool, bar, input) => spoolWrite(helpers.writeAll, spool, bar, input)
    : (spool, bar, input) => spoolWrite(fs, spool, bar, input) };
}

if (process.argv[2] === '--child') {
  const [, , , runtime, instrument, dir, which] = process.argv;
  const out = obj => process.stdout.write(JSON.stringify(obj) + '\n');
  const runtimeRoot = fs.realpathSync(runtime);
  const runtimeNode = fs.realpathSync(process.execPath);
  const libraryDir = fs.realpathSync(path.join(runtimeRoot, 'lib'));
  const libraryPath = fs.realpathSync(path.join(libraryDir, 'libsimdjson.33.dylib'));
  const launch = { runtimeRoot, runtimeNode, dyldLibraryPath: process.env.DYLD_LIBRARY_PATH,
    libraryPath, librarySha256: sha(fs.readFileSync(libraryPath)) };
  if (runtimeNode !== fs.realpathSync(path.join(runtimeRoot, 'bin/node')) || process.env.DYLD_LIBRARY_PATH !== libraryDir) {
    out({ setup: 'child did not start from the pinned runtime wrapper', launch });
    process.exit(3);
  }
  // The limit must be 1,024 bytes and a crossing write must return short, not kill the process.
  const probe = fs.openSync(path.join(dir, 'probe-' + which), 'wx');
  const n = fs.writeSync(probe, Buffer.alloc(2 * LIMIT));
  fs.closeSync(probe);
  if (n !== LIMIT) { out({ setup: 'limit is not ' + LIMIT + ' bytes: wrote ' + n, launch }); process.exit(3); }
    const { writePlan, spoolWrite, framed, checkedWrites } = writers(instrument);
  const file = path.join(dir, which === 'plan' ? 'private-plan.json' : '.pairs-b2');
  try {
    if (which === 'plan') {
      let plan, given;
      if (framed) {
        // Elements of a few bytes, then one base element of 1,504 bytes that crosses the limit.
        const { writeFrame } = require(path.join(instrument, 'plan-reader.cjs'));
        const sections = { version: 1, manifest: 'm', runtime: 'r', instrument: 'i', subjects: [], inputDigests: [], nativeFacts: [],
          bars: { b2: [], b3: [], b5: [], b6: [] }, base: ['a'.repeat(1502)], cappedShapes: { b2: [], b3: [], b5: [], b6: [], b8: [] } };
        given = 0;
        writeFrame(chunk => { given += Buffer.byteLength(chunk); }, sections);
        plan = writePlan(file, sections);
      } else {
        // Writes of 28, 10 and 1,515 bytes: only the last crosses the limit, as in ESCALATE-148.
        const head = '{"version":1';
        const tail = ',"base":"' + 'a'.repeat(1502) + '"';
        const facts = { forEach() {}, get() { throw Error('no facts'); } };
        plan = writePlan(file, head, facts, [], tail);
        given = 28 + 10 + 1515;
      }
      // The caller's next step writes the receipt with the digest it was given.
      fs.writeFileSync(path.join(dir, 'preflight.json'), JSON.stringify({ plan }) + '\n', { flag: 'wx' });
      const bytes = fs.readFileSync(file);
      out({ returned: true, digest: plan, fileSha256: sha(bytes), fileSize: bytes.length, given, launch });
    } else {
      const fd = fs.openSync(file, 'wx+', 0o600);
      const input = { a: { file: 'x' }, b: { file: 'y' }, pad: 'a'.repeat(1500) };
      spoolWrite({ b2: { fd } }, 'b2', input);
      fs.closeSync(fd);
      out({ returned: true, fileSize: fs.statSync(file).size, given: Buffer.byteLength(JSON.stringify(input) + '\n'), launch });
    }
  } catch (error) {
    out({ returned: false, error: String(error.message), launch });
    process.exit(1);
  }
  process.exit(0);
}

const [runtime, scratch, instrumentArg] = process.argv.slice(2);
if (!runtime || !scratch) throw Error('usage: write-controls.cjs <runtime> <scratch-dir> [instrument-dir]');
const instrument = path.resolve(instrumentArg || __dirname);
const checkedWrites = writers(instrument).checkedWrites;
const root = fs.mkdtempSync(path.join(path.resolve(scratch), 'lx54e-write-'));
process.on('exit', () => fs.rmSync(root, { recursive: true, force: true }));
const failures = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failures.push(what); };

// a and b: the short-write control on the plan writer and on the pair spool write.
for (const which of ['plan', 'spool']) {
  const dir = path.join(root, which);
  fs.mkdirSync(dir);
  const child = cp.spawnSync('bash', ['-c', 'ulimit -f 1 && exec "$0" "$@"', path.join(runtime, 'node.sh'), __filename, '--child', runtime, instrument, dir, which],
    { encoding: 'utf8' });
  const lines = child.stdout.trim().split('\n').filter(Boolean);
  const report = lines.length ? JSON.parse(lines.at(-1)) : {};
  assert.ok(!report.setup, report.setup || 'setup');
  assert.deepEqual(report.launch, {
    runtimeRoot: fs.realpathSync(runtime),
    runtimeNode: fs.realpathSync(path.join(runtime, 'bin/node')),
    dyldLibraryPath: fs.realpathSync(path.join(runtime, 'lib')),
    libraryPath: fs.realpathSync(path.join(runtime, 'lib/libsimdjson.33.dylib')),
    librarySha256: sha(fs.readFileSync(path.join(runtime, 'lib/libsimdjson.33.dylib'))),
  }, which + ': child ran through pinned runtime wrapper');
  assert.equal(child.signal, null, which + ': the child was killed by ' + child.signal);
  console.log(which + ': exit ' + child.status + ' ' + JSON.stringify(report));
  if (checkedWrites) {
    check(child.status !== 0 && report.returned === false && /EFBIG|short write/.test(report.error), which + ': a short write ends with the write error and a non-zero exit');
    if (which === 'plan') {
      check(!('digest' in report), 'plan: no digest is returned');
      check(!fs.existsSync(path.join(dir, 'preflight.json')), 'plan: no receipt is written');
      if (report.returned) check(report.digest === report.fileSha256, 'plan: the returned digest is the file\'s (' + report.fileSize + ' of ' + report.given + ' bytes)');
    } else if (report.returned) {
      check(report.fileSize === report.given, 'spool: the file holds every byte it was given (' + report.fileSize + ' of ' + report.given + ')');
    }
  } else {
    check(child.status === 0 && report.returned === true, which + ': the historical unchecked writer returns after the short write');
    if (which === 'plan') {
      check(report.fileSize < report.given, 'plan: historical writer leaves a short file (' + report.fileSize + ' of ' + report.given + ' bytes)');
      check(report.digest !== report.fileSha256, 'plan: returned digest differs from the short file bytes');
      check(fs.existsSync(path.join(dir, 'preflight.json')), 'plan: caller writes a receipt with the mismatched digest');
    } else {
      check(report.fileSize < report.given, 'spool: historical writer leaves a short spool (' + report.fileSize + ' of ' + report.given + ' bytes)');
    }
  }
}

// e: the read-back control belongs to the checked writer, not the historical F194 writer.
if (checkedWrites) {
// One byte of private-plan.json is flipped after the writer closes it.
const subject = path.join(root, 'subject');
fs.mkdirSync(subject);
fs.writeFileSync(path.join(subject, 'widgets.ts'), `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
}
export enum Color { Red, Green }
export function plain(a: number, b: number): number { return a + b; }
export const arrow = (x: number): number => x * 2;
export interface Shape { area(): number }
export type Id = string | number;
export let answer = 42;
`);
const git = (...args) => cp.execFileSync('git', ['-C', subject, ...args], { stdio: ['ignore', 'pipe', 'pipe'] });
git('init', '-q');
git('add', '.');
git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'test fixture');
const manifest = path.join(root, 'manifest.json');
fs.writeFileSync(manifest, JSON.stringify({ subjects: [{ root: subject, commit: git('rev-parse', 'HEAD').toString().trim() }] }));
const dry = (name, pre) => {
  const dir = path.join(root, name);
  const result = cp.spawnSync(path.join(runtime, 'node.sh'), [...pre, path.join(instrument, 'holdout.cjs'), 'dry',
    '--manifest', manifest, '--runtime', runtime, '--private', dir], { encoding: 'utf8' });
  return { dir, result };
};
const clean = dry('clean', []);
assert.equal(clean.result.status, 0, clean.result.stderr);
const cleanReceipt = JSON.parse(fs.readFileSync(path.join(clean.dir, 'preflight.json')));
check(cleanReceipt.plan === sha(fs.readFileSync(path.join(clean.dir, 'private-plan.json'))), 'e: unflipped, the receipt carries the plan file\'s digest');
const flipped = dry('flipped', ['--require', path.join(__dirname, 'flip-preload.cjs')]);
console.log('e: exit ' + flipped.result.status + ' ' + JSON.stringify(flipped.result.stderr.trim().split('\n')));
check(/flip-preload: flipped byte/.test(flipped.result.stderr), 'e: the preload flipped one byte after the writer closed the plan');
check(flipped.result.status !== 0 && /plan read-back differs from the bytes written/.test(flipped.result.stderr), 'e: the stage stops with the read-back error');
check(!fs.existsSync(path.join(flipped.dir, 'preflight.json')), 'e: no receipt is written');
check(fs.readdirSync(flipped.dir).filter(f => f.startsWith('.pairs-')).length === 4, 'e: no spool is removed');
} else {
  console.log('e: not applicable to historical F194 writer; no read-back check exists there');
}

if (failures.length) { console.log(failures.length + ' write control(s) failed'); process.exitCode = 1; }
else console.log('Counted writes complete or stop, and the plan digest is read back from the file.');
