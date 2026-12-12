'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync, spawnSync } = require('node:child_process');
const { isDeepStrictEqual: equal } = require('node:util');
const { sha } = require('./selection.cjs');
const { fields, bump } = require('./pairs.cjs');
const { minima, shapes, verdict, cellVerdict, lx53cWithheld } = require('./protocol.cjs');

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
  const keys=['symbols','facts','references','unresolved','notes'].filter(key=>{
    const value=result[key]; return value!=null&&(!Array.isArray(value)||value.length>0);
  });
  if(result.dialect!==undefined&&result.dialect!=='') keys.push('dialect');
  if(result.level!==undefined&&result.level!=='') keys.push('level');
  if(result.incomplete!==undefined&&result.incomplete!==false) keys.push('incomplete');
  return keys;
}
function skipIssue(expected,...rows) {
  if(expected) {
    if(rows.some(row=>readerState(row)==='read')) return 'predicted-skip-was-read';
    if(rows.some(row=>readerState(row)!==expected||skipEvidence(row.result).length)) return 'wrong-skip-outcome';
    return null;
  }
  return rows.some(row=>row.result?.skipped)?'unexpected-product-skip':null;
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
    {error:row.error || 'incomplete-reader-outcome',symbols:row.result?.symbols || []} : {symbols:row.result.symbols || []};
}
function canonical(value) {
  if(Array.isArray(value)) return value.map(canonical);
  if(value&&typeof value==='object') return Object.fromEntries(Object.keys(value).sort().map(k=>[k,canonical(value[k])]));
  return value;
}
function identityProjection(output,base,repairedShapes) {
  const repaired=new Set(repairedShapes);
  const files=new Map(base.map(item=>[item.filename,item]));
  const paths=(output.files||[]).map(row=>row.path);
  if(paths.length!==files.size||new Set(paths).size!==files.size||paths.some(path=>!files.has(path))) {
    throw Error('identity output does not contain each frozen path exactly once');
  }
  const rows=(output.files||[]).map(row=>{
    const expected=files.get(row.path);
    if(!expected) throw Error('identity output contains an unfrozen path');
    const copy=structuredClone(row);
    const candidates=expected.shape||[];
    if(copy.result?.symbols) {
      copy.result.symbols=copy.result.symbols.map(symbol=>{
        const node=symbol.node||symbol.span;
        const matches=candidates.filter(item=>item.wireName===symbol.name&&item.kinds.includes(symbol.kind)&&
          node&&item.span?.start_byte===node.start_byte&&item.span?.end_byte===node.end_byte);
        const shapesFound=[...new Set(matches.map(item=>item.shape))];
        if(matches.length===1&&shapesFound.length===1&&repaired.has(shapesFound[0])) {
          for(const key of ['node','body_fingerprint','signature_fingerprint','context']) delete symbol[key];
        }
        return symbol;
      }).sort((a,b)=>JSON.stringify(a).localeCompare(JSON.stringify(b)));
    }
    return copy;
  }).sort((a,b)=>a.path.localeCompare(b.path));
  if(rows.length!==(output.files||[]).length||rows.length!==base.length) throw Error('identity output omitted an input');
  return JSON.stringify(canonical({schema_version:output.schema_version,files:rows}));
}
function identityProven(beforeIn,beforeWorker,afterIn,afterWorker,base,repairedShapes) {
  return identityProjection(beforeIn,base,repairedShapes)===identityProjection(afterIn,base,repairedShapes)&&
    identityProjection(beforeWorker,base,repairedShapes)===identityProjection(afterWorker,base,repairedShapes);
}
const resourceReason = "the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const refusalReason = row => String(row.result?.incompleteReason || row.result?.reason || row.error || '');
const isResourceRefusal = row => row.result?.incomplete === true &&
  (row.result?.incompleteReason === resourceReason || row.result?.reason === resourceReason);
const allowedWithheld = new Set(['native-parse-refusal','invalid-utf8','file-line-separator','generated','binary','oversize']);

function shapeStats() {
  return Object.fromEntries(shapes.map(name=>[name,{graded:0,issues:0,equalChanged:{},bodyless:0,capped:false}]));
}
function addIssue(stat,shapeOrIssue,issueOrCount,count=1) {
  const hasShape=shapes.includes(shapeOrIssue);
  const issue=hasShape?issueOrCount:shapeOrIssue;
  const n=hasShape?count:(typeof issueOrCount==='number'?issueOrCount:1);
  bump(stat.issues,issue,n);
  const affected = hasShape ? [shapeOrIssue] : shapes;
  for (const shape of affected) stat.shapeStats[shape].issues += n;
}
function finalize(stat,bar,receipt) {
  const pooledPopulation = bar==='b2' ? Math.min(...Object.keys(fields).map(k=>stat.equalChanged?.[k]||0)) : stat.graded;
  const pooledShort = pooledPopulation < receipt.minima[bar];
  const resourceGuard = stat.files > 0 && Object.keys(stat.resourceFiles || {}).length / stat.files > 0.01;
  stat.perShape = Object.fromEntries(shapes.map(name=>{
    const detail=stat.shapeStats[name];
    const population = detail.graded;
    const bodylessFloor = ['function','method'].includes(name) ? 30 : 0;
    const preflightCapped=(receipt.cappedShapes?.[bar]||[]).includes(name);
    const state = verdict({issues:detail.issues,guard:resourceGuard,capped:detail.capped || preflightCapped || pooledShort,
      population,minimum:30,bodyless:bodylessFloor,bodylessPopulation:detail.bodyless});
    return [name,{graded:detail.graded,population,issues:detail.issues,bodyless:detail.bodyless,state}];
  }));
  const values=Object.values(stat.perShape).map(s=>s.state);
  stat.pooledPopulation=pooledPopulation;
  stat.pooledFloor=receipt.minima[bar];
  stat.resourceShare=stat.files ? Object.keys(stat.resourceFiles || {}).length/stat.files : 0;
  stat.state=values.includes('FAIL')?'fail':values.includes('INCONCLUSIVE')?'inconclusive':'pass';
}

function gradePairs(pairs,bar,args,root,receipt,privateLog) {
  const paths=[...new Set(pairs.flatMap(p=>[p.a.file,p.b.file]))];
  const products=new Map(), skipIssues={};
  for(let i=0;i<paths.length;i+=32) {
    const batch=paths.slice(i,i+32);
    const inProcess=emit(args.reader,root,batch,true), worker=emit(args.reader,root,batch,false);
    for(const file of batch) {
      const a=inProcess.get(file),b=worker.get(file);
      const ar=results(a),br=results(b), skip=skipIssue(null,a,b);
      if(skip) { bump(skipIssues,skip); privateLog.push({bar,file,error:skip,expected:'read',observed:{inProcess:readerState(a),worker:readerState(b)}}); }
      const transportMismatch=!equal(a,b);
      const resource=!transportMismatch&&isResourceRefusal(a)&&isResourceRefusal(b)&&refusalReason(a)===refusalReason(b);
      products.set(file,{inProcess:{error:ar.error,spans:group(ar.symbols),skip,resource},
        worker:{error:br.error,spans:group(br.symbols),skip,resource},transportMismatch,resource});
    }
  }
  return comparePairs(pairs,products,bar,receipt,privateLog,skipIssues,args.nativeFacts);
}

function comparePairs(pairs,products,bar,receipt,privateLog = [],skipIssues={},nativeFacts={}) {
  const stat={files:new Set(products.keys()).size,offered:0,graded:0,bodyless:0,shapes:{},equalChanged:{},different:{},issues:{},supplemental:{},
    resourceFiles:{},resourcePresenceByShape:{},shapeStats:shapeStats()};
  for(const p of pairs) {
    const one=products.get(p.a.file), two=products.get(p.b.file);
    if(one?.resource) bump(stat.resourceFiles,p.a.file);
    if(two?.resource) bump(stat.resourceFiles,p.b.file);
    const supplement=p.role ? (stat.supplemental[p.role] ||= {offered:0,graded:0}) : null;
    if(one.transportMismatch||two.transportMismatch) {
      addIssue(stat,'transport-mismatch');
      privateLog.push({bar,error:'transport-mismatch',pair:p});
      continue;
    }
    const left=one.inProcess||one,right=two.inProcess||two;
    if(left.skip||right.skip) continue;
    if(left.resource||right.resource) {
      checkResourcePresence(nativeFacts[p.a.file]||[p.a],left,stat,privateLog,bar,p.a.file);
      checkResourcePresence(nativeFacts[p.b.file]||[p.b],right,stat,privateLog,bar,p.b.file);
      privateLog.push({bar,error:'resource-refusal-excluded',pair:p});
      continue;
    }
    if(supplement) supplement.offered++;
    else stat.offered++;
    const a=fact(p.a,left.spans), b=fact(p.b,right.spans);
    const error=left.error || right.error ? 'incomplete-reader-outcome' : a.error || b.error;
    if(error) {
      addIssue(stat,p.a.shape,error);
      privateLog.push({bar,error,pair:p,observed:[a.symbol?.name,b.symbol?.name]});
      continue;
    }
    if(supplement) supplement.graded++;
    else {
      stat.graded++;
      if(p.a.bodyless&&p.b.bodyless) {
        stat.bodyless++;
        stat.shapeStats[p.a.shape].bodyless++;
      }
      bump(stat.shapes,p.a.shape);
      stat.shapeStats[p.a.shape].graded++;
    }
    for (const [region,k] of Object.entries(fields)) {
      const x=a.symbol[k],y=b.symbol[k];
      const actual=x===undefined&&y===undefined?'absent':x===y?'equal':'different';
      if(actual!==p.expect[region]) {
        addIssue(stat,p.a.shape,'wrong-'+region);
        privateLog.push({bar,error:'wrong-'+region,pair:p,actual});
      }
      if(!supplement && p.expect[region]==='equal' && p.changedSpan) {
        bump(stat.equalChanged,region);
        bump(stat.shapeStats[p.a.shape].equalChanged,region);
      }
      if(!supplement && p.expect[region]==='different') bump(stat.different,region);
    }
  }
  for(const [issue,count] of Object.entries(skipIssues)) addIssue(stat,issue,count);
  finalize(stat,bar,receipt);
  return stat;
}

function checkResourcePresence(expectedRows,product,stat,privateLog,bar,file) {
  const expectedBySpan=new Map();
  for(const expected of expectedRows) {
    const key=expected.span.start_byte+':'+expected.span.end_byte;
    const rows=expectedBySpan.get(key)||[];
    rows.push(expected);
    expectedBySpan.set(key,rows);
  }
  const matched=new Set();
  for(const [key,expected] of expectedBySpan) {
    if(expected.length!==1) {
      for(const shape of new Set(expected.map(row=>row.shape))) addIssue(stat,shape,'duplicate-span');
      continue;
    }
    const hits=product.spans.get(key)||[];
    if(hits.length>1) { addIssue(stat,expected[0].shape,'duplicate-span'); continue; }
    if(!hits.length) continue;
    const outcome=fact(expected[0],new Map([[key,hits]]));
    if(outcome.error) {
      addIssue(stat,expected[0].shape,outcome.error);
      privateLog.push({bar,file,error:outcome.error,expected:expected[0]});
      continue;
    }
    if(expected[0].native) for(const [region,field] of Object.entries(fields)) {
      const actual=outcome.symbol[field]===undefined?null:outcome.symbol[field];
      if(actual!==expected[0].native[region]) addIssue(stat,expected[0].shape,'wrong-'+region);
    }
    matched.add(outcome.symbol);
    if(product.resource) bump(stat.resourcePresenceByShape,expected[0].shape);
  }
  for(const symbols of product.spans.values()) for(const symbol of symbols) if(!matched.has(symbol)) {
    const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(symbol.kind));
    if(owners.length===1) addIssue(stat,owners[0],'unexpected-fingerprint');
    else addIssue(stat,'unexpected-fingerprint');
    privateLog.push({bar,file,error:'unexpected-fingerprint',extra:symbol});
  }
}

function gradeNode(expectation,row,worker,stat,privateLog) {
  stat.shapeStats ||= {};
  for (const name of shapes) stat.shapeStats[name] ||= {graded:0,issues:0,equalChanged:{},bodyless:0,capped:false};
  stat.withheldFiles ||= {};
  stat.unlistedWholeFileWithholds ||= {};
  stat.resourceFiles ||= {};
  stat.resourceNativeByShape ||= {};
  stat.resourcePresenceByShape ||= {};
  stat.grammarRefusalFiles ||= {};
  stat.grammarRefusalPresence ||= {};
  const file=expectation.filename;
  const observed={inProcess:readerState(row),worker:readerState(worker)};
  function issue(error,shape) {
    addIssue(stat,shape||error,shape?error:undefined);
    const entry={bar:'b8',file,error,expected:expectation.skip||'read',observed};
    if(error==='wrong-skip-outcome') entry.evidence={inProcess:skipEvidence(row.result),worker:skipEvidence(worker.result)};
    privateLog.push(entry);
  }
  if(expectation.reason) bump(expectation.control ? (stat.wholeFileControls ||= {}) : stat.withheldFiles,expectation.reason);
  const subject=/^source-(\d+)-/.exec(file)?.[1]||'unknown';
  const refusalDenom=stat.refusalDenominators?.[subject];
  const resource = isResourceRefusal(row) && isResourceRefusal(worker) && refusalReason(row)===refusalReason(worker);
  const {error,symbols}=results(row);
  if(!equal(row,worker)) issue('transport-mismatch');
  const skip=skipIssue(expectation.skip,row,worker);
  if(skip) {
    issue(skip);
    if(!resource) stat.offered+=expectation.shape.length;
  }
  if(expectation.skip) bump(expectation.control ? stat.wholeFileControls : stat.withheldFiles,'skip:'+expectation.skip);
  if(skip||expectation.skip) return;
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
      addIssue(stat,'separator-refusal-published-a-fact');
      privateLog.push({file,error:'separator-refusal-published-a-fact',separators:expectation.separators,published:counts});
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
  }
  if(expectation.reason && !expectation.grammatical) {
    const counts=refusalCounts(row,worker);
    if(counts.inProcess || counts.worker) {
      const all=[...rawSymbols(row),...rawSymbols(worker)];
      const seen=new Set();
      for(const symbol of all) {
        if(!present(symbol)) continue;
        const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(symbol.kind));
        const owner=owners.length===1?owners[0]:null;
        const key=JSON.stringify([owner,symbol]);
        if(seen.has(key)) continue;
        seen.add(key);
        if(owner) addIssue(stat,owner,'grammar-refusal-published-a-fact');
        else addIssue(stat,'grammar-refusal-published-a-fact');
      }
      bump(stat.grammarRefusalFiles,expectation.reason);
    }
    if(expectation.reason==='grammar-refusal') {
      const observed=group(symbols);
      const matched=new Set();
      for(const expected of expectation.shape) {
        const hits=observed.get(expected.span.start_byte+':'+expected.span.end_byte)||[];
        if(!hits.length) continue;
        const outcome=fact(expected,observed);
        if(outcome.error) addIssue(stat,expected.shape,outcome.error);
        else { matched.add(outcome.symbol); bump(stat.grammarRefusalPresence,expected.shape); }
      }
      for(const symbol of symbols) if(present(symbol)&&!matched.has(symbol)) {
        const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(symbol.kind));
        if(owners.length===1) addIssue(stat,owners[0],'grammar-refusal-unmatched-fact');
        else addIssue(stat,'grammar-refusal-unmatched-fact');
      }
    }
    return;
  }
  if(expectation.reason && !allowedWithheld.has(expectation.reason)) {
    addIssue(stat,'unlisted-whole-file-withhold');
    bump(stat.unlistedWholeFileWithholds,expectation.reason);
    return;
  }
  if(expectation.reason && allowedWithheld.has(expectation.reason)) return;
  if(resource) {
    bump(stat.withheldFiles,'resource-refusal');
    bump(stat.resourceFiles,expectation.filename);
    if(refusalDenom) refusalDenom.resourceFiles++;
    for (const expected of expectation.shape) {
      bump(stat.resourceNativeByShape,expected.shape);
      if(refusalDenom) bump(refusalDenom.resourceNativeByShape,expected.shape);
    }
  }
  if(!resource) stat.offered+=expectation.shape.length;
  if((error||results(worker).error)&&!resource) issue('incomplete-reader-outcome');
  const spans=group(symbols);
  const nativeSpans=new Map();
  for(const expected of expectation.shape) {
    const key=expected.span.start_byte+':'+expected.span.end_byte;
    const rows=nativeSpans.get(key)||[]; rows.push(expected); nativeSpans.set(key,rows);
  }
  const duplicateNative=new Set([...nativeSpans].filter(([,rows])=>rows.length>1).map(([key])=>key));
  for(const rows of nativeSpans.values()) if(rows.length>1) {
    for(const shape of new Set(rows.map(row=>row.shape))) addIssue(stat,shape,'duplicate-span');
    privateLog.push({file,error:'duplicate-native-span',span:rows[0].span});
  }
  const matched=new Set();
  for(const expected of expectation.shape) {
    const expectedKey=expected.span.start_byte+':'+expected.span.end_byte;
    if(duplicateNative.has(expectedKey)) continue;
    const outcome=fact(expected,spans);
    if(outcome.error){
      if(resource && outcome.error==='missing-span') continue;
      addIssue(stat,expected.shape,outcome.error);
      privateLog.push({file,expected,error:outcome.error});
      continue;
    }
    matched.add(outcome.symbol);
    if(resource) {
      bump(stat.resourcePresenceByShape,expected.shape);
      continue;
    }
    stat.graded++;
    bump(stat.shapes,expected.shape);
    stat.shapeStats[expected.shape].graded++;
    if(expected.bodyless) { stat.bodyless++; stat.shapeStats[expected.shape].bodyless++; }
  }
  for(const s of symbols) if(present(s)&&!matched.has(s)) {
    const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(s.kind));
    if(owners.length===1) addIssue(stat,owners[0],'unexpected-fingerprint');
    else addIssue(stat,'unexpected-fingerprint');
    privateLog.push({file,extra:s});
  }
}

function gradeNodes(base,args,root,receipt,privateLog,capture) {
  const stat={files:base.filter(f=>!f.control).length,offered:0,graded:0,bodyless:0,shapes:{},issues:{},shapeStats:shapeStats(),
    separatorFiles:{},separatorControls:{},resourceFiles:{},resourceNativeByShape:{},resourcePresenceByShape:{},grammarRefusalPresence:{},
    refusalDenominators:{},lx53c:lx53cWithheld(),
    withheldFiles:{},wholeFileControls:{},unlistedWholeFileWithholds:{},grammarRefusalFiles:{},
    nativeRefusedGrammarAccepted:{files:0,records:0,withNode:0,withBody:0,withSignature:0,withContext:0}};
  for(const item of base.filter(f=>!f.control)) {
    const subject=/^source-(\d+)-/.exec(item.filename)?.[1]||'unknown';
    const denom=stat.refusalDenominators[subject] ||= {files:0,nativeEligibleByShape:{},grammarFiles:0,grammarEligibleByShape:{},resourceFiles:0,resourceNativeByShape:{}};
    denom.files++;
    for(const expected of item.shape||[]) bump(denom.nativeEligibleByShape,expected.shape);
    if(item.reason && !item.grammatical) {
      denom.grammarFiles++;
      for(const expected of item.shape||[]) bump(denom.grammarEligibleByShape,expected.shape);
    }
  }
  for(let i=0;i<base.length;i+=24) {
    const batch=base.slice(i,i+24);
    const names=batch.map(f=>f.filename);
    const first=emit(args.reader,root,names,true);
    const second=emit(args.reader,root,names,false);
    for(const expectation of batch) {
      const inProcess=first.get(expectation.filename),worker=second.get(expectation.filename);
      if(capture&&!expectation.control) capture(inProcess,worker);
      gradeNode(expectation,inProcess,worker,stat,privateLog);
    }
  }
  finalize(stat,'b8',receipt);
  return stat;
}

function campaignShapeStates(bars) {
  return Object.fromEntries(shapes.map(name=>{
    const verdicts=Object.values(bars).map(bar=>bar.perShape[name].state);
    return [name,verdicts.includes('FAIL')?'FAIL':verdicts.every(v=>v==='PASS')?'PASS':'INCONCLUSIVE'];
  }));
}
function applyCampaignResourceGuard(bars,plan) {
  const coverage=bars.b8;
  const selected=new Set((plan?.base||[]).filter(item=>!item.control).map(item=>item.filename));
  for(const pairs of Object.values(plan?.bars||{})) for(const pair of pairs) { selected.add(pair.a.file); selected.add(pair.b.file); }
  const refusedFiles=new Set(Object.keys(coverage?.resourceFiles||{}));
  for(const bar of Object.values(bars)) for(const file of Object.keys(bar.resourceFiles||{})) refusedFiles.add(file);
  const refused=plan?[...refusedFiles].filter(file=>selected.has(file)).length:refusedFiles.size;
  const files=selected.size||coverage?.files||0;
  const share=files ? refused/files : 0;
  const tripped=files>0 && share>0.01;
  for(const bar of Object.values(bars)) {
    bar.campaignResourceShare=share;
    bar.campaignResourceGuard=tripped;
    if(!tripped) continue;
    for(const row of Object.values(bar.perShape||{})) if(row.state==='PASS') row.state='INCONCLUSIVE';
    const states=Object.values(bar.perShape||{}).map(row=>row.state);
    bar.state=states.includes('FAIL')?'fail':states.includes('INCONCLUSIVE')?'inconclusive':'pass';
  }
  return {files,refused,share,tripped};
}
function operationalShapeVerdict(privateLog) {
  const failing=new Set();
  let unscoped=false;
  for(const item of privateLog) {
    if(!item.error || item.error==='resource-refusal-excluded') continue;
    const found=[];
    if(item.pair) found.push(item.pair.a?.shape,item.pair.b?.shape);
    if(item.expected?.shape) found.push(item.expected.shape);
    if(item.extra?.kind) {
      const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(item.extra.kind));
      if(owners.length===1) found.push(owners[0]); else unscoped=true;
    }
    const unique=[...new Set(found.filter(Boolean))];
    if(unique.length===1) failing.add(unique[0]);
    else unscoped=true;
  }
  if(unscoped) for(const name of shapes) failing.add(name);
  return Object.fromEntries(shapes.map(name=>[name,failing.has(name)?'FAIL':'INCONCLUSIVE']));
}
function readJsonLines(file) {
  return fs.readFileSync(file,'utf8').split('\n').filter(Boolean).map(line=>JSON.parse(line));
}
function writeCapture(dir,name,rows) {
  const file=path.join(dir,name);
  fs.writeFileSync(file,rows.map(row=>JSON.stringify(row)).join('\n')+'\n',{flag:'wx',mode:0o600});
  return file;
}
function shaFile(file) { return sha(fs.readFileSync(file)); }
function proofPins(subjects) {
  if(!Array.isArray(subjects)||subjects.some(s=>!s.commit||!s.pathDigest)) throw Error('carry proof lacks exact subject pins');
  return subjects.map(s=>({slot:s.slot,commit:s.commit,pathDigest:s.pathDigest,files:s.files}));
}
function campaignStateFromBars(bars) {
  const states=Object.values(bars||{}).map(bar=>bar.state);
  if(!states.length) return null;
  return states.includes('fail')?'fail':states.includes('inconclusive')?'inconclusive':'pass';
}
function campaignResultMatchesReceipt(result,receipt,plan) {
  if(!result||!barsMatchFrozenPopulation(result.bars,plan)||result.preflight!==receipt.plan||result.instrument!==receipt.instrument||
      !equal(result.shapeStates,campaignShapeStates(result.bars))||result.state!==campaignStateFromBars(result.bars)) return false;
  const recomputedBars=structuredClone(result.bars);
  const guard=applyCampaignResourceGuard(recomputedBars,plan);
  if(!equal(recomputedBars,result.bars)||!equal(guard,result.resourceGuard)) return false;
  const cell=cellVerdict(result.shapeStates,result.carried,result.identityCarryVerified,guard.tripped);
  return result.cell===cell&&result.lx54eVerdict===(cell==='FAIL'?'FAIL':cell==='PASS'?'PASS':'INCONCLUSIVE');
}

const campaignBars=['b2','b3','b5','b6','b8'];
function bindFrozenPopulation(stat,rows) {
  stat.frozenPopulation={items:rows.length,sha256:sha(Buffer.from(JSON.stringify(rows)))};
  return stat;
}
function barsMatchFrozenPopulation(bars,plan) {
  if(!bars||!plan||Object.keys(bars).length!==campaignBars.length||campaignBars.some(name=>!Object.hasOwn(bars,name))) return false;
  for(const name of campaignBars) {
    const rows=name==='b8'?plan.base:plan.bars?.[name];
    const bar=bars[name];
    if(!Array.isArray(rows)||!bar?.perShape||!equal(Object.keys(bar.perShape).sort(),[...shapes].sort())||
        !equal(bar.frozenPopulation,{items:rows.length,sha256:sha(Buffer.from(JSON.stringify(rows)))})) return false;
    if(shapes.some(shape=>!['PASS','FAIL','INCONCLUSIVE'].includes(bar.perShape[shape]?.state))) return false;
  }
  return true;
}

function verifyCarryProof(filename,reader,instrument) {
  const proof=load(filename), regradeDir=path.dirname(filename);
  if(proof.version!==1||!proof.prior?.directory||!proof.regrade) throw Error('identity carry proof is not authenticated');
  const prior=proof.prior.directory;
  const priorReceiptBytes=fs.readFileSync(path.join(prior,'preflight.json'));
  const priorReceipt=JSON.parse(priorReceiptBytes);
  const priorPlanBytes=fs.readFileSync(path.join(prior,'private-plan.json'));
  const priorPlan=JSON.parse(priorPlanBytes);
  const priorResultBytes=fs.readFileSync(path.join(prior,'campaign-result.json'));
  const priorResult=JSON.parse(priorResultBytes);
  const priorIn=path.join(prior,'campaign-output-inprocess.jsonl'),priorWorker=path.join(prior,'campaign-output-worker.jsonl');
  const afterIn=path.join(regradeDir,'campaign-output-inprocess.jsonl'),afterWorker=path.join(regradeDir,'campaign-output-worker.jsonl');
  const regradeResultBytes=fs.readFileSync(path.join(regradeDir,'regrade-result.json'));
  const regradeResult=JSON.parse(regradeResultBytes);
  const pins=proofPins(priorReceipt.subjects);
  if(priorReceipt.plan!==sha(priorPlanBytes)||priorPlan.version!==1||priorPlan.manifest!==priorReceipt.manifest||priorPlan.instrument!==priorReceipt.instrument||
    proof.prior.plan!==priorReceipt.plan||proof.prior.manifest!==priorReceipt.manifest||
    proof.prior.instrument!==priorReceipt.instrument||!equal(proof.prior.pins,pins)||
    proof.prior.reader?.commit!==priorResult.reader?.commit||proof.prior.reader?.sha256!==priorResult.reader?.sha256||
    proof.prior.result!==sha(priorResultBytes)||proof.prior.inProcess!==shaFile(priorIn)||proof.prior.worker!==shaFile(priorWorker)||
    proof.prior.planBytes!==sha(priorPlanBytes)||proof.prior.receipt!==sha(priorReceiptBytes)||
    proof.regrade.plan!==priorReceipt.plan||proof.regrade.instrument!==instrument||proof.regrade.reader?.commit!==reader.commit||
    proof.regrade.reader?.sha256!==reader.sha256||proof.regrade.result!==sha(regradeResultBytes)||
    proof.regrade.inProcess!==shaFile(afterIn)||proof.regrade.worker!==shaFile(afterWorker)||
    !campaignResultMatchesReceipt(priorResult,priorReceipt,priorPlan)||
    regradeResult.state!=='complete'||regradeResult.preflight!==priorReceipt.plan||regradeResult.instrument!==instrument||
    regradeResult.reader?.commit!==reader.commit||regradeResult.reader?.sha256!==reader.sha256||
    !barsMatchFrozenPopulation(regradeResult.bars,priorPlan)||
    !equal(regradeResult.shapeStates,campaignShapeStates(regradeResult.bars))||
    !equal(proof.regrade.pins,pins)||!equal(proof.regrade.shapeStates,regradeResult.shapeStates)) {
    throw Error('identity carry proof bindings do not match captures, verdict, plan, instrument, pins or reader');
  }
  const base=priorPlan.base.filter(item=>!item.control);
  const identity=identityProven(
    {schema_version:1,files:readJsonLines(priorIn)},
    {schema_version:1,files:readJsonLines(priorWorker)},
    {schema_version:1,files:readJsonLines(afterIn)},
    {schema_version:1,files:readJsonLines(afterWorker)},base,proof.repairedShapes);
  const carried=Object.fromEntries(shapes.map(shape=>[shape,identity&&priorResult.shapeStates?.[shape]==='PASS'&&regradeResult.shapeStates[shape]==='PASS']));
  if(!identity||proof.identityProven!==identity||!equal(proof.carried,carried)) throw Error('identity carry proof does not recompute');
  return carried;
}

function runRegrade(args,runtimeDigest,instrument) {
  fs.mkdirSync(args.private,{mode:0o700});
  const prior=args.prior;
  const receipt=load(path.join(prior,'preflight.json'));
  const planBytes=fs.readFileSync(path.join(prior,'private-plan.json'));
  const plan=JSON.parse(planBytes);
  if(receipt.plan!==sha(planBytes)||plan.version!==1||receipt.runtime===undefined||!Array.isArray(receipt.subjects)||receipt.subjects.some(s=>!s.commit||!s.pathDigest)||
    !Array.isArray(args.repairShapes)||!args.repairShapes.length||args.repairShapes.some(s=>!shapes.includes(s))) {
    throw Error('spent cohort regrade receipt mismatch');
  }
  const source=path.join(prior,'source');
  for(const [file,digest] of Object.entries(plan.inputDigests)) if(sha(fs.readFileSync(path.join(source,file)))!==digest) {
    throw Error('spent cohort input digest mismatch');
  }
  const previous=load(path.join(prior,'campaign-result.json'));
  if(!campaignResultMatchesReceipt(previous,receipt,plan)) throw Error('prior campaign result does not recompute from its bound bars and preflight');
  const reader=readerIdentity(args),privateLog=[],bars={};
  const beforeIn={schema_version:1,files:readJsonLines(path.join(prior,'campaign-output-inprocess.jsonl'))};
  const beforeWorker={schema_version:1,files:readJsonLines(path.join(prior,'campaign-output-worker.jsonl'))};
  const currentIn=[],currentWorker=[];
  const capture=(a,b)=>{currentIn.push(a);currentWorker.push(b);};
  try {
    args.nativeFacts=plan.nativeFacts;
    for(const key of ['b2','b3','b5','b6']) bars[key]=bindFrozenPopulation(
      gradePairs(plan.bars[key],key,args,source,receipt,privateLog),plan.bars[key]);
    bars.b8=bindFrozenPopulation(gradeNodes(plan.base,args,source,receipt,privateLog,capture),plan.base);
  } catch(error) {
    put(path.join(args.private,'regrade-result.json'),{state:'operational-stop',reader,preflight:receipt.plan,bars:{b8:{lx53c:lx53cWithheld()}}});
    throw Error('spent cohort regrade stopped operationally');
  }
  const afterIn={schema_version:1,files:currentIn},afterWorker={schema_version:1,files:currentWorker};
  const resourceGuard=applyCampaignResourceGuard(bars,plan);
  const shapeStates=campaignShapeStates(bars);
  const identityBase=plan.base.filter(item=>!item.control);
  const identity=identityProven(beforeIn,beforeWorker,afterIn,afterWorker,identityBase,args.repairShapes);
  const carried=Object.fromEntries(shapes.map(shape=>[shape,identity&&previous.shapeStates?.[shape]==='PASS'&&shapeStates[shape]==='PASS']));
  writeCapture(args.private,'campaign-output-inprocess.jsonl',currentIn);
  writeCapture(args.private,'campaign-output-worker.jsonl',currentWorker);
  put(path.join(args.private,'regrade-result.json'),{state:'complete',reader,preflight:receipt.plan,instrument,bars,shapeStates,resourceGuard});
  const priorPins=proofPins(receipt.subjects);
  const priorResultFile=path.join(prior,'campaign-result.json');
  const priorInFile=path.join(prior,'campaign-output-inprocess.jsonl'),priorWorkerFile=path.join(prior,'campaign-output-worker.jsonl');
  put(path.join(args.private,'identity-check.json'),{version:1,identityProven:identity,repairedShapes:args.repairShapes,carried,shapeStates,
    prior:{directory:prior,plan:receipt.plan,manifest:receipt.manifest,instrument:receipt.instrument,pins:priorPins,
      reader:previous.reader,result:shaFile(priorResultFile),inProcess:shaFile(priorInFile),worker:shaFile(priorWorkerFile),
      planBytes:sha(planBytes),receipt:shaFile(path.join(prior,'preflight.json'))},
    regrade:{plan:receipt.plan,instrument,pins:priorPins,reader,result:shaFile(path.join(args.private,'regrade-result.json')),
      inProcess:shaFile(path.join(args.private,'campaign-output-inprocess.jsonl')),worker:shaFile(path.join(args.private,'campaign-output-worker.jsonl')),shapeStates}});
}

function run(args,runtimeDigest,instrument) {
  const source=path.join(args.private,'source');
  const receipt=load(path.join(args.private,'preflight.json'));
  const planBytes=fs.readFileSync(path.join(args.private,'private-plan.json'));
  const plan=JSON.parse(planBytes);
  if(receipt.version!==1 || plan.version!==1 || receipt.plan!==sha(planBytes) || args.seal!==receipt.plan ||
    !equal(receipt.minima,minima) || !equal(receipt.shapes,shapes) || !equal(plan.cappedShapes,receipt.cappedShapes) ||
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
  let carryStates={},carryVerified=false;
  if(args.carry) {
    const carried=verifyCarryProof(args.carry,reader,instrument);
    carryVerified=true;
    carryStates=Object.fromEntries(Object.entries(carried).filter(([,proved])=>proved).map(([shape])=>[shape,'PASS']));
  }
  put(path.join(args.private,'campaign-started.json'),{plan:receipt.plan,reader});
  const inProcessReceipt=path.join(args.private,'campaign-output-inprocess.jsonl');
  const workerReceipt=path.join(args.private,'campaign-output-worker.jsonl');
  fs.writeFileSync(inProcessReceipt,'',{flag:'wx',mode:0o600});
  fs.writeFileSync(workerReceipt,'',{flag:'wx',mode:0o600});
  const capture=(a,b)=>{
    fs.appendFileSync(inProcessReceipt,JSON.stringify(a)+'\n');
    fs.appendFileSync(workerReceipt,JSON.stringify(b)+'\n');
  };
  const bars={};
  const privateLog=[];
  try {
    args.nativeFacts=plan.nativeFacts;
    for(const key of ['b2','b3','b5','b6']) bars[key]=bindFrozenPopulation(
      gradePairs(plan.bars[key],key,args,source,receipt,privateLog),plan.bars[key]);
    bars.b8=bindFrozenPopulation(gradeNodes(plan.base,args,source,receipt,privateLog,capture),plan.base);
  } catch (error) {
    const shapeStates=operationalShapeVerdict(privateLog);
    const state=Object.values(shapeStates).includes('FAIL')?'FAIL':'INCONCLUSIVE';
    // T101-R2: a stop keeps the withheld LX-53c entry. B8 is graded last, so a stop holds no B8 figure.
    put(path.join(args.private,'campaign-result.json'),{state:'operational-stop',lx54eVerdict:state,shapeStates,reader,instrument,preflight:receipt.plan,
      bars:{...bars,b8:{lx53c:lx53cWithheld()}},
      wholeFileWithholds:{native:receipt.wholeFileWithholds||{},product:bars.b8?.withheldFiles||{},unlisted:bars.b8?.unlistedWholeFileWithholds||{}}});
    fs.writeFileSync(path.join(args.private,'private-error.log'),String(error.stack),{flag:'wx',mode:0o600});
    throw Error('the sole reader campaign stopped; see its private error log');
  }
  put(path.join(args.private,'private-findings.json'),privateLog);
  const resourceGuard=applyCampaignResourceGuard(bars,plan);
  const shapeStates=campaignShapeStates(bars);
  const guardedCell=cellVerdict(shapeStates,carryStates,carryVerified,resourceGuard.tripped);
  const guardedState=Object.values(bars).some(b=>b.state==='fail')?'fail':
    Object.values(bars).some(b=>b.state==='inconclusive')?'inconclusive':'pass';
  put(path.join(args.private,'campaign-result.json'),{state:guardedState,lx54eVerdict:guardedCell==='FAIL'?'FAIL':guardedCell==='PASS'?'PASS':'INCONCLUSIVE',
    cell:guardedCell,shapeStates,carried:carryStates,identityCarryVerified:carryVerified,reader,instrument,preflight:receipt.plan,bars,resourceGuard,
    wholeFileWithholds:{native:receipt.wholeFileWithholds||{},product:bars.b8.withheldFiles,unlisted:bars.b8.unlistedWholeFileWithholds}});
}
module.exports={run,runRegrade,comparePairs,fact,gradeNode,gradeNodes,isResourceRefusal,identityProjection,identityProven,cellVerdict,operationalShapeVerdict,verifyCarryProof,applyCampaignResourceGuard,checkResourcePresence,campaignResultMatchesReceipt,bindFrozenPopulation,barsMatchFrozenPopulation};
