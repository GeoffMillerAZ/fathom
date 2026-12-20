'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');
const { execFileSync, spawnSync } = require('node:child_process');
const { isDeepStrictEqual: equal } = require('node:util');
const { sha } = require('./selection.cjs');
const { fields, bump } = require('./pairs.cjs');
const { minima, shapes, verdict, cellVerdict, lx53cWithheld } = require('./protocol.cjs');
const { GRAIN, readPlan, PlanView, Section, FactsIndex, PlanChanged, readJsonLinesOnce, hashFile, Spool } = require('./plan-reader.cjs');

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

function validatePairBases(plan) {
  for (const row of plan.pairBaseRecords || []) {
    if (!row.hasBase) throw Error('comparison pair is missing its base key');
    const owner = row.role === 'owner-context';
    if (owner !== (row.base === null)) throw Error('comparison pair base must be null exactly for owner-context');
    if (!owner && (typeof row.base !== 'string' || !plan.eligibleBaseNames?.has(row.base))) {
      throw Error('comparison pair base is not an eligible frozen base row');
    }
  }
  for (const [file, bases] of plan.pairBasesByPath || []) {
    if (bases.length > 1 && bases.some(base => base !== bases[0])) {
      throw Error('comparison path names different bases: ' + file);
    }
  }
}

function validateRunSeal(plan, receipt, args, runtimeDigest, instrument) {
  if(receipt.version!==1 || plan.version!==1 || receipt.plan!==plan.sha256 || args.seal!==receipt.plan ||
    !equal(receipt.minima,minima) || !equal(receipt.shapes,shapes) || !equal(plan.cappedShapes,receipt.cappedShapes) ||
    plan.manifest!==sha(fs.readFileSync(args.manifest)) || plan.manifest!==receipt.manifest ||
    plan.runtime!==runtimeDigest || receipt.runtime!==runtimeDigest ||
    plan.instrument!==instrument || receipt.instrument!==instrument) throw Error('preflight seal mismatch');
}

function assertEvidenceTargetsAbsent(dir) {
  for (const name of ['campaign-evidence.jsonl', 'campaign-evidence.sha256']) {
    try { fs.lstatSync(path.join(dir, name)); throw Error('campaign evidence target already exists: ' + name); }
    catch (error) { if (error.code !== 'ENOENT') throw error; }
  }
}

class CampaignEvidence {
  constructor(dir) {
    assertEvidenceTargetsAbsent(dir);
    this.file = path.join(dir, 'campaign-evidence.jsonl');
    this.fd = fs.openSync(this.file, 'wx', 0o600);
    this.hash = createHash('sha256');
    this.pairKeys = new Set();
    this.pairIdentities = new Map();
    this.baseIdentities = [];
    this.basePaths = new Set();
    this.closed = false;
  }
  append(row) {
    if (this.closed) throw Error('campaign evidence is closed');
    const bytes = Buffer.from(JSON.stringify(row) + '\n');
    for (let offset = 0; offset < bytes.length;) offset += fs.writeSync(this.fd, bytes, offset, bytes.length - offset);
    this.hash.update(bytes);
  }
  pair(row) {
    const key = row.bar + '\0' + row.path;
    if (this.pairKeys.has(key)) throw Error('duplicate pair evidence: ' + row.bar + '/' + row.path);
    this.append({ kind: 'pair', ...row });
    this.pairKeys.add(key);
    this.pairIdentities.set(key, { pathDigest: row.pathDigest, base: row.base, baseDigest: row.baseDigest });
  }
  base(row, expectedShape = []) {
    if (this.basePaths.has(row.path)) throw Error('duplicate base evidence: ' + row.path);
    const declarations = (expectedShape || []).map(item => ({ span: item.span, shape: item.shape, name: item.name, wireName: item.wireName }));
    if (!equal(row.declarations, declarations)) throw Error('base evidence declarations differ from the sealed shape');
    this.append({ kind: 'base', ...row });
    this.basePaths.add(row.path);
    this.baseIdentities.push({ path: row.path, digest: row.digest });
  }
  assertComplete(plan) {
    const expectedPairs = new Set();
    for (const bar of ['b2', 'b3', 'b5', 'b6']) {
      for (const file of plan.bars[bar].pathOrder || []) expectedPairs.add(bar + '\0' + file);
    }
    if (this.pairKeys.size !== expectedPairs.size || this.pairIdentities.size !== expectedPairs.size ||
        [...expectedPairs].some(key => !this.pairKeys.has(key))) {
      throw Error('campaign pair evidence does not cover every bar/path exactly once');
    }
    const expectedBase = plan.baseEvidenceFiles || [];
    if (this.baseIdentities.length !== expectedBase.length) throw Error('campaign base evidence row count differs from the plan');
    for (let i = 0; i < expectedBase.length; i++) {
      const file = expectedBase[i], row = this.baseIdentities[i];
      if (row.path !== file || row.digest !== plan.inputDigests[file]) throw Error('campaign base evidence path or digest differs from the plan');
    }
    for (const key of expectedPairs) {
      const file = key.slice(key.indexOf('\0') + 1), row = this.pairIdentities.get(key);
      if (!row) throw Error('campaign pair evidence identity is missing');
      if (row.pathDigest !== plan.inputDigests[file]) throw Error('campaign pair evidence path digest differs from the plan');
      const refs = plan.pairBasesByPath.get(file) || [];
      if (!refs.length || row.base !== refs[0]) throw Error('campaign pair evidence base differs from the plan');
      const baseDigest = row.base === null ? null : plan.inputDigests[row.base];
      if (row.baseDigest !== baseDigest) throw Error('campaign pair evidence base digest differs from the plan');
    }
  }
  finish() {
    if (this.closed) throw Error('campaign evidence is closed');
    fs.closeSync(this.fd);
    this.fd = null;
    this.closed = true;
    return this.hash.digest('hex');
  }
  close() {
    if (this.closed) return;
    try { fs.closeSync(this.fd); } finally { this.fd = null; this.closed = true; }
  }
}

function probeBase(row) {
  const hasSkip = Object.hasOwn(row, 'skip');
  const hasReason = Object.hasOwn(row, 'reason');
  const hasGrammar = Object.hasOwn(row, 'grammatical');
  if (hasGrammar && typeof row.grammatical !== 'boolean') throw Error('invalid base probe form');
  if (hasSkip) {
    if (typeof row.skip !== 'string' || !row.skip || hasGrammar || hasReason) throw Error('invalid base probe form');
    return { state: 'not-run', withheld: row.skip };
  }
  if (hasGrammar && (!hasReason || typeof row.reason !== 'string' || !row.reason)) throw Error('invalid base probe form');
  if (row.grammatical === false) return { state: 'refused', withheld: row.reason };
  if (row.grammatical === true) return { state: 'accepted', withheld: row.reason };
  if (!hasReason) return { state: 'accepted', withheld: null };
  throw Error('invalid base probe form');
}

function syntaxCount(result) {
  const present = result !== null && typeof result === 'object' && Object.hasOwn(result, 'syntax_error_count');
  return { present, value: present ? result.syntax_error_count : null };
}

function baseEvidence(filename, digest, row, inProcess, worker) {
  if (!Array.isArray(row.shape)) throw Error('base evidence declarations are not an array');
  const transport = value => ({ syntaxErrorCount: syntaxCount(value?.result), notes: Array.isArray(value?.result?.notes) ? value.result.notes : [] });
  return { path: filename, digest, probe: probeBase(row),
    declarations: row.shape.map(item => ({ span: item.span, shape: item.shape, name: item.name, wireName: item.wireName })),
    inProcess: transport(inProcess), worker: transport(worker) };
}

function writeEvidenceDigests(dir, evidenceDigest) {
  const resultDigest = hashFile(path.join(dir, 'campaign-result.json'));
  const text = evidenceDigest + '  campaign-evidence.jsonl\n' + resultDigest + '  campaign-result.json\n';
  fs.writeFileSync(path.join(dir, 'campaign-evidence.sha256'), text, { flag: 'wx', mode: 0o600 });
}

function readerIdentity(args) {
  if (!/^[0-9a-f]{40}$/.test(args.commit)) throw Error('reader needs the approved full commit');
  const bytes = fs.readFileSync(args.reader);
  const stamp = execFileSync('go',['version','-m',args.reader],{encoding:'utf8'});
  if (!stamp.includes('vcs.revision='+args.commit+'\n') || !stamp.includes('vcs.modified=false\n')) {
    throw Error('reader stamp does not match the approved clean commit');
  }
  return {commit:args.commit, sha256:sha(bytes)};
}

function emit(bin,root,files,inProcess,extra=[]) {
  const env = {...process.env};
  for (const name of Object.keys(env)) if (name.startsWith('DYLD_')) delete env[name];
  const argv = ['extract', ...(inProcess ? ['-in-process'] : []), ...extra, '-root',root,...files];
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
function projectRow(row,files,repaired) {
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
}
function identityProjection(output,base,repairedShapes) {
  const repaired=new Set(repairedShapes);
  const files=new Map(base.map(item=>[item.filename,item]));
  const paths=(output.files||[]).map(row=>row.path);
  if(paths.length!==files.size||new Set(paths).size!==files.size||paths.some(path=>!files.has(path))) {
    throw Error('identity output does not contain each frozen path exactly once');
  }
  const rows=(output.files||[]).map(row=>projectRow(row,files,repaired)).sort((a,b)=>a.path.localeCompare(b.path));
  if(rows.length!==(output.files||[]).length||rows.length!==base.length) throw Error('identity output omitted an input');
  return JSON.stringify(canonical({schema_version:output.schema_version,files:rows}));
}
// identityProjection one row at a time, for a capture read once or rows captured as they are graded. The
// projection string is {"files":[row,...],"schema_version":1} with rows sorted by path, so two projections
// are equal exactly when their sorted row digests are equal. Each fault is held and raised by result() in
// identityProjection's order: the repaired set, a row without a readable path, the path set, the first row
// that does not project, the sort, then an omitted input.
function identityProjector(base,repairedShapes) {
  let repaired=null, setupError=null;
  try { repaired=new Set(repairedShapes); } catch(error) { setupError=error; }
  const {files,count:baseLength}=base;
  return () => {
    let pathError=null, rowError=null, rows=0, duplicate=false, unknown=false;
    const seen=new Set(), entries=[];
    return {
      add(row) {
        if(pathError) return;
        let path;
        try { path=row.path; } catch(error) { pathError=error; return; }
        rows++;
        if(seen.has(path)) duplicate=true; else seen.add(path);
        if(!files.has(path)) unknown=true;
        if(setupError||rowError||duplicate||unknown) return;
        try {
          const copy=projectRow(row,files,repaired);
          entries.push({path:copy.path,digest:sha(Buffer.from(JSON.stringify(canonical(copy))))});
        } catch(error) { rowError=error; }
      },
      result() {
        if(setupError) throw setupError;
        if(pathError) throw pathError;
        if(rows!==files.size||duplicate||unknown) throw Error('identity output does not contain each frozen path exactly once');
        if(rowError) throw rowError;
        entries.sort((a,b)=>a.path.localeCompare(b.path));
        if(rows!==baseLength) throw Error('identity output omitted an input');
        return entries.map(entry=>entry.digest);
      },
    };
  };
}
const sameRows=(a,b)=>a.length===b.length&&a.every((digest,i)=>digest===b[i]);
// identityProven over four projectors, in its order: In before and after, then the worker pair only when In is equal.
function identityProvenFrom(beforeIn,beforeWorker,afterIn,afterWorker) {
  return sameRows(beforeIn.result(),afterIn.result())&&sameRows(beforeWorker.result(),afterWorker.result());
}
// A capture file read once, at its first use: the read hashes it, parses it and builds its projection. A
// parse error is held and thrown by rows(), where today's readJsonLines throws it.
function captureOnce(file,projector) {
  let read=null;
  const load=()=>{
    if(!read) {
      const projection=projector();
      const result=readJsonLinesOnce(file,row=>projection.add(row));
      read={...result,projection};
    }
    return read;
  };
  return {
    get sha256() { return load().sha256; },
    rows() { const r=load(); if(r.error) throw r.error; return r.projection; },
  };
}
function identityProven(beforeIn,beforeWorker,afterIn,afterWorker,base,repairedShapes) {
  return identityProjection(beforeIn,base,repairedShapes)===identityProjection(afterIn,base,repairedShapes)&&
    identityProjection(beforeWorker,base,repairedShapes)===identityProjection(afterWorker,base,repairedShapes);
}
const resourceReason = "the grammar module's memory limit (64 MiB, MemoryLimitPages) was reached";
const resourceNote = 'extractor error: ' + resourceReason;
const refusalReason = row => row.result?.incomplete === true && Array.isArray(row.result.notes) ?
  row.result.notes.find(note=>note===resourceNote) || '' : '';
const isResourceRefusal = row => refusalReason(row) === resourceNote;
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
const recordedControlRefusals=new WeakMap();
const recordedControlMismatches=new WeakMap();
function recordControlResourceRefusal(stat,bar,file,observed,privateLog,pair) {
  if(stat) { stat.controlResourceRefused=true; addIssue(stat,'resource-refused-control'); }
  let seen=recordedControlRefusals.get(privateLog);
  if(!seen) { seen=new Set(); recordedControlRefusals.set(privateLog,seen); }
  const key=bar+'\0'+file;
  if(seen.has(key)) return;
  seen.add(key);
  privateLog.push({bar,file,error:'resource-refused-control',unscoped:true,observed,...(pair?{pair}:{})});
}
function recordControlTransportMismatch(bar,file,observed,privateLog) {
  let seen=recordedControlMismatches.get(privateLog);
  if(!seen) { seen=new Set(); recordedControlMismatches.set(privateLog,seen); }
  const key=bar+'\0'+file;
  if(seen.has(key)) return;
  seen.add(key);
  privateLog.push({bar,file,error:'transport-mismatch',unscoped:true,observed});
}
function finalize(stat,bar,receipt) {
  const pooledPopulation = bar==='b2' ? Math.min(...Object.keys(fields).map(k=>stat.equalChanged?.[k]||0)) : stat.graded;
  const pooledShort = pooledPopulation < receipt.minima[bar];
  const bodylessGroupPopulation=(stat.shapeStats.function?.bodyless||0)+(stat.shapeStats.method?.bodyless||0);
  stat.perShape = Object.fromEntries(shapes.map(name=>{
    const detail=stat.shapeStats[name];
    const population = detail.graded;
    const bodylessFloor = ['function','method'].includes(name) ? 30 : 0;
    const preflightCapped=(receipt.cappedShapes?.[bar]||[]).includes(name);
    const state = verdict({issues:detail.issues,guard:false,capped:detail.capped || preflightCapped || pooledShort,
      population,minimum:30,bodyless:bodylessFloor,bodylessPopulation:detail.bodyless,bodylessGroupPopulation});
    return [name,{graded:detail.graded,population,issues:detail.issues,bodyless:detail.bodyless,
      bodylessGroupPopulation,state}];
  }));
  const values=Object.values(stat.perShape).map(s=>s.state);
  stat.pooledPopulation=pooledPopulation;
  stat.pooledFloor=receipt.minima[bar];
  stat.resourceShare=stat.files ? Object.keys(stat.resourceFiles || {}).length/stat.files : 0;
  if(stat._gradedFileStats) {
    const files=stat._gradedFileStats.files, refused=stat._gradedFileStats.refused;
    stat.gradedFileResource={files:files.size,refused:[...refused].filter(file=>files.has(file)).length,
      share:files.size?[...refused].filter(file=>files.has(file)).length/files.size:0};
  }
  stat.bodylessGroup={graded:bodylessGroupPopulation,minimum:30};
  const baseSummary=(all,refused)=>({files:all.size,refused:[...refused].filter(name=>all.has(name)).length,
    share:all.size?[...refused].filter(name=>all.has(name)).length/all.size:0});
  if(stat._baseStats) {
    stat.baseFileResource=baseSummary(stat._baseStats.files,stat._baseStats.refused);
    for(const name of shapes) stat.perShape[name].baseFileResource=baseSummary(
      stat._baseStats.byShape[name].files,stat._baseStats.byShape[name].refused);
  }
  stat.state=values.includes('FAIL')?'fail':values.includes('INCONCLUSIVE')?'inconclusive':'pass';
}

function gradePairs(pairs,bar,args,root,receipt,privateLog,evidence=null,plan=null) {
  // A plan section gives pass A's path order, so the product is called before the bar is read again (F209-R2 c).
  const paths=pairs instanceof Section ? pairs.paths : [...new Set(pairs.flatMap(p=>[p.a.file,p.b.file]))];
  const ownerControlFiles=new Set();
  if(pairs instanceof Section) {
    for(const [file,records] of pairs.baseByPath) if(records.some(record=>record.role==='owner-context')) ownerControlFiles.add(file);
  } else for(const pair of pairs) if(pair.role==='owner-context') {
    ownerControlFiles.add(pair.a.file); ownerControlFiles.add(pair.b.file);
  }
  const products=new Map(), skipIssues={};
  for(let i=0;i<paths.length;i+=32) {
    const batch=paths.slice(i,i+32);
    const inProcess=emit(args.reader,root,batch,true), worker=emit(args.reader,root,batch,false);
    for(const file of batch) {
      const a=inProcess.get(file),b=worker.get(file);
      const observed={inProcess:readerState(a),worker:readerState(b)};
      const inProcessResource=isResourceRefusal(a),workerResource=isResourceRefusal(b);
      const transportMismatch=!equal(a,b);
      const resource=!transportMismatch&&inProcessResource&&workerResource&&refusalReason(a)===refusalReason(b);
      if(ownerControlFiles.has(file)&&resource) recordControlResourceRefusal(null,bar,file,observed,privateLog);
      else if(ownerControlFiles.has(file)&&transportMismatch&&(inProcessResource||workerResource)) {
        recordControlTransportMismatch(bar,file,observed,privateLog);
      }
      if(evidence) {
        const refs=pairs instanceof Section ? pairs.baseByPath.get(file) : null;
        if(!refs?.length) throw Error('pair evidence has no Pass-A base record');
        const origin=refs[0],base=origin.base;
        evidence.pair({bar,path:file,pathDigest:plan.inputDigests[file],base,
          baseDigest:base===null?null:plan.inputDigests[base],...(base===null?{control:'owner-context'}:{}),
          inProcess:a,worker:b});
      }
      const ar=results(a),br=results(b), skip=skipIssue(null,a,b);
      if(skip) { bump(skipIssues,skip); privateLog.push({bar,file,error:skip,expected:'read',observed:{inProcess:readerState(a),worker:readerState(b)}}); }
      // comparePairs reads one.inProcess and never one.worker, so the worker's spans are not kept.
      products.set(file,{inProcess:{error:ar.error,spans:group(ar.symbols),skip,resource},transportMismatch,resource,
        inProcessResource,workerResource,inProcessState:observed.inProcess,workerState:observed.worker});
    }
  }
  return comparePairs(pairs,products,bar,receipt,privateLog,skipIssues,args.nativeFacts);
}

const factsOf=(nativeFacts,file)=>nativeFacts instanceof FactsIndex ? nativeFacts.lookup(file) : nativeFacts[file];
function comparePairs(pairs,products,bar,receipt,privateLog = [],skipIssues={},nativeFacts={}) {
  const byShape=Object.fromEntries(shapes.map(name=>[name,{files:new Set(),refused:new Set()}]));
  const stat={files:new Set(products.keys()).size,offered:0,graded:0,bodyless:0,shapes:{},equalChanged:{},different:{},issues:{},supplemental:{},
    resourceFiles:{},resourcePresenceByShape:{},shapeStats:shapeStats()};
  Object.defineProperty(stat,'_gradedFileStats',{value:{files:new Set(),refused:new Set()},enumerable:false});
  Object.defineProperty(stat,'_baseStats',{value:{files:new Set(),refused:new Set(),byShape,controlRefused:false},enumerable:false});
  for(const p of pairs) {
    const one=products.get(p.a.file), two=products.get(p.b.file);
    if(p.role!=='owner-context') {
      stat._gradedFileStats.files.add(p.a.file); stat._gradedFileStats.files.add(p.b.file);
      if(one?.resource) stat._gradedFileStats.refused.add(p.a.file);
      if(two?.resource) stat._gradedFileStats.refused.add(p.b.file);
    }
    if(one?.resource) bump(stat.resourceFiles,p.a.file);
    if(two?.resource) bump(stat.resourceFiles,p.b.file);
    if(p.role==='owner-context'&&(one?.resource||two?.resource)) {
      stat._baseStats.controlRefused=true;
      for(const [file,product] of [[p.a.file,one],[p.b.file,two]]) if(product?.resource) {
        recordControlResourceRefusal(stat,bar,file,{inProcess:product.inProcessState,worker:product.workerState},privateLog,p);
      }
    }
    if(typeof p.base==='string') {
      stat._baseStats.files.add(p.base);
      const shape=byShape[p.a.shape]; shape?.files.add(p.base);
      if(one?.resource||two?.resource) {
        stat._baseStats.refused.add(p.base);
        shape?.refused.add(p.base);
      }
    }
    const supplement=p.role ? (stat.supplemental[p.role] ||= {offered:0,graded:0}) : null;
    if(one.transportMismatch||two.transportMismatch) {
      addIssue(stat,'transport-mismatch');
      privateLog.push({bar,error:'transport-mismatch',pair:p});
      continue;
    }
    const left=one.inProcess||one,right=two.inProcess||two;
    if(left.skip||right.skip) continue;
    if(left.resource||right.resource) {
      checkResourcePresence(factsOf(nativeFacts,p.a.file)||[p.a],left,stat,privateLog,bar,p.a.file);
      checkResourcePresence(factsOf(nativeFacts,p.b.file)||[p.b],right,stat,privateLog,bar,p.b.file);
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
  if(!expectation.skip && !expectation.reason && !resource) {
    const unlistedSkip=[row,worker].find(result=>typeof result?.result?.skipped==='string'&&result.result.skipped);
    const incompleteWithoutSymbols=[row,worker].some(result=>result?.result?.incomplete===true&&
      Array.isArray(result.result.symbols)&&result.result.symbols.length===0);
    const category=unlistedSkip?.result.skipped||(incompleteWithoutSymbols?'unlisted:incomplete':null);
    if(category) bump(expectation.control?(stat.wholeFileControls ||= {}):(stat.unlistedWholeFileWithholds ||= {}),category);
  }
  if(expectation.control && resource) recordControlResourceRefusal(stat,'b8',file,observed,privateLog);
  if(resource && !expectation.control && (expectation.skip || expectation.reason)) {
    stat.baseResourceFiles ||= {};
    stat.baseResourceFiles[file]=1;
    stat._gradedFileStats?.refused.add(file);
  }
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
    stat.resourceFiles[expectation.filename]=1;
    if(!expectation.control) stat._gradedFileStats?.refused.add(expectation.filename);
    if(expectation.control) stat.controlResourceRefused=true;
    else stat._baseStats.refused.add(expectation.filename);
    if(refusalDenom) refusalDenom.resourceFiles++;
    for (const expected of expectation.shape) {
      bump(stat.resourceNativeByShape,expected.shape);
      if(!expectation.control) stat._baseStats.byShape[expected.shape].refused.add(expectation.filename);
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

function* batchesOf(items,size) {
  if(items instanceof Section) yield* items.batches(size);
  else for(let i=0;i<items.length;i+=size) yield items.slice(i,i+size);
}
function gradeNodes(base,args,root,receipt,privateLog,capture) {
  // base is read as a stream, in today's order: the non-control count, the denominators, then the batches.
  let files=0;
  for(const f of base) if(!f.control) files++;
  const stat={files,offered:0,graded:0,bodyless:0,shapes:{},issues:{},shapeStats:shapeStats(),
    separatorFiles:{},separatorControls:{},resourceFiles:{},baseResourceFiles:{},resourceNativeByShape:{},resourcePresenceByShape:{},grammarRefusalPresence:{},
    refusalDenominators:{},lx53c:lx53cWithheld(),
    withheldFiles:{},wholeFileControls:{},unlistedWholeFileWithholds:{},grammarRefusalFiles:{},
    nativeRefusedGrammarAccepted:{files:0,records:0,withNode:0,withBody:0,withSignature:0,withContext:0}};
  Object.defineProperty(stat,'_gradedFileStats',{value:{files:new Set(),refused:new Set()},enumerable:false});
  const byShape=Object.fromEntries(shapes.map(name=>[name,{files:new Set(),refused:new Set()}]));
  Object.defineProperty(stat,'_baseStats',{value:{files:new Set(),refused:new Set(),byShape,controlRefused:false},enumerable:false});
  for(const item of base) {
    if(item.control) continue;
    stat._baseStats.files.add(item.filename);
    stat._gradedFileStats.files.add(item.filename);
    for(const expected of item.shape||[]) byShape[expected.shape].files.add(item.filename);
    const subject=/^source-(\d+)-/.exec(item.filename)?.[1]||'unknown';
    const denom=stat.refusalDenominators[subject] ||= {files:0,nativeEligibleByShape:{},grammarFiles:0,grammarEligibleByShape:{},resourceFiles:0,resourceNativeByShape:{}};
    denom.files++;
    for(const expected of item.shape||[]) bump(denom.nativeEligibleByShape,expected.shape);
    if(item.reason && !item.grammatical) {
      denom.grammarFiles++;
      for(const expected of item.shape||[]) bump(denom.grammarEligibleByShape,expected.shape);
    }
  }
  for(const batch of batchesOf(base,GRAIN)) {
    const names=batch.map(f=>f.filename);
    const first=emit(args.reader,root,names,true);
    const second=emit(args.reader,root,names,false);
    for(const expectation of batch) {
      const inProcess=first.get(expectation.filename),worker=second.get(expectation.filename);
      if(capture&&!expectation.control) capture(inProcess,worker,expectation);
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
function campaignShapeStatesWithControl(bars,controlRefused=false) {
  if(controlRefused) return Object.fromEntries(shapes.map(shape=>[shape,'FAIL']));
  return campaignShapeStates(bars);
}
function resourceBaseStats(plan,barName,bar) {
  const files=new Set(),refused=new Set();
  const byShape=Object.fromEntries(shapes.map(shape=>[shape,{files:new Set(),refused:new Set()}]));
  const refusedFiles=new Set([...Object.keys(bar?.resourceFiles||{}),...Object.keys(bar?.baseResourceFiles||{})]);
  if(barName==='b8') {
    for(const row of plan?.base||[]) {
      if(row.control) continue;
      files.add(row.filename);
      if(refusedFiles.has(row.filename)) refused.add(row.filename);
      for(const expected of row.shape||[]) {
        byShape[expected.shape]?.files.add(row.filename);
        if(refusedFiles.has(row.filename)) byShape[expected.shape]?.refused.add(row.filename);
      }
    }
  } else {
    for(const pair of plan?.bars?.[barName]||[]) {
      if(typeof pair.base!=='string') continue;
      files.add(pair.base);
      const hit=[pair.a?.file,pair.b?.file].some(file=>refusedFiles.has(file));
      if(hit) refused.add(pair.base);
      for(const shape of new Set([pair.a?.shape,pair.b?.shape].filter(Boolean))) {
        byShape[shape]?.files.add(pair.base);
        if(hit) byShape[shape]?.refused.add(pair.base);
      }
    }
  }
  return {files,refused,byShape};
}
function gradedFileResourceStats(plan,barName,bar) {
  const files=new Set(),refusedFiles=new Set([...Object.keys(bar?.resourceFiles||{}),...Object.keys(bar?.baseResourceFiles||{})]);
  if(barName==='b8') {
    for(const row of plan?.base||[]) if(!row.control) files.add(row.filename);
  } else {
    for(const pair of plan?.bars?.[barName]||[]) if(pair.role!=='owner-context') {
      files.add(pair.a.file); files.add(pair.b.file);
    }
  }
  const refused=[...refusedFiles].filter(file=>files.has(file)).length;
  return {files:files.size,refused,share:files.size?refused/files.size:0};
}
function applyCampaignResourceGuard(bars,plan) {
  const coverage=bars.b8;
  const baseRows=plan?.base||[];
  const selectedBase=new Set();
  const controls=new Set();
  for(const item of baseRows) {
    if(item.control) controls.add(item.filename);
    else selectedBase.add(item.filename);
  }
  const legacyRefusedFiles=new Set(Object.keys(coverage?.resourceFiles||{}));
  const baseRefusedFiles=new Set(legacyRefusedFiles);
  for(const bar of Object.values(bars)) {
    for(const file of Object.keys(bar.resourceFiles||{})) { legacyRefusedFiles.add(file); baseRefusedFiles.add(file); }
    for(const file of Object.keys(bar.baseResourceFiles||{})) baseRefusedFiles.add(file);
  }
  const refusedBase=new Set([...baseRefusedFiles].filter(file=>selectedBase.has(file)));
  let controlRefused=[...legacyRefusedFiles].some(file=>controls.has(file));
  for(const [name,pairs] of Object.entries(plan?.bars||{})) for(const pair of pairs) {
    if(pair.role==='owner-context'&&[pair.a?.file,pair.b?.file].some(file=>legacyRefusedFiles.has(file))) controlRefused=true;
    if(typeof pair.base==='string') {
      selectedBase.add(pair.base);
      if([pair.a.file,pair.b.file].some(file=>baseRefusedFiles.has(file))) refusedBase.add(pair.base);
    }
  }
  for(const [name,bar] of Object.entries(bars)) {
    bar.gradedFileResource=gradedFileResourceStats(plan,name,bar);
    if(bar._baseStats?.controlRefused || bar.controlResourceRefused) controlRefused=true;
    const stats=resourceBaseStats(plan,name,bar);
    for(const file of stats.files) selectedBase.add(file);
    for(const file of stats.refused) refusedBase.add(file);
    bar._resourceBaseStats=stats;
  }
  let legacySelected;
  if(plan instanceof PlanView) legacySelected=plan.selected;
  else {
    legacySelected=new Set((plan?.base||[]).filter(item=>!item.control).map(item=>item.filename));
    for(const pairs of Object.values(plan?.bars||{})) for(const pair of pairs) {
      legacySelected.add(pair.a.file); legacySelected.add(pair.b.file);
    }
  }
    const oldRefused=plan
      ? [...legacyRefusedFiles].filter(file=>legacySelected.has(file)).length
      : legacyRefusedFiles.size;
  const oldFiles=legacySelected.size||coverage?.files||0;
  const share=oldFiles ? oldRefused/oldFiles : 0;
  const tripped=oldFiles>0 && share>0.01;
  const selectedBaseFiles=plan instanceof PlanView ? plan.nonControlCount : selectedBase.size;
  const refusedBaseFiles=[...refusedBase].filter(file=>selectedBase.has(file)).length;
  const baseFileShare=selectedBaseFiles?refusedBaseFiles/selectedBaseFiles:0;
  const baseFileTripped=selectedBaseFiles>0&&baseFileShare>0.01;
  for(const bar of Object.values(bars)) {
    bar.campaignResourceShare=share;
    bar.campaignResourceGuard=tripped;
    const stats=bar._resourceBaseStats||{files:new Set(),refused:new Set(),byShape:{}};
    const all=stats.files;
    const perShape=stats.byShape;
    const barRefused=stats.refused;
    bar.baseFileResource={files:all.size,refused:[...barRefused].filter(file=>all.has(file)).length,
      share:all.size?[...barRefused].filter(file=>all.has(file)).length/all.size:0};
    for(const shape of shapes) {
      const bucket=perShape[shape]?.files||new Set(), numerator=[...barRefused].filter(file=>bucket.has(file)).length;
      if(bar.perShape?.[shape]) bar.perShape[shape].baseFileResource={files:bucket.size,refused:numerator,share:bucket.size?numerator/bucket.size:0};
    }
    bar.campaignBaseFileResource={selected:selectedBaseFiles,refused:refusedBaseFiles,share:baseFileShare,tripped:baseFileTripped};
    if(controlRefused) for(const row of Object.values(bar.perShape||{})) row.state='FAIL';
    else if(baseFileTripped) for(const row of Object.values(bar.perShape||{})) if(row.state==='PASS') row.state='INCONCLUSIVE';
    if(!controlRefused&&!baseFileTripped) continue;
    const states=Object.values(bar.perShape||{}).map(row=>row.state);
    bar.state=states.includes('FAIL')?'fail':states.includes('INCONCLUSIVE')?'inconclusive':'pass';
  }
  for(const bar of Object.values(bars)) delete bar._resourceBaseStats;
  return {files:oldFiles,refused:oldRefused,share,tripped,selectedBaseFiles,refusedBaseFiles,baseFileShare,baseFileTripped,controlRefused};
}
function observeShapeVerdict(state,item) {
  if(!item.error || item.error==='resource-refusal-excluded') return;
  if(item.unscoped===true) { state.unscoped=true; return; }
  const found=[];
  if(item.pair) found.push(item.pair.a?.shape,item.pair.b?.shape);
  if(item.expected?.shape) found.push(item.expected.shape);
  if(item.extra?.kind) {
    const owners=shapes.filter(name=>require('./native.cjs').kindSets[name].includes(item.extra.kind));
    if(owners.length===1) found.push(owners[0]); else state.unscoped=true;
  }
  const unique=[...new Set(found.filter(Boolean))];
  if(unique.length===1) state.failing.add(unique[0]);
  else state.unscoped=true;
}
function operationalShapeVerdict(privateLog) {
  let state={failing:new Set(),unscoped:false};
  if(privateLog instanceof FindingsSpool) state=privateLog.verdict;
  else for(const item of privateLog) observeShapeVerdict(state,item);
  const failing=new Set(state.failing);
  if(state.unscoped) for(const name of shapes) failing.add(name);
  return Object.fromEntries(shapes.map(name=>[name,failing.has(name)?'FAIL':'INCONCLUSIVE']));
}
// The run's private findings, appended as they are found (F209-R6 b). private-findings.json gets the bytes
// of JSON.stringify(privateLog,null,2)+'\n': an element at depth 1 is its own two-space text with every line
// after the first indented two more spaces, since a JSON string never holds a raw line feed. The verdict of
// an operational stop is kept as entries arrive.
class FindingsSpool {
  constructor(dir) {
    this.spool=new Spool(path.join(dir,'.findings'));
    this.count=0;
    this.verdict={failing:new Set(),unscoped:false};
  }
  push(entry) {
    const text=JSON.stringify(entry,null,2);
    this.spool.append((this.count?',\n':'[\n')+'  '+(text===undefined?'null':text.replace(/\n/g,'\n  ')));
    this.count++;
    observeShapeVerdict(this.verdict,entry);
  }
  publish(file) {
    if(!this.count) { this.spool.discard(); fs.writeFileSync(file,'[]\n',{mode:0o600,flag:'wx'}); return; }
    this.spool.append('\n]\n');
    this.spool.publish(file);
  }
  discard() { this.spool.discard(); }
}
const discardingLog={push() {}};
// The regrade's capture of one transport: rows appended to a mode 0600 spool as they are graded and
// projected for the identity check, published under the capture name, hashed as written.
function captureSpool(file,projector) {
  const spool=new Spool(file), projection=projector();
  let rows=0;
  return {
    add(row) { spool.append(JSON.stringify(row)+'\n'); rows++; projection.add(row); },
    publish(final) { if(!rows) spool.append('\n'); spool.publish(final); return spool.sha256; },
    discard() { spool.discard(); },
    projection,
  };
}
const shaFile=hashFile;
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
      result.state!=='fail'&&result.state!=='inconclusive'&&result.state!=='pass') return false;
  const recomputedBars=structuredClone(result.bars);
  const guard=applyCampaignResourceGuard(recomputedBars,plan);
  if(!equal(recomputedBars,result.bars)||!equal(guard,result.resourceGuard)) return false;
  const shapeStates=campaignShapeStatesWithControl(recomputedBars,guard.controlRefused);
  if(!equal(shapeStates,result.shapeStates)||result.state!==campaignStateFromBars(recomputedBars)) return false;
  const cell=cellVerdict(result.shapeStates,result.carried,result.identityCarryVerified,guard.baseFileTripped);
  return result.cell===cell&&result.lx54eVerdict===(cell==='FAIL'?'FAIL':cell==='PASS'?'PASS':'INCONCLUSIVE');
}

const campaignBars=['b2','b3','b5','b6','b8'];
// A plan section carries the digest pass A took over '['+JSON.stringify(e1)+','+...+']', which is
// JSON.stringify(rows) of the parsed section.
const frozenOf=rows=>rows instanceof Section ? {...rows.frozen} : {items:rows.length,sha256:sha(Buffer.from(JSON.stringify(rows)))};
function bindFrozenPopulation(stat,rows) {
  stat.frozenPopulation=frozenOf(rows);
  return stat;
}
function barsMatchFrozenPopulation(bars,plan) {
  if(!bars||!plan||Object.keys(bars).length!==campaignBars.length||campaignBars.some(name=>!Object.hasOwn(bars,name))) return false;
  for(const name of campaignBars) {
    const rows=name==='b8'?plan.base:plan.bars?.[name];
    const bar=bars[name];
    if(!(Array.isArray(rows)||rows instanceof Section)||!bar?.perShape||!equal(Object.keys(bar.perShape).sort(),[...shapes].sort())||
        !equal(bar.frozenPopulation,frozenOf(rows))) return false;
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
  const priorPlan=readPlan(path.join(prior,'private-plan.json'),{stage:'carry',baseLabel:'prior base'});
  try {
    const priorResultBytes=fs.readFileSync(path.join(prior,'campaign-result.json'));
    const priorResult=JSON.parse(priorResultBytes);
    // Each capture is read once, at its first use: that read hashes it, parses it and projects it (F209-R2 d).
    const projector=identityProjector(priorPlan.nonControlIndex(),proof.repairedShapes);
    const priorIn=captureOnce(path.join(prior,'campaign-output-inprocess.jsonl'),projector),priorWorker=captureOnce(path.join(prior,'campaign-output-worker.jsonl'),projector);
    const afterIn=captureOnce(path.join(regradeDir,'campaign-output-inprocess.jsonl'),projector),afterWorker=captureOnce(path.join(regradeDir,'campaign-output-worker.jsonl'),projector);
    const regradeResultBytes=fs.readFileSync(path.join(regradeDir,'regrade-result.json'));
    const regradeResult=JSON.parse(regradeResultBytes);
    const pins=proofPins(priorReceipt.subjects);
    if(priorReceipt.plan!==priorPlan.sha256||priorPlan.version!==1||priorPlan.manifest!==priorReceipt.manifest||priorPlan.instrument!==priorReceipt.instrument||
      proof.prior.plan!==priorReceipt.plan||proof.prior.manifest!==priorReceipt.manifest||
      proof.prior.instrument!==priorReceipt.instrument||!equal(proof.prior.pins,pins)||
      proof.prior.reader?.commit!==priorResult.reader?.commit||proof.prior.reader?.sha256!==priorResult.reader?.sha256||
      proof.prior.result!==sha(priorResultBytes)||proof.prior.inProcess!==priorIn.sha256||proof.prior.worker!==priorWorker.sha256||
      proof.prior.planBytes!==priorPlan.sha256||proof.prior.receipt!==sha(priorReceiptBytes)||
      proof.regrade.plan!==priorReceipt.plan||proof.regrade.instrument!==instrument||proof.regrade.reader?.commit!==reader.commit||
      proof.regrade.reader?.sha256!==reader.sha256||proof.regrade.result!==sha(regradeResultBytes)||
      proof.regrade.inProcess!==afterIn.sha256||proof.regrade.worker!==afterWorker.sha256||
      !campaignResultMatchesReceipt(priorResult,priorReceipt,priorPlan)||
      regradeResult.state!=='complete'||regradeResult.preflight!==priorReceipt.plan||regradeResult.instrument!==instrument||
      regradeResult.reader?.commit!==reader.commit||regradeResult.reader?.sha256!==reader.sha256||
      !barsMatchFrozenPopulation(regradeResult.bars,priorPlan)||
      !equal(regradeResult.shapeStates,campaignShapeStatesWithControl(regradeResult.bars,regradeResult.resourceGuard?.controlRefused))||
      !equal(proof.regrade.pins,pins)||!equal(proof.regrade.shapeStates,regradeResult.shapeStates)) {
      throw Error('identity carry proof bindings do not match captures, verdict, plan, instrument, pins or reader');
    }
    priorPlan.nonControlBase();
    const identity=identityProvenFrom(priorIn.rows(),priorWorker.rows(),afterIn.rows(),afterWorker.rows());
    const carried=Object.fromEntries(shapes.map(shape=>[shape,identity&&priorResult.shapeStates?.[shape]==='PASS'&&regradeResult.shapeStates[shape]==='PASS']));
    if(!identity||proof.identityProven!==identity||!equal(proof.carried,carried)) throw Error('identity carry proof does not recompute');
    return carried;
  } finally { priorPlan.close(); }
}

function runRegrade(args,runtimeDigest,instrument) {
  fs.mkdirSync(args.private,{mode:0o700});
  const prior=args.prior;
  const receipt=load(path.join(prior,'preflight.json'));
  const plan=readPlan(path.join(prior,'private-plan.json'),{stage:'regrade'});
  const spools=[];
  try { regradeCohort(args,instrument,prior,receipt,plan,spools); }
  finally {
    for(const spool of spools) spool.discard();
    plan.close();
  }
}
function regradeCohort(args,instrument,prior,receipt,plan,spools) {
  if(receipt.plan!==plan.sha256||plan.version!==1||receipt.runtime===undefined||!Array.isArray(receipt.subjects)||receipt.subjects.some(s=>!s.commit||!s.pathDigest)||
    !Array.isArray(args.repairShapes)||!args.repairShapes.length||args.repairShapes.some(s=>!shapes.includes(s))) {
    throw Error('spent cohort regrade receipt mismatch');
  }
  const source=path.join(prior,'source');
  for(const [file,digest] of Object.entries(plan.inputDigests)) if(sha(fs.readFileSync(path.join(source,file)))!==digest) {
    throw Error('spent cohort input digest mismatch');
  }
  const previous=load(path.join(prior,'campaign-result.json'));
  if(!campaignResultMatchesReceipt(previous,receipt,plan)) throw Error('prior campaign result does not recompute from its bound bars and preflight');
  const reader=readerIdentity(args),privateLog=discardingLog,bars={};
  const projector=identityProjector(plan.nonControlIndex(),args.repairShapes);
  const priorInFile=path.join(prior,'campaign-output-inprocess.jsonl'),priorWorkerFile=path.join(prior,'campaign-output-worker.jsonl');
  // The prior captures are read once, here, before the product: hashed, parsed and projected (F209-R2 d).
  const priorIn=captureOnce(priorInFile,projector),priorWorker=captureOnce(priorWorkerFile,projector);
  const beforeIn=priorIn.rows();
  const beforeWorker=priorWorker.rows();
  const currentIn=captureSpool(path.join(args.private,'.capture-inprocess'),projector);
  spools.push(currentIn);
  const currentWorker=captureSpool(path.join(args.private,'.capture-worker'),projector);
  spools.push(currentWorker);
  const capture=(a,b)=>{currentIn.add(a);currentWorker.add(b);};
  try {
    args.nativeFacts=plan.nativeFacts;
    for(const key of ['b2','b3','b5','b6']) bars[key]=bindFrozenPopulation(
      gradePairs(plan.bars[key],key,args,source,receipt,privateLog),plan.bars[key]);
    bars.b8=bindFrozenPopulation(gradeNodes(plan.base,args,source,receipt,privateLog,capture),plan.base);
  } catch(error) {
    put(path.join(args.private,'regrade-result.json'),{state:'operational-stop',reader,preflight:receipt.plan,bars:{b8:{lx53c:lx53cWithheld()}}});
    throw Error('spent cohort regrade stopped operationally'+(error instanceof PlanChanged ? ': '+error.message : ''));
  }
  const resourceGuard=applyCampaignResourceGuard(bars,plan);
  const shapeStates=campaignShapeStatesWithControl(bars,resourceGuard.controlRefused);
  plan.nonControlBase();
  const identity=identityProvenFrom(beforeIn,beforeWorker,currentIn.projection,currentWorker.projection);
  const carried=Object.fromEntries(shapes.map(shape=>[shape,identity&&previous.shapeStates?.[shape]==='PASS'&&shapeStates[shape]==='PASS']));
  const currentInSha=currentIn.publish(path.join(args.private,'campaign-output-inprocess.jsonl'));
  const currentWorkerSha=currentWorker.publish(path.join(args.private,'campaign-output-worker.jsonl'));
  put(path.join(args.private,'regrade-result.json'),{state:'complete',reader,preflight:receipt.plan,instrument,bars,shapeStates,resourceGuard});
  const priorPins=proofPins(receipt.subjects);
  const priorResultFile=path.join(prior,'campaign-result.json');
  put(path.join(args.private,'identity-check.json'),{version:1,identityProven:identity,repairedShapes:args.repairShapes,carried,shapeStates,
    prior:{directory:prior,plan:receipt.plan,manifest:receipt.manifest,instrument:receipt.instrument,pins:priorPins,
      reader:previous.reader,result:shaFile(priorResultFile),inProcess:priorIn.sha256,worker:priorWorker.sha256,
      planBytes:plan.sha256,receipt:shaFile(path.join(prior,'preflight.json'))},
    regrade:{plan:receipt.plan,instrument,pins:priorPins,reader,result:shaFile(path.join(args.private,'regrade-result.json')),
      inProcess:currentInSha,worker:currentWorkerSha,shapeStates}});
}

function run(args,runtimeDigest,instrument) {
  const source=path.join(args.private,'source');
  const receipt=load(path.join(args.private,'preflight.json'));
  const plan=readPlan(path.join(args.private,'private-plan.json'),{stage:'run'});
  try { runCampaign(args,runtimeDigest,instrument,source,receipt,plan); }
  finally { plan.close(); }
}
function runCampaign(args,runtimeDigest,instrument,source,receipt,plan) {
  validateRunSeal(plan,receipt,args,runtimeDigest,instrument);
  for(const [file,digest] of Object.entries(plan.inputDigests)) {
    if(!safeFile.test(file) || sha(fs.readFileSync(path.join(source,file)))!==digest) throw Error('frozen case bytes differ');
  }
  // Pass A checked every pair of every bar, then every base item, against the frozen files. Its first failure
  // is thrown here, where today's loops throw it.
  if(plan.deferred) throw plan.deferred;
  validatePairBases(plan);
  assertEvidenceTargetsAbsent(args.private);
  const reader=readerIdentity(args);
  let carryStates={},carryVerified=false;
  if(args.carry) {
    const carried=verifyCarryProof(args.carry,reader,instrument);
    carryVerified=true;
    carryStates=Object.fromEntries(Object.entries(carried).filter(([,proved])=>proved).map(([shape])=>[shape,'PASS']));
  }
  const evidence=args.carry ? null : new CampaignEvidence(args.private);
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
  const privateLog=new FindingsSpool(args.private);
  let evidenceDigest;
  try {
    args.nativeFacts=plan.nativeFacts;
    for(const key of ['b2','b3','b5','b6']) bars[key]=bindFrozenPopulation(
      gradePairs(plan.bars[key],key,args,source,receipt,privateLog,evidence,plan),plan.bars[key]);
    bars.b8=bindFrozenPopulation(gradeNodes(plan.base,args,source,receipt,privateLog,(a,b,row)=>{
      capture(a,b);
      if(evidence && !row.control) evidence.base(baseEvidence(row.filename,plan.inputDigests[row.filename],row,a,b), row.shape);
    }),plan.base);
    if(evidence) {
      evidence.assertComplete(plan);
      evidenceDigest=evidence.finish();
    }
  } catch (error) {
    try { evidence?.close(); } catch {}
    privateLog.discard();
    const shapeStates=operationalShapeVerdict(privateLog);
    const state=Object.values(shapeStates).includes('FAIL')?'FAIL':'INCONCLUSIVE';
    // T101-R2: a stop keeps the withheld LX-53c entry. B8 is graded last, so a stop holds no B8 figure.
    put(path.join(args.private,'campaign-result.json'),{state:'operational-stop',lx54eVerdict:state,shapeStates,reader,instrument,preflight:receipt.plan,
      bars:{...bars,b8:{lx53c:lx53cWithheld()}},
      wholeFileWithholds:{native:receipt.wholeFileWithholds||{},product:bars.b8?.withheldFiles||{},unlisted:bars.b8?.unlistedWholeFileWithholds||{}}});
    fs.writeFileSync(path.join(args.private,'private-error.log'),String(error.stack),{flag:'wx',mode:0o600});
    throw Error('the sole reader campaign stopped'+(error instanceof PlanChanged ? ' ('+error.message+')' : '')+'; see its private error log');
  }
  privateLog.publish(path.join(args.private,'private-findings.json'));
  const resourceGuard=applyCampaignResourceGuard(bars,plan);
  const shapeStates=campaignShapeStatesWithControl(bars,resourceGuard.controlRefused);
  const guardedCell=cellVerdict(shapeStates,carryStates,carryVerified,resourceGuard.baseFileTripped);
  const guardedState=Object.values(bars).some(b=>b.state==='fail')?'fail':
    Object.values(bars).some(b=>b.state==='inconclusive')?'inconclusive':'pass';
  put(path.join(args.private,'campaign-result.json'),{state:guardedState,lx54eVerdict:guardedCell==='FAIL'?'FAIL':guardedCell==='PASS'?'PASS':'INCONCLUSIVE',
    cell:guardedCell,shapeStates,carried:carryStates,identityCarryVerified:carryVerified,reader,instrument,preflight:receipt.plan,bars,resourceGuard,
    wholeFileWithholds:{native:receipt.wholeFileWithholds||{},product:bars.b8.withheldFiles,unlisted:bars.b8.unlistedWholeFileWithholds}});
  if(evidence) writeEvidenceDigests(args.private,evidenceDigest);
}
module.exports={run,runRegrade,runCampaign,validateRunSeal,validatePairBases,CampaignEvidence,assertEvidenceTargetsAbsent,probeBase,syntaxCount,baseEvidence,writeEvidenceDigests,
  comparePairs,gradePairs,identityProjector,identityProvenFrom,captureOnce,fact,gradeNode,gradeNodes,emit,isResourceRefusal,refusalReason,
  identityProjection,identityProven,cellVerdict,operationalShapeVerdict,verifyCarryProof,applyCampaignResourceGuard,campaignShapeStatesWithControl,
  checkResourcePresence,campaignResultMatchesReceipt,bindFrozenPopulation,barsMatchFrozenPopulation,finalize};
