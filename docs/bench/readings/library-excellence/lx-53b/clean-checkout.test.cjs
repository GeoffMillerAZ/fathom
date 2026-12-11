'use strict';

const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const test = require('node:test');

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { encoding: 'utf8', ...options });
  assert.equal(result.status, 0, result.stderr || result.stdout);
  return result.stdout.trim();
}

function writeJSON(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(value, null, 2) + '\n');
}

test('tracked prepare and measure launch normal pinned T66 assembly from an unrelated cwd', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'lx53b-clean-checkout-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.writeFileSync(path.join(root, 'go.mod'), 'module example.test/clean\n');
  const scriptDir = path.join(root, 'docs/bench/readings/library-excellence/lx-53b');
  fs.mkdirSync(scriptDir, { recursive: true });
  for (const name of ['measure.cjs', 'prepare.py', 'repo-root.cjs', 'root-name-kinds.cjs']) {
    fs.copyFileSync(path.join(__dirname, name), path.join(scriptDir, name));
  }

  const sourceRepo = path.join(root, 'fixture-source');
  fs.mkdirSync(path.join(sourceRepo, 'src'), { recursive: true });
  fs.writeFileSync(path.join(sourceRepo, 'src/index.ts'), 'export const sample = 1;\n');
  run('git', ['init', '-q', sourceRepo]);
  run('git', ['-C', sourceRepo, 'config', 'user.email', 'fixture@example.test']);
  run('git', ['-C', sourceRepo, 'config', 'user.name', 'Fixture']);
  run('git', ['-C', sourceRepo, 'add', '.']);
  run('git', ['-C', sourceRepo, 'commit', '-qm', 'fixture source']);
  const commit = run('git', ['-C', sourceRepo, 'rev-parse', 'HEAD']);
  const pathsHash = crypto.createHash('sha256').update('src/index.ts\0').digest('hex');
  const url = `file://${sourceRepo}`;
  const subject = { name: 'example/tiny', url, commit, prefixes: [], suffixes: ['.ts'], selectionSHA256: pathsHash };
  writeJSON(path.join(scriptDir, 'r2-primary-pins.json'), {
    typescript: '6.0.3',
    npmIntegrity: 'sha512-y2TvuxSZPDyQakkFRPZHKFm+KKVqIisdg9/CZwm9ftvKXLP8NRWj38/ODjNbr43SsoXqNuAisEf1GdCxqWcdBw==',
    subjects: [subject],
  });
  writeJSON(path.join(scriptDir, 'r2-lx6-pools.json'), { subjects: [subject] });
  writeJSON(path.join(scriptDir, 'r2-manifest.json'), { pools: [{
    label: 'LX-54/T66/tiny', dialect: 'typescript', sourceLayout: 'spent', sourceDir: 'fixture-spent',
    fileSet: 'spent-typescript', sourceURL: url, sourceCommit: commit, selectedFiles: 1,
    selectedPathDigest: pathsHash, registeredSelectionDigest: pathsHash,
  }] });

  const artifacts = path.join(root, 'workspace/_lane-artifacts/lx54e');
  const runtime = path.join(root, 'workspace/tmp/t76');
  const specializedSites = path.join(root, 'fixture-specialized-kind-sites.json');
  writeJSON(specializedSites, {
    sourceP4SHA256: '899cb16da639a9a06b5b3de60dfd6ae26e36bad2640a6887598efb9434a4eb51',
    sites: [],
  });
  const typescript = path.join(artifacts, 'tools/typescript');
  fs.mkdirSync(typescript, { recursive: true });
  fs.writeFileSync(path.join(typescript, 'index.js'), "const no=()=>false;module.exports={ScriptKind:{TS:1,TSX:2,JS:3,JSX:4},ScriptTarget:{Latest:99},createSourceFile:(file,text)=>({statements:[],parseDiagnostics:[],getLineAndCharacterOfPosition:()=>({line:0})}),forEachChild:()=>{},isMethodDeclaration:no,isMethodSignature:no,isGetAccessor:no,isSetAccessor:no,isConstructorDeclaration:no};\n");
  fs.writeFileSync(path.join(typescript, 'package.json'), JSON.stringify({ version: '6.0.3', main: 'index.js' }));
  fs.mkdirSync(runtime, { recursive: true });
  const reader = path.join(runtime, 'fathom-lang');
  fs.writeFileSync(reader, '#!/usr/bin/env node\nconst a=process.argv;const i=a.indexOf("-root");const root=a[i+1];const files=a.slice(i+2);process.stdout.write(JSON.stringify({files:files.map(p=>({path:p,result:{symbols:[],incomplete:false,skipped:false}}))}));\n');
  fs.chmodSync(reader, 0o755);
  const scanner = path.join(runtime, 'ts-errors');
  fs.writeFileSync(scanner, '#!/usr/bin/env python3\nimport json,sys\nfor line in sys.stdin:\n d,p=line.rstrip("\\n").split("\\t",1);print(json.dumps({"path":p,"issues":[],"bodies":[],"ownedMethods":[]}))\n');
  fs.chmodSync(scanner, 0o755);

  const env = { ...process.env, LX53B_ARTIFACTS_DIR: artifacts, LX53B_OUT_DIR: path.join(runtime, 'pools'), LX53B_RUNTIME_DIR: runtime, LX53B_SOURCE_REPO: sourceRepo, LX53B_SPECIALIZED_SITES: specializedSites, LX53B_FIXTURE_ONLY: '1', LX53B_FIXTURE_READER_COMMIT: commit };
  const python = spawnSync('python3', [path.join(scriptDir, 'prepare.py')], { cwd: os.tmpdir(), env, encoding: 'utf8' });
  assert.equal(python.status, 0, python.stderr || python.stdout);
  const measured = spawnSync(process.execPath, [path.join(scriptDir, 'measure.cjs')], { cwd: os.tmpdir(), env, encoding: 'utf8' });
  assert.equal(measured.status, 0, measured.stderr || measured.stdout);
  assert.match(measured.stdout, /LX-54\/T66\/tiny typescript: files=1 K1=0/);
  const report = JSON.parse(fs.readFileSync(path.join(runtime, 'pools/report.json'), 'utf8'));
  assert.equal(report.reports.length, 1);
  assert.equal(report.reports[0].label, 'LX-54/T66/tiny');
  assert.equal(report.reports[0].population, 1);
  assert.equal(report.reports[0].rows[0].sourceSHA256.length, 64);
  assert.equal(report.readerCommit, commit);
});
