'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {createHash}=require('node:crypto');
const {verifyCarryProof,applyCampaignResourceGuard,bindFrozenPopulation}=require('./grade.cjs');
const {shapes,cellVerdict}=require('./protocol.cjs');
const scratch=process.argv[2];if(!scratch)throw Error('provide workspace scratch directory');
const root=fs.mkdtempSync(path.join(scratch,'lx54e-carry-'));
const prior=path.join(root,'prior'),regrade=path.join(root,'regrade');fs.mkdirSync(prior);fs.mkdirSync(regrade);
const hash=b=>createHash('sha256').update(b).digest('hex');
const write=(p,v)=>fs.writeFileSync(p,v,{mode:0o600});
const allPass=Object.fromEntries(shapes.map(s=>[s,'PASS']));
// The prior plan is in the sealed frame (plan-reader.cjs FRAME), which the reader requires.
const plan={version:1,manifest:'manifest-digest',runtime:'runtime-digest',instrument:'old-instrument',subjects:[],inputDigests:{},nativeFacts:{},
  bars:Object.fromEntries(['b2','b3','b5','b6'].map(key=>[key,[{fixture:key,
    a:{file:'source-0-0.ts'},b:{file:'source-0-0.ts'}}]])),base:[{filename:'source-0-0.ts',shape:[]}],
  cappedShapes:Object.fromEntries(['b2','b3','b5','b6','b8'].map(key=>[key,[]]))};
const planBytes=Buffer.from(JSON.stringify(plan)+'\n');write(path.join(prior,'private-plan.json'),planBytes);
const pins=[{slot:1,commit:'a'.repeat(40),pathDigest:'b'.repeat(64),files:1}];
const priorReader={commit:'c'.repeat(40),sha256:'d'.repeat(64)};
const reader={commit:'e'.repeat(40),sha256:'f'.repeat(64)};
const receipt={plan:hash(planBytes),manifest:plan.manifest,instrument:'old-instrument',subjects:pins};
const receiptBytes=Buffer.from(JSON.stringify(receipt));write(path.join(prior,'preflight.json'),receiptBytes);
const row=JSON.stringify({path:'source-0-0.ts',result:{symbols:[]}})+'\n';
for(const [dir,name] of [[prior,'campaign-output-inprocess.jsonl'],[prior,'campaign-output-worker.jsonl'],
  [regrade,'campaign-output-inprocess.jsonl'],[regrade,'campaign-output-worker.jsonl']])write(path.join(dir,name),row);
const makeBars=()=>Object.fromEntries(['b2','b3','b5','b6','b8'].map(key=>[key,bindFrozenPopulation({
  state:'pass',perShape:Object.fromEntries(shapes.map(s=>[s,{state:'PASS'}]))},key==='b8'?plan.base:plan.bars[key])]));
const priorBars=makeBars(), priorGuard=applyCampaignResourceGuard(priorBars,plan);
const previous={state:'pass',reader:priorReader,instrument:receipt.instrument,preflight:receipt.plan,bars:priorBars,
  shapeStates:allPass,carried:{},identityCarryVerified:false,cell:'PASS',lx54eVerdict:'PASS',resourceGuard:priorGuard};
const previousBytes=Buffer.from(JSON.stringify(previous));write(path.join(prior,'campaign-result.json'),previousBytes);
const regradeBars=makeBars();
const regradeResult={state:'complete',reader,instrument:'new-instrument',preflight:receipt.plan,bars:regradeBars,shapeStates:allPass};
const regradeBytes=Buffer.from(JSON.stringify(regradeResult));write(path.join(regrade,'regrade-result.json'),regradeBytes);
const priorIn=path.join(prior,'campaign-output-inprocess.jsonl'),priorWorker=path.join(prior,'campaign-output-worker.jsonl');
const afterIn=path.join(regrade,'campaign-output-inprocess.jsonl'),afterWorker=path.join(regrade,'campaign-output-worker.jsonl');
const proof={version:1,identityProven:true,repairedShapes:['function'],carried:Object.fromEntries(shapes.map(s=>[s,true])),shapeStates:allPass,
  prior:{directory:prior,plan:receipt.plan,manifest:receipt.manifest,instrument:receipt.instrument,pins,reader:priorReader,
    result:hash(previousBytes),inProcess:hash(fs.readFileSync(priorIn)),worker:hash(fs.readFileSync(priorWorker)),
    planBytes:hash(planBytes),receipt:hash(receiptBytes)},
  regrade:{plan:receipt.plan,instrument:'new-instrument',pins,reader,result:hash(regradeBytes),
    inProcess:hash(fs.readFileSync(afterIn)),worker:hash(fs.readFileSync(afterWorker)),shapeStates:allPass}};
const proofFile=path.join(regrade,'identity-check.json');write(proofFile,JSON.stringify(proof));
assert.deepEqual(verifyCarryProof(proofFile,reader,'new-instrument'),Object.fromEntries(shapes.map(s=>[s,true])));
const validProof=structuredClone(proof);
const missingPrior={...previous,bars:{...previous.bars}};
const missingRegrade={...regradeResult,bars:{...regradeResult.bars}};
delete missingPrior.bars.b5;
delete missingRegrade.bars.b5;
const missingPriorBytes=Buffer.from(JSON.stringify(missingPrior));
const missingRegradeBytes=Buffer.from(JSON.stringify(missingRegrade));
write(path.join(prior,'campaign-result.json'),missingPriorBytes);
write(path.join(regrade,'regrade-result.json'),missingRegradeBytes);
const missingProof={...validProof,prior:{...validProof.prior,result:hash(missingPriorBytes)},
  regrade:{...validProof.regrade,result:hash(missingRegradeBytes)}};
write(proofFile,JSON.stringify(missingProof));
assert.throws(()=>verifyCarryProof(proofFile,reader,'new-instrument'),/bindings do not match/);
write(path.join(prior,'campaign-result.json'),previousBytes);
write(path.join(regrade,'regrade-result.json'),regradeBytes);
write(proofFile,JSON.stringify(validProof));
const transplanted={reader:priorReader,preflight:receipt.plan,instrument:receipt.instrument,shapeStates:allPass};
const transplantedBytes=Buffer.from(JSON.stringify(transplanted));write(path.join(prior,'campaign-result.json'),transplantedBytes);
proof.prior.result=hash(transplantedBytes);write(proofFile,JSON.stringify(proof));
assert.throws(()=>verifyCarryProof(proofFile,reader,'new-instrument'),/bindings do not match/);
write(path.join(prior,'campaign-result.json'),previousBytes);write(proofFile,JSON.stringify(validProof));
const tampered={...validProof,carried:{...validProof.carried,function:false}};write(proofFile,JSON.stringify(tampered));
assert.throws(()=>verifyCarryProof(proofFile,reader,'new-instrument'),/does not recompute/);
write(proofFile,'true');assert.throws(()=>verifyCarryProof(proofFile,reader,'new-instrument'),/not authenticated/);
console.log('Carry proof binds old bars and verdict to the sealed receipt; recomputed-sidecar transplant and carry tamper controls passed.');
