'use strict';

// F208-R6 a and F209-R6 a and b, outside the instrument's files. Usage:
//   parity-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> <real-reader>
// a2: graded-result parity on plans each commit seals itself. A synthetic subject goes through dry, run,
//     regrade, a second dry and a carry run at each commit, read by the real product through a wrapper that
//     makes matching, mismatching, missing, duplicate-span, resource-refused, unexpected and transport-mismatched
//     outputs from fixed file names. Every output file must be byte-equal after only each commit's instrument
//     digest, plan digest, the digests of files that hold them, and the directories are replaced by placeholders
//     (F209-R6 d). The findings file is compared byte for byte (R6 b). Mutants that keep one hit per span or
//     change the findings indent must fail it.
// R6 a: span trimming is struck. The case: a refused file arrives in a later batch than its partner, the
//     partner is not refused and holds a third symbol at a referenced span and a symbol at a span no pair
//     references. gradePairs here and at the earlier commit give the same stat and findings; the plan's
//     original trimming rule, as a mutant, does not.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const { createHash } = require('node:crypto');
const { isDeepStrictEqual } = require('node:util');

const [runtime, scratch, earlierArg, realArg, readerEarlierArg] = process.argv.slice(2);
if (!runtime || !scratch || !earlierArg || !realArg) throw Error('usage: parity-controls.cjs <runtime> <scratch-dir> <earlier-instrument-dir> <real-reader>');
const here = __dirname, earlier = path.resolve(earlierArg), real = path.resolve(realArg);
const readerEarlier = path.resolve(readerEarlierArg || earlierArg);
fs.accessSync(real, fs.constants.X_OK);
const root = fs.mkdtempSync(path.join(path.resolve(scratch), 'lx54e-parity-'));
process.on('exit', () => fs.rmSync(root, { recursive: true, force: true }));
const sha = b => createHash('sha256').update(b).digest('hex');
const json = f => JSON.parse(fs.readFileSync(f));
const instrumentFiles = ['holdout.cjs', 'selection.cjs', 'native.cjs', 'pairs.cjs', 'mutations.cjs', 'grade.cjs', 'protocol.cjs', 'skip.cjs'];
const instrumentDigest = dir => sha(Buffer.concat([...instrumentFiles,
  ...(fs.existsSync(path.join(dir, 'plan-reader.cjs')) ? ['plan-reader.cjs'] : [])]
  .map(file => fs.readFileSync(path.join(dir, file)))));
const failures = [];
const check = (ok, what) => { console.log((ok ? 'ok   ' : 'FAIL ') + what); if (!ok) failures.push(what); };
const resourceReason = "the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const node = path.join(runtime, 'node.sh');

function mutant(name, base, edits) {
  const dir = path.join(root, 'mutant-' + name);
  fs.cpSync(base, dir, { recursive: true });
  for (const [file, from, to] of edits) {
    const target = path.join(dir, file), text = fs.readFileSync(target, 'utf8');
    assert.equal(text.split(from).length, 2, 'mutant ' + name + ': the edit site is not found exactly once');
    fs.writeFileSync(target, text.replace(from, to));
  }
  return dir;
}

// ---- a2 fixture ----
const subject = path.join(root, 'subject');
fs.mkdirSync(subject);
fs.writeFileSync(path.join(subject, 'widgets.ts'), `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
  shrink(n: number): number { return this.size - n; }
  reset(): void { this.size = 1; }
}
export enum Color { Red, Green, Blue }
export function plain(a: number, b: number): number { return a + b; }
export function other(a: string): string { return a; }
export function third(a: boolean): boolean { return !a; }
export const arrow = (x: number): number => x * 2;
export const twice = (x: number): number => x + x;
export interface Shape { area(): number }
export type Id = string | number;
export let answer = 42;
`);
fs.writeFileSync(path.join(subject, 'shapes.ts'), `export class Square {
  constructor(private side: number) {}
  area(): number { return this.side * this.side; }
  perimeter(): number { return 4 * this.side; }
}
export class Circle {
  radius = 2;
  area(): number { return 3 * this.radius * this.radius; }
}
export function total(items: number[]): number { return items.reduce((a, b) => a + b, 0); }
export enum Kind { Square, Circle }
export type Pair = [number, number];
export interface Named { name: string }
export const label = (n: Named): string => n.name;
export var legacy = 'x';
`);
fs.writeFileSync(path.join(subject, 'ambient.ts'), 'declare const ambientProbe: string;\nexport function overload(a: string): string;\nexport function overload(a: any) { return a; }\n');
const git = (...args) => cp.execFileSync('git', ['-C', subject, ...args], { stdio: ['ignore', 'pipe', 'pipe'] });
git('init', '-q');
git('add', '.');
git('-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid', 'commit', '-qm', 'test fixture');
const manifest = path.join(root, 'manifest.json');
fs.writeFileSync(manifest, JSON.stringify({ subjects: [{ root: subject, commit: git('rev-parse', 'HEAD').toString().trim() }] }));

const bin = path.join(root, 'bin'), tmp = path.join(root, 'tmp');
fs.mkdirSync(bin);
fs.mkdirSync(tmp);
const filter = path.join(root, 'filter.cjs');
// The perturbation of each file is fixed by a digest of its name, the same at both commits.
fs.writeFileSync(filter, `'use strict';
const fs = require('node:fs');
const { createHash } = require('node:crypto');
const [file, mode] = process.argv.slice(2);
const envelope = JSON.parse(fs.readFileSync(file));
const reason = ${JSON.stringify(resourceReason)};
for (const row of envelope.files || []) {
  const symbols = row.result?.symbols;
  if (row.path === 'source-0-2.ts' && mode === 'in') {
    row.result = { dialect: 'typescript', skipped: 'generated' };
    continue;
  }
  if (row.path === 'source-0-1.ts' && mode === 'worker') {
    row.result = { dialect: 'typescript', incomplete: true, symbols: [] };
    continue;
  }
  if (!Array.isArray(symbols) || !symbols.length) continue;
  const h = createHash('sha256').update(row.path).digest()[0] % 13;
  const at = symbols.findIndex(symbol => symbol.node && symbol.body_fingerprint);
  if (at < 0) continue;
  const first = symbols[at];
  if (h === 1) symbols.push(structuredClone(first));
  else if (h === 2) {
    row.result.incomplete = true;
    row.result.notes = ['extractor error: ' + reason];
  }
  else if (h === 3) symbols.push({ ...structuredClone(first), name: 'zz', node: { ...first.node, start_byte: first.node.start_byte + 1, end_byte: first.node.end_byte + 1 } });
  else if (h === 4) first.body_fingerprint = 'v1:sha256:' + '0'.repeat(64);
  else if (h === 5) symbols.splice(at, 1);
  else if (h === 6) symbols.push(structuredClone(first), structuredClone(first), { ...structuredClone(first), node: { ...first.node, start_byte: 900000, end_byte: 900010 } });
  else if (h === 7 && mode === 'in') first.name = first.name + 'X';
}
process.stdout.write(JSON.stringify(envelope) + '\\n');
`);
const reader = path.join(bin, 'reader');
fs.writeFileSync(reader, `#!/bin/sh
out="${tmp}/out.$$"
"${real}" "$@" > "$out"; st=$?
mode=worker; [ "$2" = -in-process ] && mode=in
"${node}" "${filter}" "$out" "$mode" || st=3
rm -f "$out"
exit $st
`, { mode: 0o755 });
const commit = 'b'.repeat(40);
fs.writeFileSync(path.join(bin, 'go'), `#!/bin/sh\nprintf '\\tbuild\\tvcs.revision=${commit}\\n\\tbuild\\tvcs.modified=false\\n'\n`, { mode: 0o755 });

function holdout(inst, mode, args) {
  const r = cp.spawnSync(node, [path.join(inst, 'holdout.cjs'), mode, '--runtime', runtime, ...args],
    { encoding: 'utf8', env: { ...process.env, PATH: bin + path.delimiter + process.env.PATH } });
  return r;
}
function sequence(label, inst) {
  const dir = path.join(root, label);
  fs.mkdirSync(dir);
  const d1 = path.join(dir, 'd1'), r1 = path.join(dir, 'r1'), d2 = path.join(dir, 'd2');
  const steps = [];
  const step = (name, r, okExit = [0]) => {
    steps.push(name + ':' + r.status);
    const log = [d1, d2].map(d => path.join(d, 'private-error.log')).filter(f => fs.existsSync(f)).map(f => fs.readFileSync(f, 'utf8').split('\n').slice(0, 3).join(' | '));
    assert.ok(okExit.includes(r.status), label + ' ' + name + ' exit ' + r.status + ': ' + r.stderr + log.join('; '));
  };
  step('dry', holdout(inst, 'dry', ['--manifest', manifest, '--private', d1]));
  const seal = json(path.join(d1, 'preflight.json')).plan;
  step('run', holdout(inst, 'run', ['--manifest', manifest, '--private', d1, '--reader', reader, '--commit', commit, '--seal', seal]));
  step('regrade', holdout(inst, 'regrade', ['--private', r1, '--prior', d1, '--reader', reader, '--commit', commit, '--repair-shapes', 'function']));
  step('dry2', holdout(inst, 'dry', ['--manifest', manifest, '--private', d2]));
  const seal2 = json(path.join(d2, 'preflight.json')).plan;
  const carry = holdout(inst, 'run', ['--manifest', manifest, '--private', d2, '--reader', reader, '--commit', commit, '--seal', seal2,
    '--carry', path.join(r1, 'identity-check.json')]);
  step('carry', carry);
  const instrument = json(path.join(d1, 'preflight.json')).instrument;
  const masks = [[instrument, '<INSTRUMENT>'], [seal, '<PLAN>'], [seal2, '<PLAN2>'],
    [sha(fs.readFileSync(path.join(d1, 'preflight.json'))), '<D1-RECEIPT>'], [sha(fs.readFileSync(path.join(d1, 'campaign-result.json'))), '<D1-RESULT>'],
    [sha(fs.readFileSync(path.join(r1, 'regrade-result.json'))), '<R1-RESULT>'], [sha(fs.readFileSync(path.join(d2, 'preflight.json'))), '<D2-RECEIPT>'],
    [d1, '<D1>'], [r1, '<R1>'], [d2, '<D2>']];
  return { label, dir, d1, d2, r1, masks, steps, seal, findings: json(path.join(d1, 'private-findings.json')), result: json(path.join(d1, 'campaign-result.json')),
    carried: json(path.join(d2, 'campaign-result.json')),
    carryEvidence: ['campaign-evidence.jsonl','campaign-evidence.sha256'].some(name => fs.existsSync(path.join(d2, name))) };
}
function fieldDiff(a,b,prefix='') {
  if (a && b && typeof a==='object' && typeof b==='object' && !Array.isArray(a) && !Array.isArray(b)) {
    return [...new Set([...Object.keys(a),...Object.keys(b)])].flatMap(key=>fieldDiff(a[key],b[key],prefix?prefix+'.'+key:key));
  }
  return JSON.stringify(a)===JSON.stringify(b)?[]:[prefix];
}
function campaignOutputs(label, inst, control, args=[], gradeOverride=null) {
  const dir=path.join(root,'t184-'+label);
  const captures=path.join(dir,'campaign-results');
  const scratch=path.join(dir,'scratch');
  fs.mkdirSync(captures,{recursive:true});
  fs.mkdirSync(scratch,{recursive:true});
  let controlDir=inst;
  if(gradeOverride) {
    controlDir=path.join(dir,'instrument');
    fs.cpSync(inst,controlDir,{recursive:true});
    fs.copyFileSync(path.join(gradeOverride,'grade.cjs'),path.join(controlDir,'grade.cjs'));
  }
  const r=cp.spawnSync(node,[path.join(controlDir,control),...args],{encoding:'utf8',env:{...process.env,
    FATHOM_LX54E_RUNTIME:runtime,T184_CAMPAIGN_CAPTURE_DIR:captures,
  }});
  assert.equal(r.status,0,label+' '+control+' exit '+r.status+': '+r.stderr);
  return {label,captures,controlDir,files:walk(captures).filter(file=>!file.startsWith('plans/'))};
}
function compareCampaignOutputs(before,after,label) {
  check(JSON.stringify(before.files.map(f=>path.basename(f)).sort())===JSON.stringify(after.files.map(f=>path.basename(f)).sort()),
    label+': paired campaign-result receipt sets match');
  const outputs=[];
  for(const file of before.files) {
    const name=path.basename(file), a=json(path.join(before.captures,name)), b=json(path.join(after.captures,name));
    const changes=fieldDiff(a,b);
    const unexpected=changes.filter(p=>p!=='instrument'&&p!=='preflight'&&
      !p.startsWith('bars.b8.unlistedWholeFileWithholds.')&&!p.startsWith('wholeFileWithholds.unlisted.'));
    console.log('  T184 '+label+' '+name+' actual changed fields: '+(changes.length?changes.join(', '):'(none)'));
    outputs.push({name,changes,unexpected});
  }
  for(const file of before.files) {
    const name=path.basename(file), beforePlanPath=path.join(before.captures,'plans',name+'.private-plan.json');
    const afterPlanPath=path.join(after.captures,'plans',name+'.private-plan.json');
    const beforeReceiptPath=path.join(before.captures,'plans',name+'.preflight.json');
    const afterReceiptPath=path.join(after.captures,'plans',name+'.preflight.json');
    const hasSealedEvidence=[beforePlanPath,afterPlanPath,beforeReceiptPath,afterReceiptPath].every(fs.existsSync);
    const beforeResult=json(path.join(before.captures,name)),afterResult=json(path.join(after.captures,name));
    const preflightChanged=beforeResult.preflight!==afterResult.preflight;
    check(hasSealedEvidence||!preflightChanged,label+' '+name+': changed preflight always has both sealed plans and receipts');
    if(!hasSealedEvidence) continue;
    const beforeBytes=fs.readFileSync(beforePlanPath),afterBytes=fs.readFileSync(afterPlanPath);
    const beforePlan=JSON.parse(beforeBytes),afterPlan=JSON.parse(afterBytes);
    const beforeReceipt=json(beforeReceiptPath),afterReceipt=json(afterReceiptPath);
    const beforeHash=sha(beforeBytes),afterHash=sha(afterBytes);
    check(beforeReceipt.plan===beforeHash&&afterReceipt.plan===afterHash,
      label+' '+name+': preflight seal equals each raw plan SHA-256');
    check(beforeResult.preflight===beforeHash&&afterResult.preflight===afterHash,
      label+' '+name+': result preflight equals its raw plan SHA-256');
    console.log('  T186 '+label+' '+name+' plan-before='+beforeHash+' preflight-before='+beforeReceipt.plan+
      ' plan-after='+afterHash+' preflight-after='+afterReceipt.plan);
    if(preflightChanged) {
      const b=structuredClone(beforePlan),a=structuredClone(afterPlan);
      delete b.instrument; delete a.instrument;
      const planChanges=fieldDiff(b,a);
      console.log('  T186 '+label+' '+name+' parsed plan differences except instrument: '+(planChanges.length?planChanges.join(', '):'(none)'));
      check(isDeepStrictEqual(b,a),label+' '+name+': parsed sealed plans match except instrument');
      check(beforePlan.instrument===instrumentDigest(before.controlDir)&&afterPlan.instrument===instrumentDigest(after.controlDir),
        label+' '+name+': each plan instrument equals its sealing tree digest');
    }
  }
  const unexpected=outputs.flatMap(x=>x.unexpected.map(p=>x.name+':'+p));
  check(unexpected.length===0,label+': every actual result difference is instrument/preflight binding or the two unlisted census maps'+
    (unexpected.length?' ('+unexpected.join('; ')+')':''));
  return outputs;
}
function compareReaderControlOutputs() {
  const captures=path.join(root,'reader-control-captures');
  fs.mkdirSync(captures,{recursive:true});
  const reader=path.join(here,'reader-controls.cjs');
  const r2Baseline=path.join(root,'t184-r2-reader-baseline');
  fs.cpSync(earlier,r2Baseline,{recursive:true});
  fs.copyFileSync(reader,path.join(r2Baseline,'reader-controls.cjs'));
  fs.copyFileSync(path.join(here,'change-preload.cjs'),path.join(r2Baseline,'change-preload.cjs'));
  check(instrumentDigest(r2Baseline)==='141118fee827a6eb5154511515e07cd25676511b5afb5561efdabf40a5c28be3',
    'reader-control T184 baseline is the a3b951d8e sealing instrument');
  const readerScratch=path.join(root,'reader-control-scratch');
  fs.mkdirSync(readerScratch,{recursive:true});
  const expected=[
    ['readerControls.deeperCases','deeper:element key order'],
    ['readerControls.deeperCases','deeper:white space inside an element'],
    ['readerControls.deeperCases','deeper:an escape spelling inside an element'],
    ['readerControls.deeperCases','deeper:a repeated key inside an element'],
    ['stopInRun.bars','run'],['stopInRun.base','run'],['stopInRun.nativeFacts','run'],
    ['stopInRegrade','clean-run'],['stopInRegrade','regrade'],
    ['stopInCarry','clean-run'],['stopInCarry','clean-regrade'],['stopInCarry','carry-run'],
    ['captureInCarry','clean-run'],['captureInCarry','clean-regrade'],['captureInCarry','carry-run'],
    ['captureInRegrade','clean-run'],['captureInRegrade','regrade'],
  ].map(([control,stage])=>control+'/'+stage);
  for(const [tag,script] of [['baseline',path.join(r2Baseline,'reader-controls.cjs')],['repair',reader]]) {
    const side=path.join(captures,tag); fs.mkdirSync(side);
    const r=cp.spawnSync(node,[script,runtime,readerScratch,readerEarlier],{encoding:'utf8',env:{...process.env,
      FATHOM_LX54E_RUNTIME:runtime,T188_CAPTURE_DIR:side}});
    fs.writeFileSync(path.join(root,'reader-controls-'+tag+'.stdout'),r.stdout||'');
    fs.writeFileSync(path.join(root,'reader-controls-'+tag+'.stderr'),r.stderr||'');
    check(r.status===0,'reader-controls.cjs '+tag+' campaign fixtures complete ('+r.status+')');
  }
  const loadSide=tag=>{
    const dir=path.join(captures,tag), inventory=json(path.join(dir,'inventory.json'));
    const keys=inventory.records.map(r=>r.control+'/'+r.stage);
    check(isDeepStrictEqual(keys,expected),'reader-control '+tag+': exact ordered 17-key inventory');
    check(new Set(keys).size===keys.length,'reader-control '+tag+': no duplicate control-stage keys');
    const result=new Map();
    for(const record of inventory.records) {
      const key=record.control+'/'+record.stage, base=path.join(dir,record.control,record.stage);
      const plan=fs.readFileSync(path.join(base,'private-plan.json'));
      const receipt=json(path.join(base,'preflight.json'));
      const output=record.resultPresent?json(path.join(base,record.resultName)):null;
      result.set(key,{record,plan,receipt,output,base});
    }
    return result;
  };
  const before=loadSide('baseline'),after=loadSide('repair');
  const controlNames=['readerControls.deeperCases','stopInRun.bars','stopInRun.base','stopInRun.nativeFacts',
    'stopInRegrade','stopInCarry','captureInCarry','captureInRegrade'];
  const absenceAssertions={
    'stopInCarry/carry-run':'prior base in a carry: 0 product calls and no campaign-started',
  };
  const validate=(left,right)=>{
    const errors=[];
    const report=(key,message)=>errors.push('reader-control '+key+': '+message);
    const leftKeys=[...left.keys()],rightKeys=[...right.keys()];
    for(const key of expected) {
      if(!left.has(key)) report(key,'missing from baseline inventory');
      if(!right.has(key)) report(key,'missing from candidate inventory');
    }
    for(const key of leftKeys) if(!expected.includes(key)) report(key,'unexpected baseline inventory key');
    for(const key of rightKeys) if(!expected.includes(key)) report(key,'unexpected candidate inventory key');
    const present=new Map();
    for(const key of expected) {
      const a=left.get(key),b=right.get(key);
      if(!a||!b) continue;
      if(a.record.resultPresent!==b.record.resultPresent) { report(key,'result presence differs between sides'); continue; }
      if(!a.record.resultPresent&&!b.record.resultPresent) {
        const cited=absenceAssertions[key];
        if(!cited||a.record.absenceAssertion!==cited||b.record.absenceAssertion!==cited)
          report(key,'both absent without the control assertion: '+(cited||'(none defined)'));
        continue;
      }
      present.set(a.record.control,(present.get(a.record.control)||0)+1);
      const changes=fieldDiff(a.output,b.output);
      const unexpected=changes.filter(p=>p!=='instrument'&&p!=='preflight'&&
        !p.startsWith('bars.b8.unlistedWholeFileWithholds.')&&!p.startsWith('wholeFileWithholds.unlisted.'));
      for(const field of unexpected) report(key,'unexpected result field '+field);
      const hashA=sha(a.plan),hashB=sha(b.plan);
      if(a.receipt.plan!==hashA||a.output.preflight!==hashA) report(key,'baseline receipt/result do not bind captured seal-time plan');
      if(b.receipt.plan!==hashB||b.output.preflight!==hashB) report(key,'candidate receipt/result do not bind captured seal-time plan');
      const parsedA=JSON.parse(a.plan),parsedB=JSON.parse(b.plan),withoutA=structuredClone(parsedA),withoutB=structuredClone(parsedB);
      delete withoutA.instrument; delete withoutB.instrument;
      if(!isDeepStrictEqual(withoutA,withoutB)) report(key,'captured parsed plans differ beyond instrument');
      if(parsedA.instrument!==instrumentDigest(r2Baseline)||parsedB.instrument!==instrumentDigest(here))
        report(key,'plan instrument does not match sealing tree digest');
    }
    for(const control of controlNames) if(!(present.get(control)>0)) report(control,'no present result pair for control');
    return errors;
  };
  const comparatorExitStatus=errors=>errors.length===0?0:1;
  const emit=(label,errors)=>{
    const status=comparatorExitStatus(errors);
    check(status===0,label+(errors.length?' ('+errors.join('; ')+')':''));
    return status;
  };
  const untouched=validate(before,after);
  emit('T188 untouched captures pass',untouched);
  for(const key of expected) {
    const oneLeft=new Map(before), oneRight=new Map(after); oneRight.delete(key);
    const errors=validate(oneLeft,oneRight);
    check(comparatorExitStatus(errors)===1&&errors.some(e=>e.includes(key)&&e.includes('missing from candidate inventory')),
      'T193 self-test a: comparator exit 1 for one-sided missing key; names '+key);
  }
  {
    const left=new Map(before),right=new Map(after),key=expected.find(k=>left.get(k)?.record.resultPresent);
    left.delete(key); right.delete(key);
    const errors=validate(left,right);
    check(comparatorExitStatus(errors)===1&&errors.some(e=>e.includes(key)&&e.includes('missing from baseline inventory'))&&
      errors.some(e=>e.includes(key)&&e.includes('missing from candidate inventory')),
      'T193 self-test b: comparator exit 1 for unexplained two-sided missing key; names '+key);
  }
  {
    const errors=validate(new Map(),new Map());
    check(comparatorExitStatus(errors)===1&&errors.some(e=>e.includes('missing from baseline inventory'))&&
      errors.some(e=>e.includes('missing from candidate inventory')),
      'T193 self-test c: comparator exit 1 for empty inventories');
  }
  {
    const left=new Map(before),right=new Map(after),key=expected.find(k=>left.get(k)?.record.resultPresent);
    const changed={...right.get(key),output:structuredClone(right.get(key).output)};
    changed.output.__t193UnexpectedField='changed'; right.set(key,changed);
    const errors=validate(left,right);
    check(comparatorExitStatus(errors)===1&&errors.some(e=>e.includes(key)&&e.includes('unexpected result field __t193UnexpectedField')),
      'T193 self-test d: comparator exit 1 for disallowed field; names __t193UnexpectedField');
  }
  check(untouched.length===0,'T193 self-test e: untouched captures pass');
  for(const key of expected) {
    const a=before.get(key),b=after.get(key),label='reader-control '+key;
    if(!a||!b) continue;
    check(a.record.resultPresent===b.record.resultPresent,label+': result presence is symmetric');
    if(!a.record.resultPresent&&!b.record.resultPresent) {
      console.log('  T188 '+label+': no result by design; assertion is "'+a.record.absenceAssertion+'"');
      continue;
    }
    const changes=fieldDiff(a.output,b.output);
    console.log('  T188 '+label+' fields: '+(changes.length?changes.join(', '):'(none)'));
    const hashA=sha(a.plan),hashB=sha(b.plan);
    console.log('  T188 '+label+' seal sha256 baseline='+hashA+' candidate='+hashB);
  }
}
function candidateRegradeCarry(label, inst, prior) {
  const dir = path.join(root, label), r1 = path.join(dir, 'r1'), d2 = path.join(dir, 'd2');
  fs.mkdirSync(dir);
  fs.cpSync(prior.d1, path.join(dir, 'd1'), { recursive: true });
  const runStep = (name, result) => {
    assert.equal(result.status, 0, label + ' ' + name + ' exit ' + result.status + ': ' + result.stderr);
    return result;
  };
  runStep('regrade', holdout(inst, 'regrade', ['--private', r1, '--prior', prior.d1, '--reader', reader, '--commit', commit, '--repair-shapes', 'function']));
  runStep('dry2', holdout(inst, 'dry', ['--manifest', manifest, '--private', d2]));
  const seal = json(path.join(d2, 'preflight.json')).plan;
  runStep('carry', holdout(inst, 'run', ['--manifest', manifest, '--private', d2, '--reader', reader, '--commit', commit,
    '--seal', seal, '--carry', path.join(r1, 'identity-check.json')]));
  const d1Receipt = json(path.join(prior.d1, 'preflight.json'));
  const d1Result = fs.readFileSync(path.join(prior.d1, 'campaign-result.json'));
  const r1Result = fs.readFileSync(path.join(r1, 'regrade-result.json'));
  const d2Receipt = fs.readFileSync(path.join(d2, 'preflight.json'));
  const d2Result = fs.readFileSync(path.join(d2, 'campaign-result.json'));
  const masks = [
    [d1Receipt.instrument, '<INSTRUMENT>'], [json(path.join(d2, 'preflight.json')).instrument, '<INSTRUMENT>'],
    [d1Receipt.plan, '<PLAN>'], [seal, '<PLAN>'],
    [sha(fs.readFileSync(path.join(prior.d1, 'preflight.json'))), '<D1-RECEIPT>'], [sha(d1Result), '<D1-RESULT>'],
    [sha(r1Result), '<R1-RESULT>'], [sha(d2Receipt), '<D2-RECEIPT>'], [sha(d2Result), '<D2-RESULT>'],
    [prior.d1, '<D1>'], [r1, '<R1>'], [d2, '<D2>'],
  ];
  return { label, dir, d1: path.join(dir, 'd1'), r1, d2, masks };
}
function walk(dir, rel = '') {
  const out = [];
  for (const name of fs.readdirSync(path.join(dir, rel)).sort()) {
    const r = rel ? rel + '/' + name : name;
    if (fs.lstatSync(path.join(dir, r)).isDirectory()) out.push(...walk(dir, r)); else out.push(r);
  }
  return out;
}
function masked(run, file) {
  let text = fs.readFileSync(path.join(run.dir, file)).toString('latin1');
  for (const [value, mark] of run.masks) text = text.split(value).join(mark);
  return text;
}
function scanJSON(text) {
  let at = 0;
  const whitespace = () => { while (/[\t\n\r ]/.test(text[at] || '')) at++; };
  const string = () => {
    const start = at++;
    let escaped = false;
    while (at < text.length) {
      const c = text[at++];
      if (escaped) escaped = false;
      else if (c === '\\') escaped = true;
      else if (c === '"') return { type: 'string', start, end: at, value: JSON.parse(text.slice(start, at)) };
    }
    throw Error('unterminated JSON string');
  };
  const value = () => {
    whitespace();
    if (text[at] === '"') return string();
    if (text[at] === '{') {
      const node = { type: 'object', start: at++, members: [] };
      whitespace();
      while (text[at] !== '}') {
        whitespace();
        const key = string(); whitespace();
        if (text[at++] !== ':') throw Error('invalid JSON object');
        const child = value();
        node.members.push({ key: key.value, keyStart: key.start, value: child });
        whitespace();
        if (text[at] === ',') { at++; whitespace(); continue; }
        if (text[at] !== '}') throw Error('invalid JSON object separator');
      }
      node.end = ++at;
      return node;
    }
    if (text[at] === '[') {
      const node = { type: 'array', start: at++, items: [] };
      whitespace();
      while (text[at] !== ']') {
        node.items.push(value()); whitespace();
        if (text[at] === ',') { at++; whitespace(); continue; }
        if (text[at] !== ']') throw Error('invalid JSON array separator');
      }
      node.end = ++at;
      return node;
    }
    const start = at;
    while (at < text.length && !/[\s,}\]]/.test(text[at])) at++;
    if (at === start) throw Error('invalid JSON value');
    const raw = text.slice(start, at);
    return { type: 'primitive', start, end: at, value: JSON.parse(raw) };
  };
  const root = value(); whitespace();
  if (at !== text.length) throw Error('trailing JSON bytes');
  return root;
}
function childOf(node, key) { return node?.type === 'object' ? node.members.find(member => member.key === key)?.value : undefined; }
function parityEdits(text, file) {
  const root = scanJSON(text), edits = [];
  const walk = node => {
    if (node?.type === 'object') {
      const keys = new Set(node.members.map(member => member.key));
      if (keys.has('a') && keys.has('b') && keys.has('base')) {
        const index = node.members.findIndex(member => member.key === 'base');
        const before = node.members[index - 1];
        const after = node.members[index + 1];
        if (before) edits.push([before.value.end, node.members[index].value.end, '']);
        else if (after) edits.push([node.members[index].keyStart, after.keyStart, '']);
        else edits.push([node.members[index].keyStart, node.members[index].value.end, '']);
      }
      for (const member of node.members) walk(member.value);
    } else if (node?.type === 'array') for (const item of node.items) walk(item);
  };
  walk(root);
  if (file.endsWith('/campaign-result.json') || file.endsWith('/regrade-result.json')) {
    for (const bar of ['b2', 'b3', 'b5', 'b6']) {
      const digest = childOf(childOf(childOf(childOf(root, 'bars'), bar), 'frozenPopulation'), 'sha256');
      if (digest?.type === 'string' && /^[a-f0-9]{64}$/.test(digest.value)) {
        edits.push([digest.start + 1, digest.end - 1, '<FROZEN-' + bar + '>']);
      }
    }
  }
  return edits;
}
function normalize(text, file) {
  if (!/\.(?:json|jsonl)$/.test(file) || file.endsWith('.jsonl')) return text;
  let edits;
  try { edits = parityEdits(text, file); } catch { return text; }
  for (const [start, end, value] of edits.sort((a, b) => b[0] - a[0])) text = text.slice(0, start) + value + text.slice(end);
  if (file.endsWith('/campaign-result.json') || file.endsWith('/regrade-result.json')) {
    const result = JSON.parse(text);
    result.instrument = '<INSTRUMENT>';
    result.wholeFileWithholds = '<T184-WHOLE-FILE-WITHHOLDS>';
    const b8 = result.bars?.b8;
    if (b8) {
      b8.withheldFiles = '<T184-B8-WITHHELD-FILES>';
      b8.wholeFileControls = '<T184-B8-WHOLE-FILE-CONTROLS>';
      b8.unlistedWholeFileWithholds = '<T184-B8-UNLISTED-WHOLE-FILE-WITHHOLDS>';
    }
    text = JSON.stringify(result);
  }
  return text;
}
const t184Before={instrument:'before',state:'pass',cell:'PASS',shapeStates:{function:'PASS'},bars:{b8:{issues:{},resourceGuard:false,withheldFiles:{},wholeFileControls:{},unlistedWholeFileWithholds:{}}},wholeFileWithholds:{native:{},product:{},unlisted:{}}};
const t184After=structuredClone(t184Before);
t184After.instrument='after';
t184After.bars.b8.withheldFiles={'skip:generated':1};
t184After.bars.b8.wholeFileControls={generated:1};
t184After.bars.b8.unlistedWholeFileWithholds={generated:1,'unlisted:incomplete':1};
t184After.wholeFileWithholds={native:{},product:{'skip:generated':1},unlisted:{generated:1,'unlisted:incomplete':1}};
check(normalize(JSON.stringify(t184Before),'d1/campaign-result.json')===normalize(JSON.stringify(t184After),'d1/campaign-result.json'),
  'T184 R2 d masks only instrument and the four named whole-file census fields');
t184After.cell='FAIL';
check(normalize(JSON.stringify(t184Before),'d1/campaign-result.json')!==normalize(JSON.stringify(t184After),'d1/campaign-result.json'),
  'T184 R2 d rejects a changed cell verdict');
function compare(a, b, sink, { allowedNew = [], allowedChanged = [
  'd1/campaign-result.json','d2/campaign-result.json','r1/regrade-result.json',
] } = {}) {
  const fa = walk(a.dir), fb = walk(b.dir);
  const left = new Set(fa), right = new Set(fb);
  const onlyA = fa.filter(file => !right.has(file)), onlyB = fb.filter(file => !left.has(file));
  sink(onlyA.length === 0 && JSON.stringify(onlyB) === JSON.stringify(allowedNew), a.label + ' and ' + b.label + ': added files match the allowed list' +
    (onlyA.length || onlyB.length ? ' (earlier-only: ' + onlyA.join(', ') + '; repair-only: ' + onlyB.join(', ') + ')' : ''));
  const common = fa.filter(f => right.has(f));
  const rawDiffer = common.filter(f => masked(a, f) !== masked(b, f));
  console.log('  output-delta inventory ' + a.label + ' -> ' + b.label + ': ' +
    (onlyB.length ? onlyB.map(f => f + ' [run-only evidence]').join('; ') : 'no added files') +
    (rawDiffer.length ? '; ' + rawDiffer.map(f => f + ' [base key, frozen-population or bound identity digest]').join('; ') : '; no changed common files'));
  sink(JSON.stringify(rawDiffer) === JSON.stringify(allowedChanged), a.label + ' and ' + b.label + ': changed files are limited to result records with T184 census fields');
  const differ = common.filter(f => normalize(masked(a, f), f) !== normalize(masked(b, f), f));
  sink(differ.length === 0, a.label + ' and ' + b.label + ': every file byte-equal after the placeholders' + (differ.length ? ' (differ: ' + differ.join(', ') + ')' : ''));
  if (differ.length) {
    const file = differ[0], x = normalize(masked(a, file), file), y = normalize(masked(b, file), file);
    let at = 0; while (at < x.length && at < y.length && x[at] === y[at]) at++;
    console.log('  byte difference in ' + file + ' at ' + at + ': ' + JSON.stringify(x.slice(Math.max(0, at - 50), at + 80)) + ' vs ' + JSON.stringify(y.slice(Math.max(0, at - 50), at + 80)));
  }
  return differ;
}

console.log('== a2: graded results on plans each commit seals itself');
{
  const left = JSON.stringify({ bars: { b2: { frozenPopulation: { sha256: 'a'.repeat(64) } }, b8: { frozenPopulation: { sha256: 'c'.repeat(64) } } } }, null, 2);
  const b2 = left.replace('a'.repeat(64), 'b'.repeat(64));
  const b8 = left.replace('c'.repeat(64), 'd'.repeat(64));
  check(normalize(left, 'd1/campaign-result.json') === normalize(b2, 'd1/campaign-result.json'),
    'R5 substitution masks only a named pair-bar frozen-population digest');
  check(normalize(left, 'd1/campaign-result.json') !== normalize(b8, 'd1/campaign-result.json'),
    'R5 byte comparator leaves the B8 frozen-population digest visible');
}
const before = sequence('earlier', earlier), after = sequence('repair', here);
console.log('  steps ' + before.steps.join(' ') + ' | ' + after.steps.join(' '));
function checkSealedPlan(label, planPath, receiptPath, result, tree) {
  const bytes=fs.readFileSync(planPath),plan=JSON.parse(bytes),receipt=json(receiptPath),planHash=sha(bytes),treeHash=instrumentDigest(tree);
  console.log('  T186 '+label+' plan sha256='+planHash+' receipt.plan='+receipt.plan+' result.preflight='+result.preflight+
    ' plan.instrument='+plan.instrument+' tree.instrument='+treeHash);
  check(receipt.plan===planHash,label+': receipt seal equals raw private-plan SHA-256');
  check(result.preflight===planHash,label+': result preflight equals raw private-plan SHA-256');
  check(receipt.instrument===treeHash&&plan.instrument===treeHash,label+': plan and receipt instrument equal sealing tree digest');
  return plan;
}
function compareSealedPlans(label,beforePlan,afterPlan) {
  const b=structuredClone(beforePlan),a=structuredClone(afterPlan); delete b.instrument; delete a.instrument;
  const changes=fieldDiff(b,a);
  console.log('  T186 '+label+' parsed plan differences except instrument: '+(changes.length?changes.join(', '):'(none)'));
  check(isDeepStrictEqual(b,a),label+': parsed plans match in every key/value except instrument');
}
const beforeD1Plan=checkSealedPlan('main d1 before',path.join(before.d1,'private-plan.json'),path.join(before.d1,'preflight.json'),before.result,earlier);
const afterD1Plan=checkSealedPlan('main d1 after',path.join(after.d1,'private-plan.json'),path.join(after.d1,'preflight.json'),after.result,here);
compareSealedPlans('main d1',beforeD1Plan,afterD1Plan);
const beforeD2Plan=checkSealedPlan('main d2 before',path.join(before.d2,'private-plan.json'),path.join(before.d2,'preflight.json'),before.carried,earlier);
const afterD2Plan=checkSealedPlan('main d2 after',path.join(after.d2,'private-plan.json'),path.join(after.d2,'preflight.json'),after.carried,here);
compareSealedPlans('main d2',beforeD2Plan,afterD2Plan);
const beforeRegrade=json(path.join(before.r1,'regrade-result.json'));
const afterRegrade=json(path.join(after.r1,'regrade-result.json'));
check(beforeRegrade.preflight===sha(fs.readFileSync(path.join(before.d1,'private-plan.json')))&&
  afterRegrade.preflight===sha(fs.readFileSync(path.join(after.d1,'private-plan.json'))),
  'main r1 regrade preflight reuses its own d1 sealed-plan hash on both trees');
for(const [label,a,b] of [['d1/campaign-result.json',before.result,after.result],['d2/campaign-result.json',before.carried,after.carried],
  ['r1/regrade-result.json',beforeRegrade,afterRegrade]]) {
  console.log('  T184 actual changed fields '+label+': '+fieldDiff(a,b).join(', '));
}
const b8Census=after.result.bars.b8.unlistedWholeFileWithholds;
check((b8Census.generated||0)===1&&(b8Census['unlisted:incomplete']||0)===1,
  'T184 synthetic campaign counts one reader-only skip and one reader-only incomplete file');
for(const key of ['issues','resourceGuard','shapeStates','state','cell']) {
  check(JSON.stringify(before.result[key])===JSON.stringify(after.result[key]),'T184 campaign field unchanged: '+key);
}
const errors = {};
for (const entry of after.findings) { const key = entry.error || (entry.extra ? 'extra' : entry.nativeRefused ? 'native-refused' : 'other'); errors[key] = (errors[key] || 0) + 1; }
console.log('  findings ' + after.findings.length + ' entries ' + JSON.stringify(errors));
console.log('  result ' + after.result.state + ' cell ' + after.result.cell + ', b8 resource files ' + Object.keys(after.result.bars.b8.resourceFiles).length +
  ', carry identity ' + after.carried.identityCarryVerified);
check(['duplicate-span', 'resource-refusal-excluded', 'unexpected-fingerprint', 'wrong-body', 'missing-span', 'transport-mismatch'].every(e => after.findings.some(f => f.error === e)),
  'the outputs reach duplicate-span, resource refusal, unexpected, wrong-body, missing-span and transport-mismatch');
check(after.result.state !== 'operational-stop' && after.carried.identityCarryVerified === true, 'the run completes and the carry proof verifies at the repair');
check(after.carryEvidence === false, 'the carry run writes no campaign evidence or evidence digest');
const differ = compare(before, after, check);
for (const f of differ.slice(0, 3)) {
  const x = masked(before, f), y = masked(after, f);
  let i = 0; while (i < x.length && x[i] === y[i]) i++;
  console.log('  first difference in ' + f + ' at ' + i + ': ' + JSON.stringify(x.slice(Math.max(0, i - 80), i + 80)) + ' vs ' + JSON.stringify(y.slice(Math.max(0, i - 80), i + 80)));
}
const t152Before=campaignOutputs('t152-before',here,'t152-controls.cjs',[],earlier);
const t152After=campaignOutputs('t152-after',here,'t152-controls.cjs');
compareCampaignOutputs(t152Before,t152After,'t152-controls.cjs');
const stopBefore=campaignOutputs('stop-before',here,'stop-controls.cjs',[runtime,path.join(root,'t184-stop-before','scratch')],earlier);
const stopAfter=campaignOutputs('stop-after',here,'stop-controls.cjs',[runtime,path.join(root,'t184-stop-after','scratch')]);
compareCampaignOutputs(stopBefore,stopAfter,'stop-controls.cjs');
compareReaderControlOutputs();
console.log('== C11: main plan/run regraded and carried by the candidate');
const candidateCarry = candidateRegradeCarry('candidate-from-main-plan', here, before);
const crossChecks = [];
const crossDiffer = compare(before, candidateCarry, (ok, what) => crossChecks.push([ok, what]), {
  allowedNew: [],
  allowedChanged: ['d2/campaign-result.json','r1/regrade-result.json'],
});
check(crossChecks.every(([ok]) => ok), 'C11 main-plan regrade/carry outputs match after the exact placeholders' +
  (crossChecks.filter(([ok]) => !ok).map(([,what]) => ' (' + what + ')').join('')));
check(candidateCarry.carryEvidence === undefined &&
  !fs.existsSync(path.join(candidateCarry.r1, 'campaign-evidence.jsonl')) &&
  !fs.existsSync(path.join(candidateCarry.r1, 'campaign-evidence.sha256')) &&
  !fs.existsSync(path.join(candidateCarry.d2, 'campaign-evidence.jsonl')) &&
  !fs.existsSync(path.join(candidateCarry.d2, 'campaign-evidence.sha256')),
  'C11 candidate regrade and carry write neither evidence file');
const mutantRegradeInstrument = path.join(root, 'mutant-regrade-writes-evidence');
fs.cpSync(here, mutantRegradeInstrument, { recursive: true });
const mutantGradeFile = path.join(mutantRegradeInstrument, 'grade.cjs');
const mutantGradeText = fs.readFileSync(mutantGradeFile, 'utf8');
const regradeStart = `function runRegrade(args,runtimeDigest,instrument) {\n  fs.mkdirSync(args.private,{mode:0o700});`;
assert.equal(mutantGradeText.split(regradeStart).length, 2);
fs.writeFileSync(mutantGradeFile, mutantGradeText.replace(regradeStart,
  regradeStart + `\n  fs.writeFileSync(path.join(args.private,'campaign-evidence.jsonl'),'mutant evidence\\n',{flag:'wx',mode:0o600});\n  fs.writeFileSync(path.join(args.private,'campaign-evidence.sha256'),'mutant digest\\n',{flag:'wx',mode:0o600});`));
const mutantRegradeRoot = path.join(root, 'mutant-regrade-output'), mutantR1 = path.join(mutantRegradeRoot, 'r1');
fs.mkdirSync(mutantRegradeRoot);
fs.cpSync(before.d1, path.join(mutantRegradeRoot, 'd1'), { recursive: true });
fs.cpSync(candidateCarry.d2, path.join(mutantRegradeRoot, 'd2'), { recursive: true });
const mutantRegradeResult = holdout(mutantRegradeInstrument, 'regrade', ['--private', mutantR1, '--prior', before.d1,
  '--reader', reader, '--commit', commit, '--repair-shapes', 'function']);
assert.equal(mutantRegradeResult.status, 0, mutantRegradeResult.stderr);
assert.equal(fs.existsSync(path.join(mutantR1, 'campaign-evidence.jsonl')), true);
assert.equal(fs.existsSync(path.join(mutantR1, 'campaign-evidence.sha256')), true);
const mutantInstrumentDigest = sha(Buffer.concat(instrumentFiles.map(file => fs.readFileSync(path.join(mutantRegradeInstrument, file)))));
const mutantMasks = candidateCarry.masks.filter(([value]) => value !== candidateCarry.r1);
mutantMasks.push([mutantInstrumentDigest, '<INSTRUMENT>'], [mutantR1, '<R1>']);
const mutantRegradeRun = { ...candidateCarry, label: 'mutant-regrade-write', dir: mutantRegradeRoot,
  d1: path.join(mutantRegradeRoot, 'd1'), r1: mutantR1, d2: path.join(mutantRegradeRoot, 'd2'), masks: mutantMasks };
const regradeWriteChecks = [];
compare(before, mutantRegradeRun, (ok, what) => regradeWriteChecks.push([ok, what]), {
  allowedNew: [], allowedChanged: ['d2/campaign-result.json','r1/regrade-result.json'],
});
check(regradeWriteChecks.some(([ok, what]) => !ok && what.includes('added files match the allowed list') &&
  what.includes('r1/campaign-evidence.jsonl') && what.includes('r1/campaign-evidence.sha256')),
  'C11 rejects the named regrade-writes-evidence mutant');
const oneHit = mutant('one-hit', here, [['grade.cjs', '    entries.push(s);\n    bySpan.set(key,entries);',
  '    if(!entries.length) entries.push(s);\n    bySpan.set(key,entries);']]);
const indent = mutant('indent', here, [['grade.cjs', "text.replace(/\\n/g,'\\n  ')", "text.replace(/\\n/g,'\\n   ')"]]);
const b8OutputDir = path.join(root, 'mutant-b8-output');
fs.cpSync(after.dir, b8OutputDir, { recursive: true });
const b8ResultFile = path.join(b8OutputDir, 'd1', 'campaign-result.json');
const b8ResultText = fs.readFileSync(b8ResultFile, 'utf8');
const b8Digest = after.result.bars.b8.frozenPopulation.sha256;
assert.equal(b8ResultText.split(b8Digest).length, 2, 'B8 population digest has one serialized site');
fs.writeFileSync(b8ResultFile, b8ResultText.replace(b8Digest, '0'.repeat(64)));
const b8Run = { ...after, label: 'b8-only', dir: b8OutputDir };
const b8Comparisons = [];
compare(before, b8Run, (ok, what) => b8Comparisons.push([ok, what]));
check(b8Comparisons.some(([ok, what]) => !ok && what.includes('every file byte-equal') && what.includes('d1/campaign-result.json')),
  'a B8-only frozen-population digest mutation fails byte parity');
for (const [name, dir] of [['one hit per span', oneHit], ['the findings indent', indent]]) {
  const run = sequence('mutant-' + path.basename(dir), dir);
  const lines = [];
  compare(before, run, (ok, what) => lines.push([ok, what]));
  const failed = lines.filter(([ok]) => !ok);
  check(failed.length > 0, 'a2 on the mutant that changes ' + name + ' fails (' + (failed[0]?.[1] || '-').slice(0, 160) + ')');
}

console.log('== R6 a: span trimming struck; the refused-partner case');
{
  const caseDir = path.join(root, 'r6a');
  fs.mkdirSync(caseDir);
  const fp = c => 'v1:sha256:' + c.repeat(64);
  const side = (file, start) => ({ file, shape: 'function', bodyless: false, span: { start_byte: start, end_byte: start + 10 }, wireName: 'f' + start,
    kinds: ['function'], native: { body: fp('a'), signature: fp('b'), context: fp('c') } });
  const symbol = (s, start = s.span.start_byte) => ({ node: { start_byte: start, end_byte: start + 10 }, name: s.wireName, kind: 'function',
    body_fingerprint: fp('a'), signature_fingerprint: fp('b'), context: fp('c') });
  const pair = (a, b) => ({ a, b, expect: { body: 'equal', signature: 'equal', context: 'equal' }, changedSpan: false });
  const A = side('source-0-0.ts', 10), R = side('source-0-1.ts', 30);
  const fillers = Array.from({ length: 31 }, (_, i) => side('variant-' + i + '.ts', 50 + i * 20));
  const pairs = [pair(A, fillers[0])];
  for (let i = 1; i < 31; i += 2) pairs.push(pair(fillers[i], fillers[i + 1]));
  pairs.push(pair({ ...R }, { ...A }));
  const outputs = {};
  // The partner A: three symbols at its referenced span and one at a span no pair references.
  outputs[A.file] = { path: A.file, result: { dialect: 'typescript', symbols: [symbol(A), symbol(A), symbol(A), symbol(A, 700)] } };
  outputs[R.file] = { path: R.file, result: { dialect: 'typescript', incomplete: true, incompleteReason: resourceReason, symbols: [symbol(R)] } };
  for (const f of fillers) outputs[f.file] = { path: f.file, result: { dialect: 'typescript', symbols: [symbol(f)] } };
  const caseReaders = {};
  for (const [label, refusalFields] of [['earlier', { notes: ['extractor error: ' + resourceReason] }], ['repair', { notes: ['extractor error: ' + resourceReason] }]]) {
    const rows = structuredClone(outputs);
    rows[R.file].result = { dialect: 'typescript', incomplete: true, ...refusalFields, symbols: [symbol(R)] };
    const outFile = path.join(caseDir, 'outputs-' + label + '.json');
    fs.writeFileSync(outFile, JSON.stringify(rows));
    const mapReader = path.join(caseDir, 'map-reader-' + label + '.cjs');
    fs.writeFileSync(mapReader, `'use strict';
const outputs = JSON.parse(require('node:fs').readFileSync(${JSON.stringify(outFile)}));
const args = process.argv.slice(2); args.shift(); if (args[0] === '-in-process') args.shift(); args.splice(0, 2);
process.stdout.write(JSON.stringify({ schema_version: 1, files: args.map(f => outputs[f]) }) + '\\n');
`);
    const caseReader = path.join(caseDir, 'reader-' + label);
    fs.writeFileSync(caseReader, `#!/bin/sh\nexec "${node}" "${mapReader}" "$@"\n`, { mode: 0o755 });
    caseReaders[label] = caseReader;
  }
  const paths = [...new Set(pairs.flatMap(p => [p.a.file, p.b.file]))];
  check(paths.indexOf(A.file) < 32 && paths.indexOf(R.file) >= 32, 'the refused file arrives in a later batch than its partner (' + paths.indexOf(A.file) + ', ' + paths.indexOf(R.file) + ')');
  const nativeFacts = { [A.file]: [A], [R.file]: [R] };
  const receipt = { minima: { b2: 1, b3: 1, b5: 1, b6: 1, b8: 1 }, shapes: require('./protocol.cjs').shapes, cappedShapes: {} };
  const earlierCopy = mutant('earlier-export', earlier, [['grade.cjs', '\nmodule.exports={run,', '\nmodule.exports={gradePairs,run,']]);
  const planRule = mutant('plan-trim-rule', here, [['grade.cjs',
    '      products.set(file,{inProcess:{error:ar.error,spans:group(ar.symbols),skip,resource},transportMismatch,resource,\n        inProcessResource,workerResource,inProcessState:observed.inProcess,workerState:observed.worker});',
    `      let spans=group(ar.symbols);
      if(!resource) { const kept=new Map(); for(const p of pairs) for(const s of [p.a,p.b]) if(s.file===file) {
        const k=s.span.start_byte+':'+s.span.end_byte; if(spans.has(k)) kept.set(k,spans.get(k).slice(0,2)); } spans=kept; }
      products.set(file,{inProcess:{error:ar.error,spans,skip,resource},transportMismatch,resource,
        inProcessResource,workerResource,inProcessState:observed.inProcess,workerState:observed.worker});`]]);
  const grade = dir => {
    const log = [];
    const reader = dir === earlierCopy ? caseReaders.earlier : caseReaders.repair;
    const stat = require(path.join(dir, 'grade.cjs')).gradePairs(structuredClone(pairs), 'b3', { reader, nativeFacts }, caseDir, receipt, log);
    return JSON.stringify({ stat, log });
  };
  const today = grade(earlierCopy), repair = grade(here), rule = grade(planRule);
  const issues = JSON.parse(today).stat.issues;
  console.log('  earlier issues ' + JSON.stringify(issues) + '; plan rule issues ' + JSON.stringify(JSON.parse(rule).stat.issues));
  check(issues['unexpected-fingerprint'] >= 4, 'the case reaches every symbol of the partner (unexpected-fingerprint ' + issues['unexpected-fingerprint'] + ')');
  check(repair === today, 'R6 a: the repair\'s gradePairs gives the earlier stat and findings byte for byte');
  check(rule !== today, 'R6 a: the plan\'s original trimming rule, as a mutant, does not');
}

if (failures.length) { console.log(failures.length + ' parity control line(s) failed'); process.exitCode = 1; }
else console.log('Graded results, findings bytes and the refused-partner case equal the earlier commit; the mutants fail.');
