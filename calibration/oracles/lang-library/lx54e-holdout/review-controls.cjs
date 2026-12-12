'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const native = require('./native.cjs');
const { record } = require('./pairs.cjs');
const { reshape, ownerControl } = require('./mutations.cjs');
const { comparePairs, fact, gradeNode, gradeNodes, isResourceRefusal, identityProven, cellVerdict, operationalShapeVerdict, applyCampaignResourceGuard } = require('./grade.cjs');
const { verdict, shapes, lx53cWithheld } = require('./protocol.cjs');
const value = byte => 'v1:sha256:' + byte.repeat(64);

assert.equal(verdict({issues:1,guard:true,capped:true,population:0}), 'FAIL');
assert.equal(verdict({guard:true,population:60}), 'INCONCLUSIVE');
assert.equal(verdict({population:29}), 'INCONCLUSIVE');
assert.equal(verdict({population:30}), 'PASS');
assert.equal(verdict({population:60,bodylessPopulation:29}), 'INCONCLUSIVE');
assert.equal(cellVerdict({...Object.fromEntries(shapes.map(s=>[s,'PASS'])),enum:'INCONCLUSIVE'}),'PASS');
assert.equal(cellVerdict({...Object.fromEntries(shapes.map(s=>[s,'PASS'])),method:'INCONCLUSIVE'}),'INCONCLUSIVE');
assert.equal(cellVerdict({...Object.fromEntries(shapes.map(s=>[s,'PASS'])),method:'FAIL'}),'FAIL');
assert.equal(cellVerdict({...Object.fromEntries(shapes.map(s=>[s,'PASS'])),class:'INCONCLUSIVE',variable:'FAIL'}),'FAIL');
assert.equal(cellVerdict(Object.fromEntries(shapes.map(s=>[s,'INCONCLUSIVE'])),Object.fromEntries(shapes.map(s=>[s,'PASS'])),true,true),'INCONCLUSIVE');
assert.deepEqual(operationalShapeVerdict([{bar:'b2',error:'wrong-body',pair:{a:{shape:'function'},b:{shape:'function'}}}]),
  Object.fromEntries(shapes.map(s=>[s,s==='function'?'FAIL':'INCONCLUSIVE'])));
assert.deepEqual(operationalShapeVerdict([{bar:'b2',error:'unscoped-stop'}]),Object.fromEntries(shapes.map(s=>[s,'FAIL'])));
assert.deepEqual(operationalShapeVerdict([{error:'resource-refusal-excluded',pair:{a:{shape:'function'},b:{shape:'function'}}},{error:'unscoped-stop'}]),
  Object.fromEntries(shapes.map(s=>[s,'FAIL'])));
assert.deepEqual(operationalShapeVerdict([{bar:'b2',error:'resource-refusal-excluded',pair:{a:{shape:'function'},b:{shape:'function'}}}]),
  Object.fromEntries(shapes.map(s=>[s,'INCONCLUSIVE'])));
// T101: the LX-53c side reads withheld through the campaign path, with native ambient sites frozen and without.
const withheld={state:'withheld',reason:'T101'};
assert.deepEqual(lx53cWithheld(),withheld);
const sideDir=fs.mkdtempSync(path.join(os.tmpdir(),'lx54e-side-'));
let sideRuns=0;
function sideCampaign(base,symbols) {
  const run=sideRuns++;
  const envelope=path.join(sideDir,`envelope-${run}.json`), reader=path.join(sideDir,`reader-${run}.sh`);
  fs.writeFileSync(envelope,JSON.stringify({schema_version:1,files:base.map(item=>({path:item.filename,result:{dialect:'typescript',symbols}}))}));
  fs.writeFileSync(reader,`#!/bin/sh\nexec cat '${envelope}'\n`,{mode:0o755});
  let graded=0;
  const stat=gradeNodes(base,{reader},sideDir,{minima:{b8:300},cappedShapes:{}},[],()=>{graded++;});
  return {stat,graded};
}
const ambientText=Array.from({length:30},(_,index)=>`declare const ambient${index}: string;\n`).join('');
const ambientFile=native.parse('source-0-0.ts',Buffer.from(ambientText)).sf;
const ambientSites=native.list(ambientFile).filter(entry=>entry.shape==='variable'&&entry.statement?.parent===ambientFile&&
  native.isAmbient(entry.node,ambientFile)).map(entry=>record(entry,ambientFile,'source-0-0.ts'));
assert.equal(ambientSites.length,30,'the fixture holds 30 native ambient sites');
const ambientEmitted=ambientSites.map(site=>({kind:'JSConst',name:site.wireName,line:site.span.line}));
try {
  const withSites=sideCampaign([{filename:'source-0-0.ts',shape:[],lx53c:ambientSites,lx53cUniverse:ambientSites}],ambientEmitted);
  assert.equal(withSites.graded,1,'the file with native ambient sites was graded');
  assert.deepEqual(withSites.stat.lx53c,withheld);
  const withoutSites=sideCampaign([{filename:'source-0-1.ts',shape:[],lx53c:[],lx53cUniverse:[]}],[]);
  assert.equal(withoutSites.graded,1,'the file with no native ambient site was graded');
  assert.deepEqual(withoutSites.stat.lx53c,withheld);
} finally {
  fs.rmSync(sideDir,{recursive:true,force:true});
}
assert.equal(isResourceRefusal({error:"extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached"}),false);
assert.equal(isResourceRefusal({result:{incomplete:true,incompleteReason:"the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached"}}),true);
assert.equal(isResourceRefusal({result:{incomplete:false,incompleteReason:"the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached"}}),false);
assert.equal(isResourceRefusal({error:'incomplete: time budget reached'}),false);
const identityBase=[{filename:'source-0-0.ts',shape:[{shape:'function',wireName:'f',kinds:['JSFunc'],span:{start_byte:1,end_byte:4}}]}];
const output=(node,line=1,extra=[])=>({schema_version:1,files:[{path:'source-0-0.ts',result:{symbols:[
  {node,name:'f',kind:'JSFunc',line,signature_fingerprint:value('a'),context:value('b'),body_fingerprint:value('c')},...extra]}}]});
assert.equal(identityProven(output({start_byte:1,end_byte:4}),output({start_byte:1,end_byte:4}),
  output({start_byte:1,end_byte:4},1,[],value('d')),output({start_byte:1,end_byte:4},1,[],value('d')),identityBase,['function']),true);
assert.equal(identityProven(output({start_byte:1,end_byte:4}),output({start_byte:1,end_byte:4}),
  output({start_byte:2,end_byte:5},2),output({start_byte:2,end_byte:5},2),identityBase,['function']),false);
assert.equal(identityProven(output({start_byte:1,end_byte:4}),output({start_byte:1,end_byte:4}),
  output({start_byte:2,end_byte:5},1,[{node:{start_byte:8,end_byte:9},name:'extra',kind:'JSFunc'}]),
  output({start_byte:2,end_byte:5},1,[{node:{start_byte:8,end_byte:9},name:'extra',kind:'JSFunc'}]),identityBase,['function']),false);
const duplicateCapture=output({start_byte:1,end_byte:4});
duplicateCapture.files.push(structuredClone(duplicateCapture.files[0]));
assert.throws(()=>identityProven(duplicateCapture,duplicateCapture,output({start_byte:2,end_byte:5}),
  output({start_byte:2,end_byte:5}),identityBase,['function']),/each frozen path exactly once/);
const { minima } = require('./protocol.cjs');

const file = 'review.ts';
const text = `export function outer() {
  class Box {
    changed() { function leaf() { return 371; } return leaf(); }
    sibling() { return 5; }
  }
  function neighbor() { return 9; }
  return Box;
}
`;
const sf = native.parse(file, text).sf;
const eligible = native.list(sf).filter(entry => !entry.reason);
const leaf = eligible.find(entry => entry.name === 'leaf');
const start = text.indexOf('371');
const edit = {start, end:start+3, text:'73129'};
const attempt = reshape({file,sf,eligible,entry:leaf},edit,'b3/control',0,false,true);
const [target, ...relatives] = attempt.pairs;
assert.equal(target.a.name, 'leaf');
assert.deepEqual(target.a.kinds, native.kindSets.function);
const byName = Object.fromEntries(relatives.map(p => [p.a.name,p]));
for (const name of ['changed','Box','outer']) {
  assert.equal(byName[name].role, 'enclosing');
  assert.equal(byName[name].expect.body, 'different');
}
for (const name of ['sibling','neighbor']) {
  assert.equal(byName[name].role, 'sibling');
  assert.deepEqual(byName[name].expect,{body:'equal',signature:'equal',context:'equal'});
}

function symbol(side, body = value('a')) {
  return {node:side.span, name:side.wireName, kind:side.kinds[0], body_fingerprint:body,
    signature_fingerprint:value('b'), context:value('c')};
}
const key = node => node.start_byte+':'+node.end_byte;
const p = record(leaf,sf,file);
assert.equal(fact(p,new Map([[key(p.span),[symbol(p)]]])).error,undefined);
assert.equal(fact(p,new Map([[key(p.span),[{...symbol(p),name:'neighbor'}]]])).error,'wrong-name');
assert.equal(fact(p,new Map([[key(p.span),[{...symbol(p),kind:'JSMethod'}]]])).error,'wrong-kind');

function compare(name, stale) {
  const products = new Map(attempt.files.map(([file])=>[file,{spans:new Map()}]));
  for (const p of attempt.pairs) {
    const {a,b} = p;
    const changed = p.expect.body === 'different';
    products.get(a.file).spans.set(key(a.span),[symbol(a)]);
    const body = (changed !== (a.name===name && stale)) ? value('d') : value('a');
    products.get(b.file).spans.set(key(b.span),[symbol(b,body)]);
  }
  return comparePairs(attempt.pairs,products,'b3',{minima,shapes});
}
assert.deepEqual(compare('',false).issues,{});
assert.equal(compare('',false).graded,1);
assert.equal(compare('',false).perShape.function.state,'INCONCLUSIVE');
assert.equal(compare('Box',true).issues['wrong-body'],1);
assert.equal(compare('Box',true).perShape.class.state,'FAIL');
assert.equal(compare('sibling',true).issues['wrong-body'],1);
const bodylessPairs=[],bodylessProducts=new Map();
for(let i=0;i<30;i++) {
  const fileA=`bodyless-a-${i}.ts`,fileB=`bodyless-b-${i}.ts`,spanA={start_byte:i*2,end_byte:i*2+1},spanB={start_byte:i*2+1,end_byte:i*2+2};
  const a={file:fileA,span:spanA,shape:'function',wireName:'f',kinds:['JSFunc'],bodyless:true};
  const b={file:fileB,span:spanB,shape:'function',wireName:'f',kinds:['JSFunc'],bodyless:true};
  bodylessPairs.push({a,b,expect:{body:'absent',signature:'equal',context:'equal'},changedSpan:true});
  const out=(file,span)=>({error:null,spans:new Map([[span.start_byte+':'+span.end_byte,[{node:span,name:'f',kind:'JSFunc',signature_fingerprint:value('a'),context:value('b')}]]])});
  bodylessProducts.set(fileA,out(fileA,spanA));bodylessProducts.set(fileB,out(fileB,spanB));
}
const bodylessResult=comparePairs(bodylessPairs,bodylessProducts,'b3',{minima:{b2:30,b3:30,b5:30,b6:30,b8:30},shapes});
assert.equal(bodylessResult.perShape.function.bodyless,30);
assert.equal(bodylessResult.perShape.function.state,'PASS');
const workerMismatch=new Map(bodylessProducts);
const firstFile=bodylessPairs[0].a.file;
workerMismatch.set(firstFile,{...workerMismatch.get(firstFile),transportMismatch:true});
const mismatchResult=comparePairs(bodylessPairs,workerMismatch,'b3',{minima:{b2:30,b3:30,b5:30,b6:30,b8:30},shapes});
assert.equal(mismatchResult.perShape.class.state,'FAIL');
assert.equal(mismatchResult.perShape.function.state,'FAIL');
const skipped=comparePairs([],new Map(),'b3',{minima:{b2:30,b3:30,b5:30,b6:30,b8:30},shapes},[],{'unexpected-product-skip':1});
assert.equal(skipped.perShape.class.state,'FAIL');
assert.equal(skipped.perShape.function.state,'FAIL');
const owner = ownerControl();
const method = owner.pairs.find(p => p.a.name === 'ownerProbe');
assert.equal(method.role,'owner-context');
assert.equal(method.a.wireName,'Before.ownerProbe');
assert.equal(method.b.wireName,'After.ownerProbe');
assert.deepEqual(method.expect,{body:'equal',signature:'equal',context:'different'});

for (const [type, separator] of [['bare-cr','\r'],['line-separator','\u2028'],['paragraph-separator','\u2029']]) {
  const parsed = native.parse(file,`/* a${separator}b */ export function q() { return 1; }`);
  assert.equal(parsed.reason,'file-line-separator');
  assert.deepEqual(parsed.separators,[type]);
}
function b8(expectation,inProcess,worker) {
  const stat = {issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{},shapeStats:{}};
  gradeNode(expectation,inProcess,worker,stat,[]);
  return stat;
}
const product = symbols => ({result:{dialect:'typescript',symbols}});
const accepted = {filename:file,shape:[p]};
const exact = product([symbol(p)]);
assert.equal(b8(accepted,exact,exact).graded,1);
const predictedSkipStat={issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{},withheldFiles:{}};
gradeNode({filename:file,shape:[],skip:'generated'}, {result:{skipped:'generated'}}, {result:{skipped:'generated'}}, predictedSkipStat, []);
assert.equal(predictedSkipStat.withheldFiles['skip:generated'],1);
const duplicateNative=b8({filename:file,shape:[p,p]},exact,exact);
assert.equal(duplicateNative.issues['duplicate-span'],1);
for (const [field,value,issue] of [['name','neighbor','wrong-name'],['kind','JSMethod','wrong-kind']]) {
  const wrong = product([{...symbol(p),[field]:value}]);
  assert.equal(b8(accepted,wrong,wrong).issues[issue],1);
}
const refused = {filename:file,reason:'file-line-separator',grammatical:true,separators:['bare-cr'],shape:[]};
const okay = product([{name:'plain'}]);
const partialNode = {result:{incomplete:true,symbols:[{node:p.span}]}};
const workerValue = {result:{incomplete:true,symbols:[{body_fingerprint:value('a')}]}};
assert.deepEqual(b8(refused,okay,okay).issues,{});
const rejected = b8(refused,partialNode,workerValue);
assert.deepEqual(rejected.separatorFiles['bare-cr'],{files:1,inProcess:1,worker:1});
assert.equal(rejected.issues['separator-refusal-published-a-fact'],1);
const grammarRefused={filename:file,shape:[p],reason:'grammar-refusal',grammatical:false};
const grammarFact=product([symbol(p)]);
const grammarResult=b8(grammarRefused,grammarFact,grammarFact);
assert.equal(grammarResult.shapeStats.function.issues,1);
const resourceError="the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const resourceRow={result:{incomplete:true,incompleteReason:resourceError,symbols:[]}};
const resourceStat={issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{}};
gradeNode({filename:'source-0-0.ts',shape:[p]},resourceRow,resourceRow,resourceStat,[]);
assert.deepEqual(resourceStat.issues,{});
assert.equal(resourceStat.resourceFiles['source-0-0.ts'],1);
const resourcePresent={result:{incomplete:true,incompleteReason:resourceError,symbols:[symbol(p)]}};
const resourcePresentStat={issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{}};
gradeNode({filename:'source-0-0.ts',shape:[p]},resourcePresent,resourcePresent,resourcePresentStat,[]);
assert.equal(resourcePresentStat.offered,0);
assert.equal(resourcePresentStat.graded,0);
assert.equal(resourcePresentStat.resourcePresenceByShape.function,1);
assert.deepEqual(resourcePresentStat.issues,{});
const resourcePair={a:{...p,file:'source-a.ts',native:{body:value('a'),signature:value('b'),context:value('c')}},
  b:{...p,file:'source-b.ts',span:{...p.span,start_byte:2,end_byte:4},native:{body:value('d'),signature:value('b'),context:value('c')}},
  expect:{body:'different',signature:'equal',context:'equal'},changedSpan:true};
const outFor=(side,resource)=>({resource,error:null,spans:new Map([[key(side.span),[symbol(side,side.native.body)]]])});
const pairStat=comparePairs([resourcePair],new Map([
  ['source-a.ts',outFor(resourcePair.a,true)],['source-b.ts',outFor(resourcePair.b,false)],
]),'b3',{minima:{b2:1,b3:1,b5:1,b6:1,b8:1},shapes});
assert.deepEqual(pairStat.issues,{});
assert.equal(pairStat.graded,0);
assert.equal(pairStat.resourceFiles['source-a.ts'],1);
assert.equal(pairStat.resourcePresenceByShape.function,1);
const wrongResource=new Map([
  ['source-a.ts',{...outFor(resourcePair.a,true),spans:new Map([[key(resourcePair.a.span),[symbol(resourcePair.a,value('e'))]]])}],
  ['source-b.ts',outFor(resourcePair.b,false)],
]);
assert.equal(comparePairs([resourcePair],wrongResource,'b3',{minima:{b2:1,b3:1,b5:1,b6:1,b8:1},shapes}).issues['wrong-body'],1);
const extra={node:{start_byte:500,end_byte:510},name:'extra',kind:'JSFunc',body_fingerprint:value('a'),
  signature_fingerprint:value('b'),context:value('c')};
const extraResource=new Map([
  ['source-a.ts',{...outFor(resourcePair.a,true),spans:new Map([[key(resourcePair.a.span),[symbol(resourcePair.a)]],['500:510',[extra]]])}],
  ['source-b.ts',outFor(resourcePair.b,false)],
]);
assert.equal(comparePairs([resourcePair],extraResource,'b3',{minima:{b2:1,b3:1,b5:1,b6:1,b8:1},shapes}).issues['unexpected-fingerprint'],1);
const missingResource=new Map([
  ['source-a.ts',{...outFor(resourcePair.a,true),spans:new Map()}],['source-b.ts',outFor(resourcePair.b,false)],
]);
assert.deepEqual(comparePairs([resourcePair],missingResource,'b3',{minima:{b2:1,b3:1,b5:1,b6:1,b8:1},shapes}).issues,{});
const guardBars={
  b3:{state:'pass',perShape:{class:{state:'PASS'},function:{state:'PASS'}}},
  b8:{files:100,resourceFiles:{a:1,b:1},state:'fail',perShape:{class:{state:'PASS'},function:{state:'FAIL'}}},
};
const campaignGuard=applyCampaignResourceGuard(guardBars);
assert.equal(campaignGuard.tripped,true);
assert.equal(campaignGuard.share,0.02);
assert.equal(guardBars.b3.perShape.class.state,'INCONCLUSIVE');
assert.equal(guardBars.b8.perShape.class.state,'INCONCLUSIVE');
assert.equal(guardBars.b8.perShape.function.state,'FAIL');
console.log('B3 enclosing and sibling controls, owner context, B8 name/kind and both-transport refusal controls passed.');
