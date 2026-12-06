'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync, spawnSync } = require('node:child_process');
const { isDeepStrictEqual: equal } = require('node:util');
const { sha } = require('./selection.cjs');
const { fields, bump } = require('./pairs.cjs');
const { minima, shapes } = require('./protocol.cjs');

const safeFile = /^(?:source-\d+-\d+|variant-\d+)\.(?:ts|mts|cts)$/;
const fingerprint = /^v1:sha256:[0-9a-f]{64}$/;
const present = s => ['node',...Object.values(fields)].some(k => Object.hasOwn(s,k));
const rawSymbols = row => row.result?.symbols || [];
function refusalCounts(inProcess,worker) {
  return {inProcess:rawSymbols(inProcess).filter(present).length,
    worker:rawSymbols(worker).filter(present).length};
}
const knownSkips = new Set(['binary','oversize','generated','ambiguous','unclassified','no-extractor']);
function readerState(row) {
  if (row.error) return 'error';
  if (row.result?.skipped) return knownSkips.has(row.result.skipped) ? row.result.skipped : 'other-skip';
  if (row.result?.incomplete) return 'incomplete';
  return row.result?.dialect === 'typescript' ? 'read' : 'wrong-dialect';
}
function skipEvidence(result) {
  if (result == null) return [];
  const fields = ['symbols','facts','references','unresolved','notes'].filter(key => {
    const value = result[key];
    return value != null && (!Array.isArray(value) || value.length > 0);
  });
  if (result.dialect !== undefined && result.dialect !== '') fields.push('dialect');
  if (result.level !== undefined && result.level !== '') fields.push('level');
  if (result.incomplete !== undefined && result.incomplete !== false) fields.push('incomplete');
  return fields;
}
function skipIssue(expected, ...rows) {
  if (expected) {
    if (rows.some(row => readerState(row)==='read')) return 'predicted-skip-was-read';
    if (rows.some(row => readerState(row)!==expected || skipEvidence(row.result).length)) return 'wrong-skip-outcome';
    return null;
  }
  return rows.some(row => row.result?.skipped) ? 'unexpected-product-skip' : null;
}
const load = file => JSON.parse(fs.readFileSync(file));
const put = (file,data) => fs.writeFileSync(file,JSON.stringify(data,null,2)+'\n',{mode:0o600,flag:'wx'});

function readerIdentity(args) {
  if (!/^[0-9a-f]{40}$/.test(args.commit)) throw Error('reader needs the approved full commit');
  const bytes = fs.readFileSync(args.reader);
  const stamp = execFileSync('go',['version','-m',args.reader],{encoding:'utf8'});
  if (!stamp.includes('vcs.revision='+args.commit+'\n') || !stamp.includes('vcs.modified=false\n')) {
    throw Error('reader stamp does not match the approved clean commit');
  }
  return {commit:args.commit, sha256:sha(bytes)};
}

function emit(bin,root,files,inProcess) {
  const env = {...process.env};
  for (const name of Object.keys(env)) if (name.startsWith('DYLD_')) delete env[name];
  const argv = ['extract', ...(inProcess ? ['-in-process'] : []), '-root',root,...files];
  const result = spawnSync(bin,argv,{maxBuffer:96*1024*1024,env});
  if (result.error || ![0,1].includes(result.status)) throw Error('product reader did not complete the batch');
  // Extract can return exit 1 with a complete envelope containing per-file errors.
  const {schema_version,files:rows} = JSON.parse(result.stdout);
  if (schema_version !== 1 || !Array.isArray(rows) || rows.length !== files.length ||
      new Set(rows.map(r=>r.path)).size !== files.length || rows.some(r=>!files.includes(r.path)) ||
      result.status===1 && !rows.some(r=>r.error)) throw Error('product reader did not return the frozen input set');
  return new Map(rows.map(r=>[r.path,r]));
}

function group(records) {
  const bySpan = new Map();
  for (const s of records) {
    if (!s.node) continue;
    const key = s.node.start_byte+':'+s.node.end_byte;
    const entries = bySpan.get(key) || [];
    entries.push(s);
    bySpan.set(key,entries);
  }
  return bySpan;
}

function fact(expected, all) {
  const hits = all.get(expected.span.start_byte+':'+expected.span.end_byte) || [];
  if (hits.length !== 1) return { error: hits.length > 1 ? 'duplicate-span' : 'missing-span' };
  const s = hits[0];
  if (!equal(s.node,expected.span)) return { error:'wrong-coordinates', symbol:s };
  if (s.name !== expected.wireName) return { error:'wrong-name', symbol:s };
  if (!expected.kinds.includes(s.kind)) return { error:'wrong-kind', symbol:s };
  if (!fingerprint.test(s[fields.signature]) || !fingerprint.test(s[fields.context]) ||
      (expected.bodyless ? s[fields.body] !== undefined : !fingerprint.test(s[fields.body])) ||
      'body_token_count' in s) return { error:'wrong-fingerprint-arity', symbol:s };
  return {symbol:s};
}

function results(row) {
  return row.error || row.result?.skipped || row.result?.incomplete || row.result?.dialect !== 'typescript' ?
    {error:row.error || 'incomplete-reader-outcome',symbols:[]} : {symbols:row.result.symbols || []};
}

function shapeReceipts(stat,receipt) {
  return Object.fromEntries([...receipt.shapes,'bodyless'].map(name=>{
    const n = name==='bodyless' ? stat.bodyless : stat.shapes[name] || 0;
    return [name,{graded:n,state:n>=30?'measured':'inconclusive'}];
  }));
}

function gradePairs(pairs,bar,args,root,receipt,privateLog) {
  const paths=[...new Set(pairs.flatMap(p=>[p.a.file,p.b.file]))];
  const products=new Map(), skipIssues={};
  for(let i=0;i<paths.length;i+=32) {
    for(const [file,row] of emit(args.reader,root,paths.slice(i,i+32),true)) {
      const r=results(row);
      const skip=skipIssue(null,row);
      if (skip) {
        bump(skipIssues,skip);
        privateLog.push({bar,file,error:skip,expected:'read',observed:{inProcess:readerState(row)}});
      }
      products.set(file,{error:r.error,spans:group(r.symbols),skip});
    }
  }
  return comparePairs(pairs,products,bar,receipt,privateLog,skipIssues);
}

function comparePairs(pairs,products,bar,receipt,privateLog = [],skipIssues = {}) {
  const stat={offered:0,graded:0,bodyless:0,shapes:{},equalChanged:{},different:{},issues:{...skipIssues},supplemental:{}};
  for(const p of pairs) {
    const supplement=p.role ? (stat.supplemental[p.role] ||= {offered:0,graded:0}) : null;
    if(supplement) supplement.offered++;
    else stat.offered++;
    const one=products.get(p.a.file), two=products.get(p.b.file);
    if (one.skip || two.skip) continue;
    const a=fact(p.a,one.spans), b=fact(p.b,two.spans);
    const error=one.error || two.error ? 'incomplete-reader-outcome' : a.error || b.error;
    if(error) {
      bump(stat.issues,error);
      privateLog.push({bar,error,pair:p,observed:[a.symbol?.name,b.symbol?.name]});
      continue;
    }
    if(supplement) supplement.graded++;
    else {
      stat.graded++;
      if(p.a.bodyless&&p.b.bodyless) stat.bodyless++;
      bump(stat.shapes,p.a.shape);
    }
    for (const [region,k] of Object.entries(fields)) {
      const x=a.symbol[k],y=b.symbol[k];
      const actual=x===undefined&&y===undefined?'absent':x===y?'equal':'different';
      if(actual!==p.expect[region]) {
        bump(stat.issues,'wrong-'+region);
        privateLog.push({bar,error:'wrong-'+region,pair:p,actual});
      }
      if(!supplement && p.expect[region]==='equal' && p.changedSpan) bump(stat.equalChanged,region);
      if(!supplement && p.expect[region]==='different') bump(stat.different,region);
    }
  }
  const population = bar==='b2'?Math.min(...Object.keys(fields).map(k=>stat.equalChanged[k]||0)):stat.graded;
  stat.state=Object.keys(stat.issues).length?'fail':population<receipt.minima[bar]?'inconclusive':'pass';
  stat.perShape=shapeReceipts(stat,receipt);
  return stat;
}

function gradeNode(expectation,row,worker,stat,privateLog) {
  const file=expectation.filename;
  const observed={inProcess:readerState(row),worker:readerState(worker)};
  function issue(error) {
    bump(stat.issues,error);
    const entry={bar:'b8',file,error,expected:expectation.skip||'read',observed};
    if (error==='wrong-skip-outcome') {
      entry.evidence={inProcess:skipEvidence(row.result),worker:skipEvidence(worker.result)};
    }
    privateLog.push(entry);
  }
  if (!equal(row,worker)) issue('transport-mismatch');
  const skip=skipIssue(expectation.skip,row,worker);
  if (skip) {
    issue(skip);
    stat.offered+=expectation.shape.length;
  }
  if (skip || expectation.skip) return;
  const {error,symbols}=results(row);
  if(expectation.separators?.length) {
    const counts=refusalCounts(row,worker);
    const aggregate=expectation.control ? stat.separatorControls : stat.separatorFiles;
    for(const separator of expectation.separators) {
      const item=aggregate[separator] ||= {files:0,inProcess:0,worker:0};
      item.files++;
      item.inProcess+=counts.inProcess;
      item.worker+=counts.worker;
    }
    if(counts.inProcess || counts.worker) {
      bump(stat.issues,'separator-refusal-published-a-fact');
      privateLog.push({file,separators:expectation.separators,published:counts});
    }
  }
  if(expectation.reason==='native-parse-refusal' && expectation.grammatical) {
    const r=stat.nativeRefusedGrammarAccepted;
    r.files++;
    const observed=rawSymbols(row);
    r.records+=observed.length;
    for(const symbol of observed) {
      if(symbol.node) r.withNode++;
      if(symbol[fields.body]) r.withBody++;
      if(symbol[fields.signature]) r.withSignature++;
      if(symbol[fields.context]) r.withContext++;
    }
    privateLog.push({file,nativeRefused:true,published:observed.filter(present)});
    return;
  }
  if(expectation.reason && !expectation.grammatical) {
    const counts=refusalCounts(row,worker);
    if (counts.inProcess || counts.worker) issue('grammar-refusal-published-a-fact');
    return;
  }
  if(expectation.reason) return;
  stat.offered+=expectation.shape.length;
  if(error || results(worker).error) issue('incomplete-reader-outcome');
  const spans=group(symbols);
  const matched=new Set();
  for(const expected of expectation.shape) {
    const outcome=fact(expected,spans);
    if(outcome.error){
      bump(stat.issues,outcome.error);
      privateLog.push({file,expected,error:outcome.error});
      continue;
    }
    stat.graded++;
    matched.add(outcome.symbol);
    bump(stat.shapes,expected.shape);
    if(expected.bodyless) stat.bodyless++;
  }
  for(const s of symbols) if(present(s)&&!matched.has(s)) {
    bump(stat.issues,'unexpected-fingerprint');
    privateLog.push({file,extra:s});
  }
}

function gradeNodes(base,args,root,receipt,privateLog) {
  const stat={files:base.filter(f=>!f.control).length,offered:0,graded:0,bodyless:0,shapes:{},issues:{},
    separatorFiles:{},separatorControls:{},
    nativeRefusedGrammarAccepted:{files:0,records:0,withNode:0,withBody:0,withSignature:0,withContext:0}};
  for(let i=0;i<base.length;i+=24) {
    const batch=base.slice(i,i+24);
    const names=batch.map(f=>f.filename);
    const first=emit(args.reader,root,names,true);
    const second=emit(args.reader,root,names,false);
    for(const expectation of batch) {
      gradeNode(expectation,first.get(expectation.filename),second.get(expectation.filename),stat,privateLog);
    }
  }
  stat.state=Object.keys(stat.issues).length?'fail':stat.graded<receipt.minima.b8?'inconclusive':'pass';
  stat.perShape=shapeReceipts(stat,receipt);
  return stat;
}

function run(args,runtimeDigest,instrument) {
  const source=path.join(args.private,'source');
  const receipt=load(path.join(args.private,'preflight.json'));
  const planBytes=fs.readFileSync(path.join(args.private,'private-plan.json'));
  const plan=JSON.parse(planBytes);
  if(receipt.version!==1 || plan.version!==1 || receipt.plan!==sha(planBytes) || args.seal!==receipt.plan ||
    !equal(receipt.minima,minima) || !equal(receipt.shapes,shapes) ||
    plan.manifest!==sha(fs.readFileSync(args.manifest)) || plan.manifest!==receipt.manifest ||
    plan.runtime!==runtimeDigest || receipt.runtime!==runtimeDigest ||
    plan.instrument!==instrument || receipt.instrument!==instrument) throw Error('preflight seal mismatch');
  for(const [file,digest] of Object.entries(plan.inputDigests)) {
    if(!safeFile.test(file) || sha(fs.readFileSync(path.join(source,file)))!==digest) throw Error('frozen case bytes differ');
  }
  for(const batch of Object.values(plan.bars)) for(const p of batch) for(const side of [p.a,p.b]) {
    if(!(side.file in plan.inputDigests)) throw Error('comparison references an unfrozen file');
  }
  for(const b of plan.base) if(!(b.filename in plan.inputDigests)) throw Error('coverage references an unfrozen file');
  const reader=readerIdentity(args);
  put(path.join(args.private,'campaign-started.json'),{plan:receipt.plan,reader});
  const bars={};
  const privateLog=[];
  try {
    for(const key of ['b2','b3','b5','b6']) bars[key]=gradePairs(plan.bars[key],key,args,source,receipt,privateLog);
    bars.b8=gradeNodes(plan.base,args,source,receipt,privateLog);
  } catch (error) {
    put(path.join(args.private,'campaign-result.json'),{state:'operational-stop',reader,preflight:receipt.plan,bars});
    fs.writeFileSync(path.join(args.private,'private-error.log'),String(error.stack),{flag:'wx',mode:0o600});
    throw Error('the sole reader campaign stopped; see its private error log');
  }
  put(path.join(args.private,'private-findings.json'),privateLog);
  const states=Object.values(bars);
  const state=states.some(b=>b.state==='fail')?'fail':
    states.some(b=>b.state==='inconclusive'||Object.values(b.perShape).some(s=>s.state==='inconclusive'))?'inconclusive':'pass';
  put(path.join(args.private,'campaign-result.json'),{state,reader,preflight:receipt.plan,bars});
}
module.exports={run,comparePairs,fact,gradeNode};
