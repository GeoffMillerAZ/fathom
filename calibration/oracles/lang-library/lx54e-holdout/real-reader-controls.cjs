'use strict';

// T103-R7: run the real product reader on fixture input and read its real output through the
// instrument's own native helpers and grading path. Usage: real-reader-controls.cjs <reader> <scratch-dir>
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const native = require('./native.cjs');
const { record } = require('./pairs.cjs');
const { emit, gradeNode, gradeNodes, isResourceRefusal, refusalReason } = require('./grade.cjs');
const { lx53cWithheld, shapes } = require('./protocol.cjs');

const [readerArg, scratchArg, legacyGradeArg] = process.argv.slice(2);
if (!readerArg || !scratchArg) throw Error('usage: real-reader-controls.cjs <reader-binary> <scratch-dir> [legacy-grade.cjs]');
const reader = path.resolve(readerArg), scratch = path.resolve(scratchArg);
try { fs.accessSync(reader, fs.constants.X_OK); if (!fs.statSync(reader).isFile()) throw 0; }
catch { throw Error('the real reader is missing or not executable: ' + reader); }
const root = path.join(scratch, 'real-reader');
fs.rmSync(root, { recursive: true, force: true });
fs.mkdirSync(root, { recursive: true });

const plain = `export class Widget {
  size = 1;
  grow(n: number): number { return this.size + n; }
}
export enum Color { Red, Green }
export function plain(a: number, b: number): number { return a + b; }
export const arrow = (x: number): number => x * 2;
export interface Shape { area(): number }
export type Id = string | number;
export const answer = 42;
`;
const ambient = 'declare const ambA: string;\ndeclare const ambB: number;\ndeclare const ambC: boolean;\n';
const fixtures = [['source-0-0.ts', plain], ['source-0-1.ts', ambient]];

// Build base as the real preflight does: native.list, record, the direct-program ambient variable sites.
const base = fixtures.map(([filename, text]) => {
  fs.writeFileSync(path.join(root, filename), text);
  const parsed = native.parse(filename, Buffer.from(text));
  assert.ok(parsed.sf, filename + ' parses natively');
  const entries = native.list(parsed.sf);
  const direct = e => e.shape === 'variable' && native.ts.isIdentifier(e.node.name) && e.statement?.parent === parsed.sf;
  const lx53c = entries.filter(e => direct(e) && native.isAmbient(e.node, parsed.sf)).map(e => record(e, parsed.sf, filename));
  const lx53cUniverse = entries.filter(direct).map(e => record(e, parsed.sf, filename));
  return { filename, shape: entries.filter(e => !e.reason).map(e => record(e, parsed.sf, filename)), lx53c, lx53cUniverse };
});
const shapeCount = item => item.shape.reduce((m, s) => (m[s.shape] = (m[s.shape] || 0) + 1, m), {});
assert.deepEqual(shapeCount(base[0]), { class: 1, method: 2, enum: 1, function: 1, 'function-variable': 1, interface: 1, type: 1, variable: 1 }, 'native eligible shapes in the plain fixture');
assert.deepEqual(shapeCount(base[1]), {}, 'ambient sites are not offered as shapes');
assert.equal(base[1].lx53c.length, 3, 'the ambient fixture holds 3 native ambient sites');

let graded = 0;
const stat = gradeNodes(base, { reader }, root, { minima: { b8: 300 }, cappedShapes: {} }, [], () => { graded++; });
// (a) every fixture file was graded through the real reader
assert.equal(graded, fixtures.length, 'every fixture file was graded');
// (b) exact offered and graded counts for the real output
assert.equal(stat.offered, 9, 'offered');
assert.equal(stat.graded, 9, 'graded');
assert.deepEqual(stat.shapes, { class: 1, method: 2, enum: 1, function: 1, 'function-variable': 1, interface: 1, type: 1, variable: 1 }, 'graded by shape');
// (c) no issue on real output
assert.deepEqual(stat.issues, {}, 'the real output reads with no issue');
// (d) the LX-53c side is withheld on the ambient fixture
assert.deepEqual(stat.lx53c, { state: 'withheld', reason: 'T101' });
assert.deepEqual(stat.lx53c, lx53cWithheld());

// T144-R3: the exact resource class must come from a live response of the pinned reader.
const resourceNote = "extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const denseName = 'source-dense-resource.ts', denseTarget = 830435;
let dense = '';
for (let i = 0; i < 3255; i++) {
  const n=String(i).padStart(4,'0');
  dense += `export interface Dense${n} {\n`;
  for (let j = 0; j < 3; j++) dense += `  field${j}: readonly (string | number | { readonly key${j}: boolean })[];\n`;
  dense += '}\n';
}
if (Buffer.byteLength(dense) >= denseTarget) throw Error('dense control setup exceeds the T86-R5 source size');
dense += '/*' + 'x'.repeat(denseTarget-Buffer.byteLength(dense)-5) + '*/\n';
if (Buffer.byteLength(dense) !== denseTarget) throw Error('dense control setup does not match the T86-R5 source size');
fs.writeFileSync(path.join(root,denseName),dense,{flag:'wx'});
const inProcessDense=emit(reader,root,[denseName],true).get(denseName);
const workerDense=emit(reader,root,[denseName],false).get(denseName);
for (const [transport,row] of [['in-process',inProcessDense],['worker',workerDense]]) {
  assert.equal(row.result?.incomplete,true,transport+' reports the dense file incomplete');
  assert.equal(isResourceRefusal(row),true,transport+' matches the exact resource note');
  assert.equal(refusalReason(row),resourceNote,transport+' note equals the pinned note');
}
assert.deepEqual(inProcessDense.result.notes,workerDense.result.notes,'both transports return the same resource note');
if (!Array.isArray(inProcessDense.result.notes) || inProcessDense.result.notes.length !== 1) throw Error('dense resource control must produce one real note');
const emptyStat=()=>{
  const stat={issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{}};
  Object.defineProperty(stat,'_gradedFileStats',{value:{files:new Set(),refused:new Set()}});
  Object.defineProperty(stat,'_baseStats',{value:{files:new Set(),refused:new Set(),
    byShape:Object.fromEntries(shapes.map(shape=>[shape,{files:new Set(),refused:new Set()}])),controlRefused:false}});
  return stat;
};
const resourceStat=emptyStat();
gradeNode({filename:denseName,shape:[]},inProcessDense,workerDense,resourceStat,[]);
assert.equal(resourceStat.resourceFiles?.[denseName],1,'the real two-transport result is classified as a resource refusal');
assert.deepEqual(resourceStat.issues,{},'the real resource refusal is withheld without an issue');
// The branch that records published facts on a resource-refused file uses the live exact note.
const denseParsed=native.parse(denseName,Buffer.from(dense));
const denseEntry=native.list(denseParsed.sf).find(entry=>!entry.reason);
const presenceExpected=record(denseEntry,denseParsed.sf,denseName);
const validFingerprint='v1:sha256:'+'a'.repeat(64);
const presenceSymbol={node:presenceExpected.span,name:presenceExpected.wireName,kind:presenceExpected.kinds[0],
  line:presenceExpected.span.line,body_fingerprint:validFingerprint,signature_fingerprint:validFingerprint,context:validFingerprint};
const withLiveNote=row=>({...row,result:{...row.result,symbols:[presenceSymbol]}});
const resourcePresenceStat=emptyStat();
gradeNode({filename:denseName,shape:[presenceExpected]},withLiveNote(inProcessDense),withLiveNote(workerDense),resourcePresenceStat,[]);
assert.equal(resourcePresenceStat.offered,0,'a published symbol on a resource refusal is not offered');
assert.equal(resourcePresenceStat.graded,0,'a published symbol on a resource refusal is not graded');
assert.equal(resourcePresenceStat.resourcePresenceByShape[presenceExpected.shape],1,
  'a published symbol on a resource refusal is counted with the live exact reader note');
assert.deepEqual(resourcePresenceStat.issues,{},'the resource-presence branch does not grade or report the symbol as an issue');
console.log('Resource-presence branch passed with the live exact resource note.');

// Negative controls are actual reader outputs. Their diagnostic text must not be mistaken for the pinned reason.
const injectedName='injected-range.html';
const injectedScript=Array.from({length:40000},(_,i)=>`function injected${i}(){return ${i}}\n`).join('');
fs.writeFileSync(path.join(root,injectedName),`<html><body><script>\n${injectedScript}</script></body></html>`,{flag:'wx'});
const injectedIn=emit(reader,root,[injectedName],true).get(injectedName),injectedWorker=emit(reader,root,[injectedName],false).get(injectedName);
assert.equal(injectedIn.result?.incomplete,true,'the in-process injected-range control reaches its real refusal');
assert.equal(injectedWorker.result?.incomplete,true,'the worker injected-range control reaches its real refusal');
const injectedReason="incomplete: injected javascript range at line 1 not read: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
assert.deepEqual(injectedIn.result.notes,[injectedReason],'the in-process injected range emits its exact real reason');
assert.deepEqual(injectedWorker.result.notes,[injectedReason],'the worker injected range emits its exact real reason');
assert.equal(isResourceRefusal(injectedIn),false,'an injected-range limit note is not the whole-file resource reason');
assert.equal(isResourceRefusal(injectedWorker),false,'the worker injected-range note is not the whole-file resource reason');
const injectedStat=emptyStat();
gradeNode({filename:injectedName,shape:[]},injectedIn,injectedWorker,injectedStat,[]);
assert.equal(injectedStat.issues['incomplete-reader-outcome'],1,'the injected-range refusal remains an issue');

const timedIn=emit(reader,root,[denseName],true,['-deadline','1ns']).get(denseName);
const timedWorker=emit(reader,root,[denseName],false,['-deadline','1ns']).get(denseName);
assert.equal(timedIn.result?.incomplete,true,'the deadline control returns a real incomplete row');
assert.equal(timedWorker.result?.incomplete,true,'the worker deadline control returns a real incomplete row');
for(const [transport,row] of [['in-process',timedIn],['worker',timedWorker]]) {
  assert.equal(row.result?.skipped,'read-deadline',transport+' records the deadline skip category');
  assert.equal(row.result?.notes?.length,1,transport+' emits one deadline note');
  assert.ok(row.result.notes[0].startsWith('read-deadline:'),transport+' deadline note has the real deadline category');
}
assert.equal(isResourceRefusal(timedIn),false,'a time-budget note is not a resource note');
assert.equal(isResourceRefusal(timedWorker),false,'a worker time-budget note is not a resource note');
const timedStat=emptyStat();
gradeNode({filename:denseName,shape:[]},timedIn,timedWorker,timedStat,[]);
assert.equal(timedStat.issues['unexpected-product-skip'],1,'the time-budget refusal remains an issue');

const killedWorker=emit(reader,root,[denseName],false,['-max-memory','1B']).get(denseName);
assert.equal(killedWorker.result?.incomplete,true,'the bounded child-memory control returns incomplete');
assert.ok(killedWorker.result.notes?.some(note=>note.startsWith('read-killed:')),'the worker emits the real read-killed note');
assert.equal(isResourceRefusal(killedWorker),false,'read-killed is not the grammar-module resource reason');
const killedStat=emptyStat();
gradeNode({filename:denseName,shape:[]},inProcessDense,killedWorker,killedStat,[]);
assert.equal(killedStat.issues['incomplete-reader-outcome'],1,'a one-transport read-killed result remains an issue');

const prefixOnly=row=>row.result?.incomplete===true&&row.result.notes?.some(note=>note.startsWith('extractor error: '));
const substringOnly=row=>row.result?.incomplete===true&&row.result.notes?.some(note=>note.includes(resourceNote.slice('extractor error: '.length)));
const wrongReasonName='source-pathological-budget.js';
const wrongReasonBytes=Buffer.from('/* Hand-authored parser budget fixture. */\n'+'({[\n'.repeat(50000));
fs.writeFileSync(path.join(root,wrongReasonName),wrongReasonBytes,{flag:'wx'});
const wrongReason=emit(reader,root,[wrongReasonName],true).get(wrongReasonName);
assert.equal(wrongReason.result?.incomplete,true,'the pathological synthetic file reaches a real extractor budget diagnostic');
assert.ok(wrongReason.result.notes?.length===1&&wrongReason.result.notes[0].startsWith('extractor error: '),
  'the real budget diagnostic shares the classifier prefix');
assert.notEqual(wrongReason.result.notes[0],resourceNote,'the real parser-time budget differs from the pinned memory reason');
assert.equal(prefixOnly(wrongReason),true,'the real wrong-reason response makes a prefix-only classifier accept');
assert.equal(isResourceRefusal(wrongReason),false,'the exact predicate rejects the real same-prefix wrong-reason response');
const predicateCases=[
  ['dense/in-process',inProcessDense,true],['dense/worker',workerDense,true],
  ['injected/in-process',injectedIn,false],['injected/worker',injectedWorker,false],
  ['deadline/in-process',timedIn,false],['deadline/worker',timedWorker,false],['read-killed/worker',killedWorker,false],['same-prefix/wrong-budget',wrongReason,false],
];
const exactRows=predicateCases.map(([name,row,expected])=>({name,expected,actual:isResourceRefusal(row)}));
assert.deepEqual(exactRows.filter(row=>row.expected!==row.actual),[],'the exact classifier matches every live positive and negative response');
if(legacyGradeArg) {
  const oldGrade=require(path.resolve(legacyGradeArg));
  if(typeof oldGrade.isResourceRefusal!=='function') throw Error('the prior grade has no resource predicate');
  const oldRows=predicateCases.map(([name,row,expected])=>({name,expected,actual:oldGrade.isResourceRefusal(row)}));
  const oldMisses=oldRows.filter(row=>row.expected!==row.actual);
  assert.deepEqual(oldMisses.map(row=>row.name),['dense/in-process','dense/worker'],
    'the old predicate fails both positive transports and agrees on every live negative');
  console.log('Old predicate matrix: '+JSON.stringify(oldRows));
}
assert.equal(isResourceRefusal(timedIn),false,'the exact predicate rejects the live deadline response');
assert.equal(substringOnly(injectedIn),true,'the injected-range response makes a substring classifier fail');
assert.equal(isResourceRefusal(injectedIn),false,'the exact predicate rejects the same injected-range response');
const incompleteFalse={...inProcessDense,result:{...inProcessDense.result,incomplete:false}};
assert.equal(isResourceRefusal(incompleteFalse),false,'the exact predicate requires incomplete true even with a live resource note');

fs.writeFileSync(path.join(scratch,'t144-real-resource-note.json'),JSON.stringify({
  source:'real-reader-controls synthetic dense TypeScript fixture',bytes:denseTarget,
  sha256:require('node:crypto').createHash('sha256').update(dense).digest('hex'),note:inProcessDense.result.notes[0],
  injectedRangeNote:injectedIn.result.notes[0],samePrefixWrongBudget:{sha256:require('node:crypto').createHash('sha256').update(wrongReasonBytes).digest('hex'),note:wrongReason.result.notes[0]},
  predicateCases:exactRows,
  notes:{deadlineInProcess:timedIn.result.notes,deadlineWorker:timedWorker.result.notes,readKilledWorker:killedWorker.result.notes,
    samePrefixWrongBudget:wrongReason.result.notes},
})+'\n',{flag:'w',mode:0o600});
console.log('Real reader controls passed: the instrument read the real product output on fixture input.');
