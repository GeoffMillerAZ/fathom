'use strict';
const assert=require('node:assert/strict');
const test=require('node:test');
const fs=require('node:fs');
const path=require('node:path');
const {applyCampaignResourceGuard,campaignShapeStatesWithControl,finalize,comparePairs,gradePairs,gradeNode,operationalShapeVerdict}=require('./grade.cjs');
const {nativeStats,cappedShapes}=require('./holdout.cjs');
const {topUpPool,countQualifiedPrimaryPairs,nextQueueRow}=require('./mutations.cjs');
const {shapes}=require('./protocol.cjs');
const native=require('./native.cjs');
const {mutation}=require('./mutations.cjs');
const {predictedSkip}=require('./skip.cjs');

function resourceBars(files){const bar=resourceFiles=>({resourceFiles,perShape:Object.fromEntries(shapes.map(s=>[s,{state:'PASS'}])),state:'pass'});return {b2:bar({}),b3:bar(files),b5:bar({}),b6:bar({}),b8:bar({})};}
function scratchDir(){const scratch=process.env.T170_SCRATCH;if(!scratch)throw Error('provide workspace scratch directory');fs.mkdirSync(scratch,{recursive:true});return scratch;}
function bases(n){return Array.from({length:n},(_,i)=>({filename:`source-0-${i}.ts`}));}
function side(file,baseFile,shape='function',bodyless=false){return {file,baseFile,shape,bodyless,span:{start_byte:0,end_byte:1}};}
function pair(a,b,role){return {...(role?{role}:{}),base:role==='owner-context'?null:(a.baseFile||b.baseFile),a,b,expect:{},changedSpan:false};}
function readyStats({group={},qualifiedGroup={},b2Pairs={},offered={}}={}){
 return {b2:{offeredByShape:offered,qualifiedByShape:b2Pairs,offeredPairsByShape:b2Pairs,bodylessGroupByShape:group,qualifiedBodylessGroupByShape:qualifiedGroup},
  b3:{byShape:Object.fromEntries(shapes.map(s=>[s,30])),qualifiedByShape:Object.fromEntries(shapes.map(s=>[s,30])),bodylessGroupByShape:group,qualifiedBodylessGroupByShape:qualifiedGroup},
  b5:{byShape:Object.fromEntries(shapes.map(s=>[s,30])),qualifiedByShape:Object.fromEntries(shapes.map(s=>[s,30])),bodylessGroupByShape:group,qualifiedBodylessGroupByShape:qualifiedGroup},
  b6:{byShape:Object.fromEntries(shapes.map(s=>[s,30])),qualifiedByShape:Object.fromEntries(shapes.map(s=>[s,30])),bodylessGroupByShape:group,qualifiedBodylessGroupByShape:qualifiedGroup},
  b8:{offeredByShape:offered,bodylessGroupByShape:group,qualifiedBodylessGroupByShape:group}};
}

test('many refused generated files from one selected base count once against the campaign base guard',()=>{
 const plan={base:bases(101),bars:{b3:[pair(side('v1.ts','source-0-0.ts'),side('v2.ts','source-0-0.ts'))]}};
 const bars=resourceBars({'source-0-0.ts':1,'v1.ts':1,'v2.ts':1});
 const guard=applyCampaignResourceGuard(bars,plan);
 assert.equal(guard.selectedBaseFiles,101); assert.equal(guard.refusedBaseFiles,1);
 assert.equal(guard.baseFileShare,1/101); assert.equal(guard.baseFileTripped,false); assert.equal(guard.tripped,true);
 assert.equal(bars.b3.perShape.class.state,'PASS');
});
test('base guard applies when its share is over one percent even while the legacy generated-file share is under',()=>{
 const selected=bases(100),pairs=selected.map((row,i)=>pair(side(`v${i}a.ts`,row.filename),side(`v${i}b.ts`,row.filename)));
 const refused={'v0a.ts':1,'v1a.ts':1};
 const plan={base:selected,bars:{b3:pairs}};
 const bars=resourceBars(refused);
 const guard=applyCampaignResourceGuard(bars,plan);
 assert.equal(guard.share,2/300); assert.equal(guard.tripped,false);
 assert.equal(guard.baseFileShare,2/100); assert.equal(guard.baseFileTripped,true);
 assert.equal(bars.b3.perShape.function.state,'INCONCLUSIVE');
});

test('3 of 250 refused bases in one bar reconcile to 3 of 665 for the campaign',()=>{
 const selected=bases(665),pairs=selected.slice(0,250).map((row,i)=>pair(side(`v${i}a.ts`,row.filename),side(`v${i}b.ts`,row.filename)));
 const refused={'v0a.ts':1,'v1a.ts':1,'v2a.ts':1};
 const plan={base:selected,bars:{b3:pairs}};
 const bars=resourceBars(refused);
 const guard=applyCampaignResourceGuard(bars,plan);
 assert.deepEqual(bars.b3.baseFileResource,{files:250,refused:3,share:3/250});
 assert.deepEqual(bars.b3.perShape.function.baseFileResource,{files:250,refused:3,share:3/250});
 assert.equal(guard.selectedBaseFiles,665); assert.equal(guard.refusedBaseFiles,3);
 assert.equal(guard.baseFileShare,3/665); assert.equal(guard.baseFileTripped,false);
});

test('base metrics and the campaign decision recompute after serializing and rereading the result bars',()=>{
 const selected=bases(665),pairs=selected.slice(0,250).map((row,i)=>pair(side(`v${i}a.ts`,row.filename),side(`v${i}b.ts`,row.filename)));
 const plan={base:selected,bars:{b3:pairs}};
 const bars=resourceBars({'v0a.ts':1,'v1a.ts':1,'v2a.ts':1});
 const first=applyCampaignResourceGuard(bars,plan);
 assert.deepEqual(bars.b3.baseFileResource,{files:250,refused:3,share:3/250});
 assert.deepEqual(bars.b3.perShape.function.baseFileResource,{files:250,refused:3,share:3/250});
 const reread=JSON.parse(JSON.stringify(bars));
 const second=applyCampaignResourceGuard(reread,plan);
 assert.deepEqual(second,first);
 assert.deepEqual(reread.b3.baseFileResource,{files:250,refused:3,share:3/250});
 assert.deepEqual(reread.b3.perShape.function.baseFileResource,{files:250,refused:3,share:3/250});
 assert.deepEqual(reread.b3.campaignBaseFileResource,{selected:665,refused:3,share:3/665,tripped:false});
 assert.deepEqual(reread,bars);
});

test('a refused pair file marks its source base refused even when the base read completed',()=>{
 const plan={base:bases(20),bars:{b3:[pair(side('variant-a.ts','source-0-4.ts'),side('variant-b.ts','source-0-4.ts'))]}};
 const guard=applyCampaignResourceGuard(resourceBars({'variant-a.ts':1}),plan);
 assert.equal(guard.refusedBaseFiles,1); assert.equal(guard.baseFileShare,1/20);
});

test('per-bar and per-shape base refusal counts sit beside the file share',()=>{
 const a=side('variant-a.ts','source-0.ts'),b=side('variant-b.ts','source-0.ts');
 const input=pair(a,b);
 const product=()=>({inProcess:{error:null,spans:new Map(),skip:null,resource:true},transportMismatch:false,resource:true});
 const result=comparePairs([input],new Map([[a.file,product()],[b.file,product()]]),'b3',
  {minima:{b2:1,b3:1,b5:1,b6:1,b8:1},cappedShapes:{}},[]);
 assert.deepEqual(result.baseFileResource,{files:1,refused:1,share:1});
 assert.deepEqual(result.perShape.function.baseFileResource,{files:1,refused:1,share:1});
 assert.equal(result.resourceShare,1);
});

test('graded-file refusal share excludes owner controls while preserving the legacy share',()=>{
 const ordinaryA=side('ordinary-a.ts','base-a.ts','class'),ordinaryB=side('ordinary-b.ts','base-a.ts','class');
 const controlA=side('owner-a.ts',null,'class'),controlB=side('owner-b.ts',null,'class');
 const pairs=[pair(ordinaryA,ordinaryB),pair(controlA,controlB,'owner-context')];
 const products=new Map([
  ['ordinary-a.ts',{inProcess:{error:null,spans:new Map(),skip:null,resource:true},resource:true}],
  ['ordinary-b.ts',{inProcess:{error:null,spans:new Map(),skip:null,resource:false},resource:false}],
  ['owner-a.ts',{inProcess:{error:null,spans:new Map(),skip:null,resource:false},resource:false}],
  ['owner-b.ts',{inProcess:{error:null,spans:new Map(),skip:null,resource:false},resource:false}],
 ]);
 const result=comparePairs(pairs,products,'b3',{minima:{b2:1,b3:1,b5:1,b6:1,b8:1},cappedShapes:{}},[]);
 assert.equal(result.resourceShare,1/4,'legacy file share still counts all four paths');
 assert.deepEqual(result.gradedFileResource,{files:2,refused:1,share:1/2});
 const bars=resourceBars({});
 bars.b3={...bars.b3,resourceFiles:{'ordinary-a.ts':1}};
 bars.b8={...bars.b8,resourceFiles:{'base-a.ts':1}};
 const guardPlan={base:[{filename:'base-a.ts'},{filename:'base-b.ts'},{filename:'owner-a.ts',control:true}],
  bars:{b3:pairs}};
 applyCampaignResourceGuard(bars,guardPlan);
 assert.deepEqual(bars.b3.gradedFileResource,{files:2,refused:1,share:1/2});
 assert.deepEqual(bars.b8.gradedFileResource,{files:2,refused:1,share:1/2});
 const reread=JSON.parse(JSON.stringify(bars));
 applyCampaignResourceGuard(reread,guardPlan);
 assert.deepEqual(reread.b3.gradedFileResource,{files:2,refused:1,share:1/2});
 assert.deepEqual(reread.b8.gradedFileResource,{files:2,refused:1,share:1/2});
});

test('B2 variant paths map to selected bases and the owner-control files stay outside the denominator',()=>{
 const plan={base:[...bases(100),{filename:'owner-control-a.ts',control:true},{filename:'owner-control-b.ts',control:true}],bars:{b2:[pair(side('b2-left.ts','source-0-0.ts'),side('b2-right.ts','source-0-0.ts')),pair(side('owner-control-a.ts',null),side('owner-control-b.ts',null),'owner-context')]}};
 const guard=applyCampaignResourceGuard(resourceBars({'b2-left.ts':1,'owner-control-a.ts':1}),plan);
 assert.equal(guard.selectedBaseFiles,100); assert.equal(guard.refusedBaseFiles,1); assert.equal(guard.controlRefused,true);
});

test('bodyless group 16 plus 14 passes the pair-bar preflight as one group',()=>{
 const stats=readyStats({group:{function:16,method:14},qualifiedGroup:{function:16,method:14}});
 const caps=cappedShapes(stats,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]);
 for(const bar of ['b3','b5','b6']){assert(!caps[bar].includes('function'));assert(!caps[bar].includes('method'));}
 const shapeStats=Object.fromEntries(shapes.map(s=>[s,{graded:30,issues:0,bodyless:s==='function'?16:s==='method'?14:0,capped:false}]));
 const bar={files:300,graded:300,shapeStats,resourceFiles:{},equalChanged:{},issues:{}};
 finalize(bar,'b3',{minima:{b3:300},cappedShapes:{}});
 assert.equal(bar.perShape.function.state,'PASS');assert.equal(bar.perShape.method.state,'PASS');assert.equal(bar.bodylessGroup.graded,30);
});

test('bodyless group 30 plus none passes without requiring 30 from the absent shape',()=>{
 const stats=readyStats({group:{function:30},qualifiedGroup:{function:30}});
 const caps=cappedShapes(stats,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]);
 for(const bar of ['b3','b5','b6']){assert(!caps[bar].includes('function'));assert(!caps[bar].includes('method'));}
 const shapeStats=Object.fromEntries(shapes.map(s=>[s,{graded:30,issues:0,bodyless:s==='function'?30:0,capped:false}]));
 const bar={files:300,graded:300,shapeStats,resourceFiles:{},equalChanged:{},issues:{}};
 finalize(bar,'b3',{minima:{b3:300},cappedShapes:{}});
 assert.equal(bar.perShape.function.state,'PASS');assert.equal(bar.perShape.method.state,'PASS');
});

test('61 bodyless pairs split 40 and 21 satisfy the shared B2 and B8 supply group',()=>{
 const offered=Object.fromEntries(shapes.map(s=>[s,61]));
 const stats=readyStats({group:{function:40,method:21},qualifiedGroup:{function:40,method:21},offered,b2Pairs:offered});
 const caps=cappedShapes(stats,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]);
 for(const bar of ['b2','b8']){assert(!caps[bar].includes('function'));assert(!caps[bar].includes('method'));}
});

test('top-up uses the strict size boundary and matches preflight pair qualification',()=>{
 const scratch=scratchDir();
 const source=fs.mkdtempSync(path.join(scratch,'lx54e-t170-size-'));
 for(const [name,size] of [['large.ts',500000],['small.ts',499999],['side.ts',1]]){fs.writeFileSync(path.join(source,name),'');fs.truncateSync(path.join(source,name),size);}
 const pool=[]; const queues=[{rows:[{bytes:[500000,1],files:['large.ts','side.ts']},{bytes:[499999,1],files:['small.ts','side.ts']}],at:0}];
 const draw=q=>q.rows[q.at++]||null; const qualifies=x=>x.bytes.every(n=>n<500000);
 const result=topUpPool(pool,queues,{target:1,count:xs=>xs.filter(qualifies).length,eligible:()=>true,draw,qualifies});
 assert.equal(result.added,1); assert.deepEqual(pool[0].bytes,[499999,1]);
 const toPair=x=>pair(side(x.files[0],'base.ts'),side(x.files[1],'base.ts'));
 const native=nativeStats(queues[0].rows.map(toPair),source);
 assert.equal(native.qualifiedByShape.function,1);assert.equal(native.offeredPairsByShape.function,2);
});

test('a high per-bar refusal share does not trip when the campaign base-file share is under one percent',()=>{
 const stat={files:250,resourceFiles:{a:1,b:1,c:1},shapeStats:Object.fromEntries(shapes.map(s=>[s,{graded:30,issues:0,bodyless:0,capped:false}]))};
 finalize(stat,'b3',{minima:{b3:1},cappedShapes:{}});
 assert.equal(stat.perShape.class.state,'PASS');
 const guard=applyCampaignResourceGuard(resourceBars({'source-0-0.ts':1,'source-0-1.ts':1,'source-0-2.ts':1}),{base:bases(665),bars:{}});
 assert.equal(guard.baseFileTripped,false); assert.equal(guard.baseFileShare,3/665);
});

test('a refused control is an issue that fails every campaign shape',()=>{
 const plan={base:[...bases(10),{filename:'separator-control.ts',control:true}],bars:{}};
 const guard=applyCampaignResourceGuard(resourceBars({'separator-control.ts':1}),plan);
 const states=campaignShapeStatesWithControl(resourceBars({}),guard.controlRefused);
 assert.deepEqual(Object.values(states),Array(shapes.length).fill('FAIL'));
});

test('a resource-refused whole-file control is recorded before the native-withhold return',()=>{
 const stat={issues:{},shapeStats:Object.fromEntries(shapes.map(shape=>[shape,{issues:0}])),
  nativeRefusedGrammarAccepted:{files:0,records:0,withNode:0,withBody:0,withSignature:0,withContext:0}};
 const row={error:null,result:{incomplete:true,notes:["extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached"],symbols:[]}},log=[];
 gradeNode({filename:'native-control.ts',control:true,reason:'native-parse-refusal',grammatical:true,shape:[]},row,row,stat,log);
 assert.equal(stat.controlResourceRefused,true);
 assert(log.some(item=>item.error==='resource-refused-control'));
 assert.deepEqual(Object.values(operationalShapeVerdict(log)),Array(shapes.length).fill('FAIL'));
 const bars=resourceBars({}); bars.b8.controlResourceRefused=stat.controlResourceRefused;
 const guard=applyCampaignResourceGuard(bars,{base:[],bars:{}});
 assert.equal(guard.controlRefused,true);
 assert.deepEqual(Object.values(campaignShapeStatesWithControl(bars,guard.controlRefused)),Array(shapes.length).fill('FAIL'));
});

test('selected B8 resource refusal is persisted before a native-withhold return',()=>{
 const stat={files:50,issues:{},shapeStats:Object.fromEntries(shapes.map(shape=>[shape,{issues:0,graded:30,bodyless:0,capped:false}])),
  nativeRefusedGrammarAccepted:{files:0,records:0,withNode:0,withBody:0,withSignature:0,withContext:0},resourceFiles:{}};
 const row={error:null,result:{incomplete:true,notes:["extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached"],symbols:[]}},log=[];
 gradeNode({filename:'selected-withheld.ts',reason:'native-parse-refusal',grammatical:true,shape:[]},row,row,stat,log);
 assert.equal(stat.baseResourceFiles['selected-withheld.ts'],1);
 assert.equal(stat.resourceFiles['selected-withheld.ts'],undefined,'the new observation must not alter the legacy file counter');
 finalize(stat,'b8',{minima:{b8:1},cappedShapes:{}});
 assert.equal(stat.resourceShare,0,'legacy share remains unchanged');
 const bars=resourceBars({}); bars.b8={...bars.b8,files:50,resourceFiles:stat.resourceFiles,resourceShare:stat.resourceShare};
 bars.b8.baseResourceFiles=stat.baseResourceFiles;
 const guard=applyCampaignResourceGuard(bars,{base:[...bases(49),{filename:'selected-withheld.ts',shape:[]}],bars:{}});
 assert.equal(guard.refused,0); assert.equal(guard.share,0); assert.equal(guard.tripped,false);
 assert.equal(guard.refusedBaseFiles,1); assert.equal(guard.baseFileShare,1/50); assert.equal(guard.baseFileTripped,true);
 const reread=JSON.parse(JSON.stringify(bars));
 assert.deepEqual(applyCampaignResourceGuard(reread,{base:[...bases(49),{filename:'selected-withheld.ts',shape:[]}],bars:{}}),guard);
 assert.equal(reread.b8.campaignResourceShare,0);
 assert.equal(reread.b8.gradedFileResource.refused,1);
});

test('gradePairs spools actual owner transport states before a later batch stops',()=>{
 const scratch=scratchDir();
 const source=fs.mkdtempSync(path.join(scratch,'lx54e-t170-owner-stop-'));
 const reader=path.join(source,'reader.cjs');
 fs.writeFileSync(reader,`#!/usr/bin/env node\nconst args=process.argv.slice(2),at=args.indexOf('-root'),files=args.slice(at+2),inProcess=args.includes('-in-process');\nif(files.some(file=>file.startsWith('late-'))) process.exit(2);\nconst refused=\"extractor error: the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached\";\nconst rows=files.map(path=>({path,result:path==='owner-a.ts'||(path==='owner-one-sided.ts'&&inProcess)?{incomplete:true,notes:[refused],symbols:[]}:{dialect:'typescript',symbols:[]}}));\nprocess.stdout.write(JSON.stringify({schema_version:1,files:rows}));\n`);
 fs.chmodSync(reader,0o755);
 const owner=pair(side('owner-a.ts',null,'class'),side('owner-b.ts',null,'class'),'owner-context');
 const oneSided=pair(side('owner-one-sided.ts',null,'class'),side('owner-one-sided-peer.ts',null,'class'),'owner-context');
 const pairs=[owner,oneSided];
 for(let i=0;i<14;i++) pairs.push(pair(side(`ordinary-${i}-a.ts`,`base-${i}.ts`,'class'),side(`ordinary-${i}-b.ts`,`base-${i}.ts`,'class')));
 pairs.push(pair(side('late-a.ts','late-base.ts','class'),side('late-b.ts','late-base.ts','class')));
 const options={reader},receipt={minima:{b2:1,b3:1,b5:1,b6:1,b8:1},cappedShapes:{}};
 const log=[];
 assert.throws(()=>gradePairs(pairs,'b3',options,source,receipt,log),/product reader did not complete the batch/);
 const refusals=log.filter(item=>item.error==='resource-refused-control');
 assert.equal(refusals.length,1);
 assert.equal(refusals[0].file,'owner-a.ts');
 assert.deepEqual(refusals[0].observed,{inProcess:'incomplete',worker:'incomplete'});
 const mismatches=log.filter(item=>item.error==='transport-mismatch'&&item.unscoped===true);
 assert.equal(mismatches.length,1);
 assert.equal(mismatches[0].file,'owner-one-sided.ts');
 assert.deepEqual(mismatches[0].observed,{inProcess:'incomplete',worker:'read'});
 assert(!log.some(item=>item.error==='resource-refused-control'&&item.file==='owner-one-sided.ts'));
 assert.deepEqual(Object.values(operationalShapeVerdict(log)),Array(shapes.length).fill('FAIL'));
 const completedLog=[],completed=gradePairs(pairs.slice(0,-1),'b3',options,source,receipt,completedLog);
 assert.equal(completed.issues['transport-mismatch'],1);
 assert(!Object.hasOwn(completed.resourceFiles,'owner-one-sided.ts'));
 assert(completedLog.some(item=>item.error==='transport-mismatch'&&item.pair?.a.file==='owner-one-sided.ts'));
});

test('legacy file share intersects the original selected paths and keeps its coverage fallback',()=>{
 const plan={base:[{filename:'selected-base.ts'}],bars:{b3:[pair(side('selected-side.ts','selected-base.ts'),side('other-side.ts','selected-base.ts'))]}};
 const guard=applyCampaignResourceGuard(resourceBars({'selected-side.ts':1,'outside-selected.ts':1}),plan);
 assert.deepEqual({files:guard.files,refused:guard.refused,share:guard.share},{files:3,refused:1,share:1/3});
 const fallbackBars=resourceBars({}); fallbackBars.b8.files=4; fallbackBars.b8.resourceFiles={'outside-selected.ts':1};
 const fallback=applyCampaignResourceGuard(fallbackBars,{base:[],bars:{}});
 assert.deepEqual({files:fallback.files,refused:fallback.refused,share:fallback.share},{files:4,refused:0,share:0});
});

test('no-plan legacy file share falls back to all refused files',()=>{
 const bars=resourceBars({}); bars.b8.files=4; bars.b8.resourceFiles={'refused-a.ts':1,'refused-b.ts':1};
 const guard=applyCampaignResourceGuard(bars,null);
 assert.deepEqual({files:guard.files,refused:guard.refused,share:guard.share},{files:4,refused:2,share:0.5});
});

test('top-up counts are separate and leave the original redistributed count unchanged',()=>{
 const allocation={redistributed:7}; const pool=[]; const queues=[{rows:[1,2,3],at:0}];
 const result=topUpPool(pool,queues,{target:3,count:xs=>xs.length,eligible:()=>true,draw:q=>q.rows[q.at++]||null,qualifies:()=>true});
 assert.equal(result.added,3); assert.equal(allocation.redistributed,7);
});

test('top-up does not let a nested supplemental pair satisfy a primary-shape floor',()=>{
 const primary=pair(side('class-a.ts','base-a.ts','class'),side('class-b.ts','base-a.ts','class'));
 const nested=pair(side('method-a.ts','base-a.ts','method'),side('method-b.ts','base-a.ts','method'),'enclosing');
 const candidate=pair(side('method-c.ts','base-b.ts','method'),side('method-d.ts','base-b.ts','method'));
 const attempt=(files,pairs)=>({files,pairs}),pool=[attempt([['base-a.ts','x']],[primary,nested])];
 const queues=[{rows:[attempt([['base-b.ts','x']],[candidate])],at:0}];
 const qualified=sample=>sample.files.every(([,text])=>Buffer.byteLength(text)<500000);
 const count=()=>countQualifiedPrimaryPairs(pool,qualified,p=>p.a.shape==='method');
 const result=topUpPool(pool,queues,{target:1,count,eligible:()=>true,draw:q=>q.rows[q.at++]||null,
  qualifies:sample=>qualified(sample)&&sample.pairs.some(p=>!p.role&&p.a.shape==='method')});
 assert.equal(count(),1); assert.equal(result.added,1);
});

test('bodyless top-up resumes each queue independently after a cross-queue draw',()=>{
 const row={id:'one-bodyless-declaration'},drawn=new Set([row]);
 const signature={rows:[row],subgroup:[row],cursor:1,subgroupCursor:0,topUpSubgroupCursor:0,attempted:new Set([row])};
 const context={rows:[row],subgroup:[row],cursor:1,subgroupCursor:0,topUpSubgroupCursor:0,attempted:new Set()};
 assert.equal(nextQueueRow(signature,drawn,true,true),null,'a queue skips its own prior draw');
 assert.equal(nextQueueRow(context,drawn,true,true),row,'the next queue keeps its own cursor and attempted set');
 assert.equal(nextQueueRow(context,drawn,true,true),null,'one queue still skips its own attempted row');
});

test('bodyless group top-up reaches 30 with a distinct pair from a cross-queue row',()=>{
 const row={id:'bodyless-function'},drawn=new Set([row]);
 const signature={mode:'signature',rows:[row],subgroup:[row],cursor:1,subgroupCursor:1,topUpSubgroupCursor:0,attempted:new Set([row])};
 const context={mode:'context',rows:[row],subgroup:[row],cursor:1,subgroupCursor:0,topUpSubgroupCursor:0,attempted:new Set()};
 assert.equal(nextQueueRow(context,drawn,true,false),null,'initial reserve skips the row already reserved by another queue');
 assert.equal(context.subgroupCursor,1); assert.equal(context.attempted.has(row),false);
 const seed=Array.from({length:29},(_,i)=>({pairs:[pair(side(`old-a-${i}.ts`,`old-${i}.ts`,'function',true),side(`old-b-${i}.ts`,`old-${i}.ts`,'function',true))],files:[]}));
 const added=pair(side('context-a.ts','context-base.ts','function',true),side('context-b.ts','context-base.ts','function',true));
 const count=pool=>pool.reduce((n,attempt)=>n+attempt.pairs.filter(p=>!p.role&&['function','method'].includes(p.a.shape)&&p.a.bodyless&&p.b.bodyless).length,0);
 const result=topUpPool(seed,[signature,context],{target:30,count,eligible:q=>q.mode!=='body',
  draw:q=>nextQueueRow(q,drawn,true,true)?{pairs:[added],files:['context-a.ts','context-b.ts']}:null,
  qualifies:attempt=>attempt.files.length===2&&attempt.pairs.some(p=>!p.role&&p.a.bodyless&&p.b.bodyless)});
 assert.equal(result.count,30); assert.equal(result.added,1);
 assert.equal(seed.at(-1).pairs[0].a.file,'context-a.ts');
});

test('large-file bodyless supply is topped up from small files without moving prior draws',()=>{
 const original=[{id:'large',bytes:[700000,1],bodyless:true},{id:'old-small',bytes:[10,10],bodyless:true}];
 const pool=[...original], queues=[{rows:[{id:'new-small-1',bytes:[12,12],bodyless:true},{id:'new-small-2',bytes:[13,13],bodyless:true}],at:0}];
 const draw=q=>q.rows[q.at++]||null, qualifies=x=>x.bytes.every(n=>n<500000);
 const result=topUpPool(pool,queues,{target:3,count:xs=>xs.filter(x=>x.bodyless&&qualifies(x)).length,eligible:()=>true,draw,qualifies});
 assert.deepEqual(pool.slice(0,2),original); assert.deepEqual(pool.slice(2).map(x=>x.id),['new-small-1','new-small-2']); assert.equal(result.added,2);
});

test('a shape with 20 counted pairs tops up to 30',()=>{
 const pool=Array.from({length:20},(_,i)=>({id:`old-${i}`,bytes:[5,5]}));
 const queues=[{rows:Array.from({length:10},(_,i)=>({id:`new-${i}`,bytes:[6,6]})),at:0}];
 topUpPool(pool,queues,{target:30,count:xs=>xs.filter(x=>x.bytes.every(n=>n<500000)).length,eligible:()=>true,draw:q=>q.rows[q.at++]||null,qualifies:x=>x.bytes.every(n=>n<500000)});
 assert.equal(pool.length,30);
});

test('B2 supply counts 61 pairs as passing and 31 as short',()=>{
 const scratch=scratchDir();
 const source=fs.mkdtempSync(path.join(scratch,'lx54e-t170-b2-'));
 for(const name of ['a.ts','b.ts'])fs.writeFileSync(path.join(source,name),'x');
 const stats=n=>nativeStats(Array.from({length:n},(_,i)=>pair(side('a.ts','source.ts'),side('b.ts','source.ts'))),source);
 assert.equal(stats(61).offeredPairsByShape.function,61);
 assert.equal(stats(31).offeredPairsByShape.function,31);
 const enough=readyStats({b2Pairs:{function:61},group:{function:61},qualifiedGroup:{function:61}}), short=readyStats({b2Pairs:{function:31},group:{function:61},qualifiedGroup:{function:61}});
 assert(!cappedShapes(enough,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]).b2.includes('function'));
 assert(cappedShapes(short,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]).b2.includes('function'));
});

test('production mutation sampler tops up every shape after redistribution',()=>{
 const sources={
  class:i=>`class C${i} { method${i}() { return ${i}; } }\n`,
  enum:i=>`enum E${i} { A = ${i}, B = ${i+1} }\n`,
  function:i=>`function f${i}(x: number): number;\n`,
  'function-variable':i=>`const fv${i} = (x: number): number => x + ${i};\n`,
  interface:i=>`interface I${i} { value${i}: string; }\n`,
  method:i=>`abstract class M${i} { abstract method${i}(): number; }\n`,
  type:i=>`type T${i} = { value: ${i} };\n`,
  variable:i=>`const v${i} = ${i};\n`,
 };
 const population=[];
 for(const shape of shapes) for(let i=0;i<(shape==='class'?100:60);i++) {
  const largePrefix=shape==='class'?80:20;
  const suffix=i<largePrefix?'/*'+('x'.repeat(400)+'\n').repeat(1247)+'*/\n':'';
  const file=`${shape}-${i}.ts`,text=sources[shape](i)+suffix,sf=native.parse(file,text).sf;
  const entry=native.list(sf).find(row=>!row.reason&&row.shape===shape);
  assert(entry,`fixture extraction ${shape}`);
  if(shape==='class'&&i===0) {
   assert(Buffer.byteLength(sf.text)>=500000,'large class fixture exceeds cap');
   assert.equal(predictedSkip(Buffer.from(sf.text)),null,'large fixture remains a valid sampled input');
  }
  population.push({file,filename:`base-${file}`,sf,entry,eligible:[entry]});
 }
 const result=mutation('b3',population);
 const counts=Object.fromEntries(shapes.map(shape=>[shape,0]));
 const supplements=Object.fromEntries(shapes.map(shape=>[shape,0]));
 let bodylessGroup=0;
 for(const attempt of result.pool) {
  const qualified=attempt.files.every(([,text])=>Buffer.byteLength(text)<500000);
  if(!qualified) continue;
  for(const pair of attempt.pairs.filter(pair=>pair.role)) if(Object.hasOwn(supplements,pair.a.shape)) supplements[pair.a.shape]++;
  for(const pair of attempt.pairs.filter(pair=>!pair.role)) {
   if(Object.hasOwn(counts,pair.a.shape)) counts[pair.a.shape]++;
   if(['function','method'].includes(pair.a.shape)&&pair.a.bodyless&&pair.b.bodyless) bodylessGroup++;
  }
 }
 for(const shape of shapes) assert(counts[shape]>=30,`${shape} qualified pair floor: ${counts[shape]} / ${JSON.stringify(result.allocation.topUp)}`);
 assert(bodylessGroup>=30,'pooled function/method bodyless pair floor');
 assert(result.allocation.redistributed>0,'fixture exercises redistribution before top-up');
 assert.equal(result.pool.length,result.allocation.nominal-result.allocation.unfilled+
   result.allocation.topUp.bodylessGroup+Object.values(result.allocation.topUp.byShape).reduce((sum,count)=>sum+count,0),
   'top-up additions are reported separately from redistribution');
 assert(result.allocation.topUp.byShape.class>0,`non-function production shape top-up: ${JSON.stringify(counts)} / ${JSON.stringify(result.allocation.topUp)}`);
});
