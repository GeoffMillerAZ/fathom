#!/usr/bin/env node
'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const fatalUTF8 = new TextDecoder('utf-8',{fatal:true,ignoreBOM:true});
const { createHash } = require('node:crypto');
const { readManifest, selection, blob, sha } = require('./selection.cjs');
const pins = require('./runtime.json');
const { predictedSkip } = require('./skip.cjs');
const { writeFrame } = require('./plan-reader.cjs');
const instrumentFiles = ['holdout.cjs', 'selection.cjs', 'native.cjs', 'pairs.cjs', 'mutations.cjs', 'grade.cjs', 'protocol.cjs', 'skip.cjs', 'plan-reader.cjs'];
const { minima, shapes, lx53cWithheld } = require('./protocol.cjs');

function runtime(dir) {
  const listing = fs.readFileSync(path.join(dir, 'files.sha256'));
  const digest = sha(listing);
  if (digest !== fs.readFileSync(path.join(__dirname, 'runtime-file-list.sha256'), 'utf8').trim()) throw Error('runtime manifest digest mismatch');
  for (const row of listing.toString().trimEnd().split('\n')) {
    const m = /^([a-f0-9]{64})  ([-_a-zA-Z0-9./@]+)$/.exec(row);
    if (!m || m[2].startsWith('/') || m[2].split('/').includes('..')) throw Error('invalid runtime checksum entry');
    const target = fs.realpathSync(path.join(dir, m[2]));
    if (!target.startsWith(dir + path.sep) || sha(fs.readFileSync(target)) !== m[1]) throw Error('runtime file digest mismatch');
  }
  if (process.version !== pins.node.version || process.platform !== pins.node.platform || process.arch !== pins.node.arch ||
      fs.realpathSync(process.execPath) !== fs.realpathSync(path.join(dir, 'bin/node')) ||
      sha(fs.readFileSync(process.execPath)) !== pins.node.sha256 ||
      process.env.DYLD_LIBRARY_PATH !== path.join(dir, 'lib')) throw Error('launch with the transferred node.sh');
  process.env.FATHOM_LX54E_RUNTIME = dir;
  const native = require('./native.cjs');
  const prettier = require(path.join(dir, 'tools/prettier'));
  if (native.ts.version !== pins.typescript.version || prettier.version !== pins.prettier.version) throw Error('oracle version mismatch');
  return { digest, native };
}

function scanGrammar(dir, files, rt) {
  if (!files.length) return [];
  const input = files.map(file => path.join(dir, file) + '\n').join('');
  if (dir.includes('\n')) throw Error('the private scratch root must not contain a newline');
  const results = execFileSync(path.join(rt, 'bin/grammar-scan'), [], { input, encoding: 'utf8', maxBuffer: 32*1024*1024 }).trimEnd().split('\n');
  if (results.length !== files.length) throw Error('grammar scan lost inputs');
  return results.map((line,i) => {
    const [ordinal, refusal, ...splits] = line.split('\t');
    if (String(i) !== ordinal || !['0','1'].includes(refusal)) throw Error('invalid grammar scan receipt');
    return { refusal: refusal === '1', splits: splits.map(x => x.split(',').map(Number)) };
  });
}

function writeNew(filename, data) {
  fs.writeFileSync(filename, data, {mode:0o600, flag:'wx'});
}

// The plan's token-stream records are not held in the heap until the seal (T97-R3 measurement: the
// per-file native inventories and the pair records grew with every saved file). Native inventories are
// recomputed one file at a time from the saved bytes while the plan is written, and pair records are
// spooled to the private directory as they are supplied. The plan bytes equal JSON.stringify(seal)+LF, written
// one element at a time in the frame of plan-reader.cjs, so no section is held as one string (F208, F209).
function nativeFacts(native, record, filename, bytes) {
  const parsed=native.parse(filename,bytes);
  return parsed.sf ? native.list(parsed.sf).filter(entry=>!entry.reason).map(entry=>record(entry,parsed.sf,filename)) : [];
}

function pairSummary(p) {
  const side=s=>({file:s.file,shape:s.shape,bodyless:s.bodyless,span:{start_byte:s.span.start_byte,end_byte:s.span.end_byte}});
  return {...(p.role?{role:p.role}:{}),...(Object.hasOwn(p,'base')?{base:p.base}:{}),a:side(p.a),b:side(p.b),expect:p.expect,changedSpan:p.changedSpan};
}

// Every byte or a stop (F194-R2 a): fs.writeSync may write fewer bytes than it was given, for example on a
// full disk or under a file size limit. A call that writes nothing or throws stops the stage with an error.
function writeAll(fd, bytes) {
  for(let at=0;at<bytes.length;) {
    const n=fs.writeSync(fd,bytes,at,bytes.length-at);
    if(!(n>0)) throw Error('short write: '+at+' of '+bytes.length+' bytes written');
    at+=n;
  }
  return bytes.length;
}

// The plan is read back from the closed file (F194-R2 b, c): every expected byte, an early end stops the stage,
// and a byte past the expected size stops it too.
function readBack(filename, expected) {
  const fd=fs.openSync(filename,'r');
  const hash=createHash('sha256'), chunk=Buffer.alloc(8*1024*1024);
  let at=0;
  try {
    while(at<expected) {
      const n=fs.readSync(fd,chunk,0,Math.min(chunk.length,expected-at),at);
      if(n<=0) throw Error('plan read-back ended early: '+at+' of '+expected+' bytes');
      hash.update(chunk.subarray(0,n));
      at+=n;
    }
    if(fs.readSync(fd,chunk,0,1,at)!==0) throw Error('plan read-back found bytes past '+expected);
  } finally { fs.closeSync(fd); }
  return { sha256:hash.digest('hex'), size:at };
}

// One bar's pair records, copied from its spool: the lines joined by commas, without the last line feed.
function copySpool(spool, put) {
  const size=fs.fstatSync(spool.fd).size, chunk=Buffer.alloc(8*1024*1024);
  for(let at=0;at<size;) {
    const n=fs.readSync(spool.fd,chunk,0,Math.min(chunk.length,size-at),at);
    if(n<=0) throw Error('pair spool read failed');
    at+=n;
    const part=Buffer.from(chunk.subarray(0,at===size?n-1:n));
    for(let j=part.indexOf(10);j>=0;j=part.indexOf(10,j+1)) part[j]=44;
    put(part);
  }
}

function writePlan(filename, sections) {
  const fd=fs.openSync(filename,'wx',0o600);
  const hash=createHash('sha256');
  let written=0;
  const put=chunk=>{ const bytes=typeof chunk==='string'?Buffer.from(chunk):chunk; hash.update(bytes); written+=writeAll(fd,bytes); };
  try {
    writeFrame(put, sections);
  } finally { fs.closeSync(fd); }
  const counted=hash.digest('hex'), back=readBack(filename,written);
  if(back.size!==written || back.sha256!==counted) throw Error('plan read-back differs from the bytes written');
  return back.sha256;
}

function instrumentDigest() {
  return sha(Buffer.concat(instrumentFiles.map(file => fs.readFileSync(path.join(__dirname, file)))));
}

function nativeStats(batch,sourceDir) {
  const empty={pairs:0,bodyless:0,byShape:{},qualifiedByShape:{},bodylessByShape:{},offeredByShape:{},
    offeredPairsByShape:{},bodylessGroupByShape:{},qualifiedBodylessGroupByShape:{},equalChanged:{},changed:{},supplemental:{}};
  const offered=new Set();
  for(const p of batch) {
    if(p.role) { empty.supplemental[p.role]=(empty.supplemental[p.role]||0)+1; continue; }
    empty.pairs++;
    empty.byShape[p.a.shape]=(empty.byShape[p.a.shape]||0)+1;
    empty.offeredPairsByShape[p.a.shape]=(empty.offeredPairsByShape[p.a.shape]||0)+1;
    const withinCap=[p.a,p.b].every(side=>fs.statSync(path.join(sourceDir,side.file)).size<500000);
    if(withinCap)empty.qualifiedByShape[p.a.shape]=(empty.qualifiedByShape[p.a.shape]||0)+1;
    if(['function','method'].includes(p.a.shape)&&p.a.bodyless&&p.b.bodyless) {
      empty.bodylessGroupByShape[p.a.shape]=(empty.bodylessGroupByShape[p.a.shape]||0)+1;
      if(withinCap)empty.qualifiedBodylessGroupByShape[p.a.shape]=(empty.qualifiedBodylessGroupByShape[p.a.shape]||0)+1;
    }
    if(withinCap&&p.a.bodyless&&p.b.bodyless) {
      empty.bodyless++;
      empty.bodylessByShape[p.a.shape]=(empty.bodylessByShape[p.a.shape]||0)+1;
    }
    for(const side of [p.a,p.b]) {
      const filename=path.join(sourceDir,side.file);
      if(fs.statSync(filename).size>=500000) continue;
      const key=[side.shape,side.file,side.span.start_byte,side.span.end_byte].join('\0');
      if(!offered.has(key)) { offered.add(key); empty.offeredByShape[side.shape]=(empty.offeredByShape[side.shape]||0)+1; }
    }
    for(const [key,v] of Object.entries(p.expect)) {
      if(v==='equal'&&p.changedSpan) empty.equalChanged[key]=(empty.equalChanged[key]||0)+1;
      if(v==='different') empty.changed[key]=(empty.changed[key]||0)+1;
    }
  }
  return empty;
}

function cappedShapes(nativeBars,subjects) {
  const caps=Object.fromEntries(['b2','b3','b5','b6','b8'].map(bar=>[bar,[]]));
  for(const shape of shapes) {
    if((nativeBars.b2.qualifiedByShape[shape]||0)<61) caps.b2.push(shape);
    if((nativeBars.b8.offeredByShape[shape]||0)<61) caps.b8.push(shape);
    for(const bar of ['b3','b5','b6']) {
      const eligible=subjects.reduce((n,s)=>n+(s.counts.capEligibleByShape?.[shape]||0),0);
      if(eligible<60||(nativeBars[bar].qualifiedByShape[shape]||0)<30)caps[bar].push(shape);
    }
  }
  const bodylessGroupCount=(bar,key)=>Object.values(nativeBars[bar][key]||{}).reduce((sum,count)=>sum+count,0);
  if(bodylessGroupCount('b2','qualifiedBodylessGroupByShape')<61) caps.b2.push('function','method');
  if(bodylessGroupCount('b8','bodylessGroupByShape')<61) caps.b8.push('function','method');
  for(const bar of ['b3','b5','b6']) if(bodylessGroupCount(bar,'qualifiedBodylessGroupByShape')<30) caps[bar].push('function','method');
  return Object.fromEntries(Object.entries(caps).map(([bar,names])=>[bar,[...new Set(names)].sort()]));
}

function validateDryPairBase(pair, baseRows) {
  if (!pair || typeof pair !== 'object' || !Object.hasOwn(pair, 'base')) throw Error('generated pair has no base key');
  const owner = pair.role === 'owner-context';
  if (owner !== (pair.base === null)) throw Error('generated pair base must be null exactly for owner-context');
  if (pair.base === null) return null;
  if (typeof pair.base !== 'string' || !baseRows.some(row => row && row.filename === pair.base && !row.control &&
      !Object.hasOwn(row, 'skip') && !Object.hasOwn(row, 'reason'))) throw Error('generated pair base is not an eligible frozen base row');
  return pair.base;
}

// The dry stage calls this exact writer for each supplied pool. Validation precedes
// both the plan spool write and the bar summary update.
function writeGeneratedPairs({ bar, ext, files, pairs, baseRows, start, save, writePair, recordPair }) {
  const remap = new Map();
  let next = start;
  for (const [file, text] of files) {
    const name = 'variant-' + next++ + '.' + ext;
    remap.set(file, name);
    save(name, Buffer.from(text));
  }
  for (const input of pairs) {
    validateDryPairBase(input, baseRows);
    input.a.file = remap.get(input.a.file);
    input.b.file = remap.get(input.b.file);
    if (!input.a.file || !input.b.file) throw Error('case references an unfrozen input');
    writePair(bar, input);
    recordPair(bar, input);
  }
  return next;
}

async function freeze(args, environment) {
  const { native, digest } = environment;
  const { record, formatPool, bump } = require('./pairs.cjs');
  const { mutation, ownerControl } = require('./mutations.cjs');
  const manifest = readManifest(args.manifest);
  fs.mkdirSync(args.private, {mode:0o700});
  const directory = path.join(args.private,'source');
  fs.mkdirSync(directory,{mode:0o700});
  const base = [], inputDigests = {}, accepted = [], subjects = [], variantSkips = new Map();
  function save(filename, bytes) {
    writeNew(path.join(directory, filename), bytes);
    inputDigests[filename] = sha(bytes);
  }
  for (const [index, pin] of manifest.subjects.entries()) {
    const { files, digest: pathDigest } = selection(pin);
    const counts = { slot:index+1, commit:pin.commit, pathDigest, files:files.length, refusals:{}, eligible:0, eligibleByShape:{}, capEligibleByShape:{}, bodyless:0,
      splitKeywordPairs:0, nativeRefusedGrammarAccepted:0 };
    const rawRows = [];
    for (const [i,item] of files.entries()) {
      if (item.reason) {
        bump(counts.refusals,item.reason);
        continue;
      }
      const filename = 'source-' + index + '-' + i + '.' + item.ext;
      const bytes = blob(pin.root,item.blob);
      save(filename,bytes);
      const skip=predictedSkip(bytes);
      if(skip) {
        bump(counts.refusals,'skip:'+skip);
        base.push({filename,skip,shape:[]});
        continue;
      }
      rawRows.push({ item, filename, parsed:native.parse(item.logical,bytes), bytes });
    }
    const grammar = scanGrammar(directory,rawRows.map(row => row.filename),args.runtime);
    for (let i=0;i<rawRows.length;i++) {
      const { item, filename, parsed, bytes } = rawRows[i];
      const cst = grammar[i];
      counts.splitKeywordPairs += cst.splits.length;
      const sf=parsed.sf || (parsed.reason==='file-line-separator' ? native.ts.createSourceFile(item.logical,fatalUTF8.decode(bytes),native.ts.ScriptTarget.Latest,true) : null);
      const entries=sf ? native.list(sf,cst.splits) : [];
      // Native ambient sites stay frozen in the sealed plan: B8's frozen population binds plan.base.
      // The LX-53c side reading over them is withheld (T101).
      const directProgramVariable=e=>e.shape==='variable' && native.ts.isIdentifier(e.node.name) && e.statement?.parent===sf;
      const lx53c=sf ? entries.filter(e=>directProgramVariable(e)&&native.isAmbient(e.node,sf)).map(e=>{
        const flags=e.statement.declarationList.flags;
        const keyword=flags&native.ts.NodeFlags.Const?'const':flags&native.ts.NodeFlags.Let?'let':'var';
        return {...record(e,sf,filename),keyword};
      }) : [];
      const lx53cUniverse=sf ? entries.filter(directProgramVariable).map(e=>record(e,sf,filename)) : [];
      if (parsed.reason === 'file-line-separator') {
        const reason = parsed.reason;
        bump(counts.refusals,reason);
        base.push({ filename, shape:[], reason, grammatical:!cst.refusal, separators:parsed.separators || [],lx53c,lx53cUniverse });
        continue;
      }
      if (cst.refusal && parsed.sf) {
        const eligible=entries.filter(n=>!n.reason);
        bump(counts.refusals,'grammar-refusal');
        base.push({filename,shape:eligible.map(n=>record(n,parsed.sf,filename)),reason:'grammar-refusal',grammatical:false,lx53c,lx53cUniverse});
        continue;
      }
      if (!parsed.sf) {
        const reason = parsed.reason || 'grammar-error';
        bump(counts.refusals,reason);
        if (reason === 'native-parse-refusal' && !cst.refusal) counts.nativeRefusedGrammarAccepted++;
        base.push({ filename, shape:[], reason, grammatical:!cst.refusal, separators:parsed.separators || [],lx53c,lx53cUniverse });
        continue;
      }
      const eligible = entries.filter(e => !e.reason);
      for (const n of entries) {
        if (n.reason) bump(counts.refusals,'declaration:' + n.reason);
      }
      for (const n of eligible) {
        counts.eligible++;
        bump(counts.eligibleByShape,n.shape);
        if(bytes.length<500000)bump(counts.capEligibleByShape,n.shape);
        if (n.bodyless) counts.bodyless++;
      }
      base.push({ filename, shape:eligible.map(n => record(n,parsed.sf,filename)),lx53c,lx53cUniverse });
      accepted.push({ file:item.logical, filename, subject:String(index).padStart(4,'0'), ext:item.ext, sf:parsed.sf, eligible });
    }
    subjects.push({ pathDigest, counts });
  }

  const bars = { b2: [], b3: [], b5: [], b6: [] };
  const spools = Object.keys(bars).map(bar => {
    const filename = path.join(args.private, '.pairs-' + bar);
    return [bar, { filename, fd: fs.openSync(filename, 'wx+', 0o600) }];
  });
  const spool = Object.fromEntries(spools);
  const generated = {};
  let next = 0;
  function skippedVariant(bar,ext,text,skip) {
    const bytes=Buffer.from(text), key=ext+':'+sha(bytes);
    const counts=variantSkips.get(key)?.counts||{};
    bump(counts,bar);
    if(variantSkips.has(key)) return;
    const filename='variant-'+next+++'.'+ext;
    save(filename,bytes);
    variantSkips.set(key,{skip,counts});
    base.push({filename,skip,shape:[],control:true});
  }
  function supply(bar, ext, files, pairs) {
    next = writeGeneratedPairs({ bar, ext, files, pairs, baseRows: base, start: next, save,
      writePair: (name, input) => writeAll(spool[name].fd, Buffer.from(JSON.stringify(input) + '\n')),
      recordPair: (name, input) => bars[name].push(pairSummary(input)) });
  }
  const refusalControls = [];
  const controlText = separator => `/* before${separator}after */ export function refusalProbe() { return 1; }\n`;
  for (const separator of ['\r','\u2028','\u2029']) {
    const filename = 'variant-' + next++ + '.ts';
    const bytes = Buffer.from(controlText(separator));
    const parsed = native.parse(filename,bytes);
    if (parsed.reason !== 'file-line-separator' || parsed.separators.length !== 1) throw Error('refusal control is invalid');
    save(filename,bytes);
    refusalControls.push({filename,reason:parsed.reason,separators:parsed.separators,shape:[],control:true});
  }
  const controlGrammar = scanGrammar(directory,refusalControls.map(f=>f.filename),args.runtime);
  if (controlGrammar.some(control=>control.refusal)) throw Error('separator control must be grammar-accepted');
  base.push(...refusalControls.map(control=>({...control,grammatical:true})));

  generated.b2 = await formatPool(accepted,(ext,files,pairs)=>supply('b2',ext,files,pairs),
    (ext,text,skip)=>skippedVariant('b2',ext,text,skip));
  const population = accepted.flatMap(f => f.eligible.map(entry => ({ ...f, entry })));
  for (const name of ['b3','b5','b6']) {
    const { pool, rejects, shapeAccept, allocation } = mutation(name,population,(ext,text,skip)=>skippedVariant(name,ext,text,skip));
    generated[name] = { rejects, shapeAccept, allocation };
    for (const c of pool) {
      const ext = path.extname(c.files[0][0]).slice(1);
      supply(name,ext,c.files,c.pairs);
    }
  }
  const owner = ownerControl();
  supply('b3','ts',owner.files,owner.pairs);
  const total = {pairs:base.reduce((n,f)=>n+f.shape.length,0),byShape:{},offeredByShape:{},bodyless:0,bodylessByShape:{},bodylessGroupByShape:{}};
  const wholeFileWithholds={};
  for(const f of base)for(const e of f.shape){
    bump(total.byShape,e.shape);
    if(e.bodyless)total.bodyless++;
    if(f.reason||f.skip||f.control)continue;
    if(fs.statSync(path.join(directory,f.filename)).size>=500000)continue;
    bump(total.offeredByShape,e.shape);
    if(e.bodyless)bump(total.bodylessByShape,e.shape);
    if(e.bodyless&&['function','method'].includes(e.shape))bump(total.bodylessGroupByShape,e.shape);
  }
  const skippedVariants={};
  for(const {skip,counts} of variantSkips.values()) {
    const stat=skippedVariants[skip] ||= {files:0,attempts:{}};
    stat.files++;
    for(const [bar,n] of Object.entries(counts)) bump(stat.attempts,bar,n);
  }
  for(const f of base) {
    if(f.reason && !f.control) bump(wholeFileWithholds,f.reason);
    if(f.skip && !f.control) bump(wholeFileWithholds,'skip:'+f.skip);
  }
  const nativeBars = Object.fromEntries(Object.entries(bars).map(([name,pairs])=>[name,nativeStats(pairs,directory)]));
  nativeBars.b8 = total;
  const caps=cappedShapes(nativeBars,subjects);
  const instrument = instrumentDigest();
  // Seal key order (plan-reader.cjs FRAME): version, manifest, runtime, instrument, subjects, inputDigests, nativeFacts,
  // bars, base, cappedShapes. Each file's native facts are recomputed from its saved bytes as they are written.
  const facts = name => {
    const bytes = fs.readFileSync(path.join(directory, name));
    if (sha(bytes) !== inputDigests[name]) throw Error('frozen input changed before the seal');
    return nativeFacts(native, record, name, bytes);
  };
  const plan = writePlan(path.join(args.private,'private-plan.json'), {
    version:1, manifest:manifest.sha256, runtime:digest, instrument, subjects:subjects.map(s=>s.pathDigest),
    inputDigests:Object.entries(inputDigests),
    nativeFacts:{ *[Symbol.iterator]() { for (const name of Object.keys(inputDigests)) yield [name, facts(name)]; } },
    bars:Object.fromEntries(spools.map(([bar,spool])=>[bar, put=>copySpool(spool,put)])),
    base, cappedShapes:caps });
  for (const [,s] of spools) { fs.closeSync(s.fd); fs.unlinkSync(s.filename); }
  const receipt = { version:1, manifest:manifest.sha256, plan, runtime:digest,
    instrument, node:pins.node, subjects:subjects.map(s=>s.counts), wholeFileWithholds,
    lx53c:lx53cWithheld(),
    minima, shapes, seeds:{b3:5403,b5:5405,b6:5406}, nativeBars, generated, skippedVariants, cappedShapes:caps };
  writeNew(path.join(args.private,'preflight.json'),JSON.stringify(receipt,null,2)+'\n');
}

function options(argv) {
  const mode = argv.shift();
  const fields = new Set(mode === 'dry' ? ['manifest','runtime','private'] :
    mode === 'run' ? ['manifest','runtime','private','reader','commit','seal'] :
    mode === 'regrade' ? ['runtime','private','prior','reader','commit','repair-shapes'] : []);
  const args = {};
  const optional=new Set(mode==='run'?['carry']:[]);
  while (argv.length) {
    const key = argv.shift();
    const value = argv.shift();
    if (!key.startsWith('--') || !value) throw Error('invalid or repeated argument');
    const name=key.slice(2);
    if(fields.has(name)) fields.delete(name);
    else if(optional.has(name)) optional.delete(name);
    else throw Error('invalid or repeated argument');
    args[name] = ['commit','seal','repair-shapes'].includes(name) ? value : path.resolve(value);
  }
  if (fields.size || !['dry','run','regrade'].includes(mode)) throw Error('use dry, run or regrade with the documented arguments');
  args.runtime = fs.realpathSync(args.runtime);
  if(mode==='regrade') args.repairShapes=args['repair-shapes'].split(',');
  return { mode, args };
}

async function main() {
  const { mode,args } = options(process.argv.slice(2));
  const environment = runtime(args.runtime);
  if (mode === 'dry') await freeze(args,environment);
  else if(mode==='run') require('./grade.cjs').run(args,environment.digest,instrumentDigest());
  else require('./grade.cjs').runRegrade(args,environment.digest,instrumentDigest());
}
if(require.main===module) main().catch(e => { console.error('TypeScript holdout: ' + e.message); process.exitCode = 1; });
module.exports={nativeStats,cappedShapes,validateDryPairBase,writeGeneratedPairs};
