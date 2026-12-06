'use strict';

const assert = require('node:assert/strict');
const native = require('./native.cjs');
const { record } = require('./pairs.cjs');
const { reshape, ownerControl } = require('./mutations.cjs');
const { comparePairs, fact, gradeNode } = require('./grade.cjs');
const { minima, shapes } = require('./protocol.cjs');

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

const value = byte => 'v1:sha256:' + byte.repeat(64);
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
assert.equal(compare('Box',true).issues['wrong-body'],1);
assert.equal(compare('sibling',true).issues['wrong-body'],1);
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
  const stat = {issues:{},separatorFiles:{},separatorControls:{},offered:0,graded:0,bodyless:0,shapes:{}};
  gradeNode(expectation,inProcess,worker,stat,[]);
  return stat;
}
const product = symbols => ({result:{dialect:'typescript',symbols}});
const accepted = {filename:file,shape:[p]};
const exact = product([symbol(p)]);
assert.equal(b8(accepted,exact,exact).graded,1);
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
console.log('B3 enclosing and sibling controls, owner context, B8 name/kind and both-transport refusal controls passed.');
