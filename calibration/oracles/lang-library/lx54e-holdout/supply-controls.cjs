'use strict';
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {nativeStats,cappedShapes}=require('./holdout.cjs');
const {shapes}=require('./protocol.cjs');
const scratch=process.argv[2];if(!scratch)throw Error('provide workspace scratch directory');
const root=fs.mkdtempSync(path.join(scratch,'lx54e-supply-'));
const source=path.join(root,'source');fs.mkdirSync(source);
for(const [name,size] of [['small-a.ts',499999],['small-b.ts',499999],['large-a.ts',500000],['large-b.ts',500000]]){
 const p=path.join(source,name);fs.writeFileSync(p,'');fs.truncateSync(p,size);
}
function pairs(shape,count,prefix,files,bodyless){return Array.from({length:count},(_,i)=>({
 a:{file:files[0],shape,span:{start_byte:i*2,end_byte:i*2+1},bodyless},
 b:{file:files[1],shape,span:{start_byte:i*2+1,end_byte:i*2+2},bodyless},
 expect:{},changedSpan:false
}));}
const b2=[...pairs('function',61,'f',['small-a.ts','small-b.ts'],true),...pairs('method',61,'m',['large-a.ts','large-b.ts'],true)];
const b2stats=nativeStats(b2,source);
assert.equal(b2stats.offeredByShape.function,122);
assert.equal(b2stats.offeredByShape.method||0,0);
assert.equal(b2stats.bodylessByShape.function,61);
assert.equal(b2stats.bodylessByShape.method||0,0);
const b3stats=nativeStats([...pairs('function',30,'f',['small-a.ts','small-b.ts'],true),...pairs('method',30,'m',['large-a.ts','large-b.ts'],true)],source);
assert.equal(b3stats.qualifiedByShape.function,30);
assert.equal(b3stats.qualifiedByShape.method||0,0);
const allShapes=Object.fromEntries(shapes.map(shape=>[shape,61]));
const bodylessSplit={function:40,method:21};
const pairSample=()=>({byShape:allShapes,qualifiedByShape:allShapes,bodylessGroupByShape:bodylessSplit,
 qualifiedBodylessGroupByShape:bodylessSplit,offeredByShape:{},bodylessByShape:{}});
const b2Ready={...b2stats,qualifiedByShape:allShapes,qualifiedBodylessGroupByShape:bodylessSplit};
const b8={offeredByShape:allShapes,bodylessGroupByShape:bodylessSplit};
const caps=cappedShapes({b2:b2Ready,b3:pairSample(),b5:pairSample(),b6:pairSample(),b8},[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}]);
for(const bar of ['b2','b3','b5','b6','b8']){assert(!caps[bar].includes('function'),bar+' incorrectly caps function');assert(!caps[bar].includes('method'),bar+' incorrectly caps method');}
for(const bar of ['b2','b8']) {
 const short={...b8,offeredByShape:allShapes,bodylessGroupByShape:{function:30}};
 const candidate=bar==='b2'?{...b2Ready,qualifiedBodylessGroupByShape:{function:30}}:short;
 const rows={b2:bar==='b2'?candidate:b2Ready,b3:pairSample(),b5:pairSample(),b6:pairSample(),b8:bar==='b8'?candidate:b8};
 assert(cappedShapes(rows,[{counts:{capEligibleByShape:Object.fromEntries(shapes.map(s=>[s,60]))}}])[bar].includes('method'),bar+' must cap a short pooled group');
}
console.log('D8 byte boundary, pair-counted B2 supply, pooled bodyless group and seeded caps passed.');
