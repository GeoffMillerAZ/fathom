'use strict';

const assert = require('node:assert/strict');
const { gradeNode } = require('./grade.cjs');
const { predictedSkip } = require('./skip.cjs');

for (const [text, wanted] of [
  ['', null],
  ['é'.repeat(250), null],
  ['é'.repeat(251), 'generated'],
  ['a'.repeat(499)+'\n', null],
  ['a'.repeat(500)+'\n', 'generated'],
  ['x\n'.repeat(32768)+'x'.repeat(65536), null],
  ['x'.repeat(65536)+'\n'+'x\n'.repeat(32768), 'generated'],
  ['\n'.repeat(8)+' * @generated\n', 'generated'],
  ['\n'.repeat(8)+' * @generatedElse\n', null],
  ['const sample = "// @generated";\n', null],
  ['\n'.repeat(2048)+'// @generated\n', null],
  ['\n//'+ ' x'.repeat(1050)+' Code generated literal DO NOT EDIT.\n', 'generated'],
  ['a'.repeat(7999)+'\0', 'binary'],
  ['x\n'.repeat(4000)+'\0', null],
  ['x\n'.repeat(1048577), 'oversize'],
]) assert.equal(predictedSkip(Buffer.from(text)),wanted);

const filename='source-1-2.ts';
const complete={path:filename,result:{dialect:'typescript',symbols:[]}};
const skipped={path:filename,result:{skipped:'generated',symbols:[]}};
const incomplete={path:filename,error:'private source text and path'};
function check(expectedSkip, row, worker, issue, observed, evidence) {
  const stat={offered:0, graded:0, shapes:{}, issues:{}};
  const privateLog=[];
  gradeNode({filename,shape:[],skip:expectedSkip},row,worker,stat,privateLog);
  assert.deepEqual(stat.issues,issue ? {[issue]:1} : {});
  assert.deepEqual(privateLog,issue ? [{bar:'b8',file:filename,error:issue,expected:expectedSkip||'read',observed,...(evidence && {evidence})}] : []);
  assert.equal(JSON.stringify(privateLog).includes('private source text'),false);
}
check('generated',skipped,skipped,null);
check('generated',complete,complete,'predicted-skip-was-read',{inProcess:'read',worker:'read'});
check(null,skipped,skipped,'unexpected-product-skip',{inProcess:'generated',worker:'generated'});
check(null,incomplete,incomplete,'incomplete-reader-outcome',{inProcess:'error',worker:'error'});
const partial={path:filename,result:{...complete.result,incomplete:true}};
check(null,partial,partial,'incomplete-reader-outcome',{inProcess:'incomplete',worker:'incomplete'});
for (const reason of ['binary','oversize','generated']) {
  const valid={path:filename,result:{skipped:reason,language:complete.result.dialect,dialect:'',level:'',incomplete:false,
    symbols:[],facts:[],references:[],unresolved:[],notes:[]}};
  check(reason,valid,valid,null);
  for (const field of ['facts','references','unresolved','notes','dialect','level','incomplete']) {
    const value=field==='incomplete' ? true : ['dialect','level'].includes(field) ? 'private source text' : ['private source text'];
    const row={...valid,result:{...valid.result,[field]:value}};
    check(reason,row,row,'wrong-skip-outcome',{inProcess:reason,worker:reason},
      {inProcess:[field],worker:[field]});
  }
}

const lyingSkip={path:filename,result:{...skipped.result,symbols:[{name:'unexpected-source-symbol'}]}};
check('generated',lyingSkip,lyingSkip,'wrong-skip-outcome',{inProcess:'generated',worker:'generated'},
  {inProcess:['symbols'],worker:['symbols']});
const missingResult={path:filename,error:'private source text and path',result:null};
check('generated',missingResult,missingResult,'wrong-skip-outcome',{inProcess:'error',worker:'error'},
  {inProcess:[],worker:[]});
console.log('T56 skip boundaries, both discrepancy directions and private B8 attribution pass');
