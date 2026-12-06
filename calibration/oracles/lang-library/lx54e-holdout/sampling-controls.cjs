'use strict';

const assert = require('node:assert/strict');
const native = require('./native.cjs');
const { mutation } = require('./mutations.cjs');

function fixtures(bodyless, bodied) {
  return Array.from({length:bodyless+bodied},(_,i)=>{
    const file = 'fixture-' + i + '.ts';
    const decl = i<bodyless ? `function f${i}(x: number): number;\n` :
      `function f${i}(x: number): number { return ${i}; }\n`;
    const sf = native.parse(file,decl).sf;
    const entry = native.list(sf).find(n=>!n.reason);
    assert(entry);
    return {file,sf,entry,eligible:[entry]};
  });
}

const population=fixtures(40,120);
for (const [bar,allotment] of [['b3',336],['b5',320],['b6',352]]) {
  const result=mutation(bar,population);
  const bodyless=result.pool.map(c=>c.pairs[0]).filter(p=>p.a.bodyless&&p.b.bodyless);
  // The original native name disambiguates these test declarations across variants.
  assert(new Set(bodyless.map(p=>p.a.name)).size>=30,bar+' bodyless unique floor');
  assert.equal(result.pool.length,allotment,bar+' pooled allotment');
  assert.equal(result.allocation.bodylessPopulation,40);
  assert(result.allocation.redistributed>0,bar+' redistribution');
  assert.equal(Object.values(result.shapeAccept.function).reduce((a,b)=>a+b,0),allotment);
  const repeat=mutation(bar,population);
  assert.deepEqual(repeat,result,bar+' seeded replay');
}
const enumFile='single-enum.ts';
const enumSF=native.parse(enumFile,'enum Only { One = 1 }\n').sf;
const enumDecl=native.list(enumSF).find(n=>!n.reason);
const redistributed=mutation('b3',[
  ...fixtures(0,160), {file:enumFile,sf:enumSF,entry:enumDecl,eligible:[enumDecl]},
]);
assert.equal(redistributed.pool.length,336);
assert(redistributed.allocation.unfilledByShape.enum>0);
assert(Object.values(redistributed.shapeAccept.enum).reduce((a,b)=>a+b,0)<30);
const scarce=mutation('b3',fixtures(4,2));
assert.equal(scarce.allocation.bodylessUniqueDrawn,4);
assert(scarce.pool.length<300);
assert.equal(scarce.allocation.unfilled,336-scarce.pool.length);
console.log('T52 bodyless stratum, cross-shape redistribution, genuine shortage and deterministic seeds pass.');
