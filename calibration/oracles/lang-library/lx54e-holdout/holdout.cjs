#!/usr/bin/env node
'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const { readManifest, selection, blob, sha } = require('./selection.cjs');
const pins = require('./runtime.json');
const { predictedSkip } = require('./skip.cjs');
const instrumentFiles = ['holdout.cjs', 'selection.cjs', 'native.cjs', 'pairs.cjs', 'mutations.cjs', 'grade.cjs', 'protocol.cjs', 'skip.cjs'];
const { minima, shapes } = require('./protocol.cjs');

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

function instrumentDigest() {
  return sha(Buffer.concat(instrumentFiles.map(file => fs.readFileSync(path.join(__dirname, file)))));
}

function nativeStats(batch) {
  const empty = { pairs: 0, bodyless: 0, byShape: {}, equalChanged: {}, changed: {}, supplemental: {} };
  for (const p of batch) {
    if (p.role) {
      empty.supplemental[p.role] = (empty.supplemental[p.role] || 0) + 1;
      continue;
    }
    empty.pairs++;
    if (p.a.bodyless && p.b.bodyless) empty.bodyless++;
    empty.byShape[p.a.shape] = (empty.byShape[p.a.shape] || 0) + 1;
    for (const [key,v] of Object.entries(p.expect)) {
      if (v === 'equal' && p.changedSpan) empty.equalChanged[key] = (empty.equalChanged[key] || 0) + 1;
      if (v === 'different') empty.changed[key] = (empty.changed[key] || 0) + 1;
    }
  }
  return empty;
}

async function freeze(args, environment) {
  const { native, digest } = environment;
  const { record, formatPool, bump } = require('./pairs.cjs');
  const { mutation, ownerControl } = require('./mutations.cjs');
  const manifest = readManifest(args.manifest);
  fs.mkdirSync(args.private, {mode:0o700});
  const directory = path.join(args.private,'source');
  fs.mkdirSync(directory,{mode:0o700});
  const base = [], inputDigests = {}, accepted = [], subjects = [];
  const variantSkips = new Map();
  function save(filename, bytes) {
    writeNew(path.join(directory, filename), bytes);
    inputDigests[filename] = sha(bytes);
  }
  for (const [index, pin] of manifest.subjects.entries()) {
    const { files, digest: pathDigest } = selection(pin);
    const counts = { slot:index+1, files:files.length, refusals:{}, eligible:0, eligibleByShape:{}, bodyless:0,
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
      const skip = predictedSkip(bytes);
      if (skip) {
        bump(counts.refusals,'skip:' + skip);
        base.push({filename,skip,shape:[]});
        continue;
      }
      rawRows.push({ item, filename, parsed:native.parse(item.logical,bytes) });
    }
    const grammar = scanGrammar(directory,rawRows.map(row => row.filename),args.runtime);
    for (let i=0;i<rawRows.length;i++) {
      const { item, filename, parsed } = rawRows[i];
      const cst = grammar[i];
      counts.splitKeywordPairs += cst.splits.length;
      if (!parsed.sf || cst.refusal) {
        const reason = parsed.reason || 'grammar-error';
        bump(counts.refusals,reason);
        if (reason === 'native-parse-refusal' && !cst.refusal) counts.nativeRefusedGrammarAccepted++;
        base.push({ filename, shape:[], reason, grammatical:!cst.refusal, separators:parsed.separators || [] });
        continue;
      }
      const entries = native.list(parsed.sf,cst.splits);
      const eligible = entries.filter(e => !e.reason);
      for (const n of entries) {
        if (n.reason) bump(counts.refusals,'declaration:' + n.reason);
      }
      for (const n of eligible) {
        counts.eligible++;
        bump(counts.eligibleByShape,n.shape);
        if (n.bodyless) counts.bodyless++;
      }
      base.push({ filename, shape:eligible.map(n => record(n,parsed.sf,filename)) });
      accepted.push({ file:item.logical, subject:String(index).padStart(4,'0'), ext:item.ext, sf:parsed.sf, eligible });
    }
    subjects.push({ pathDigest, counts });
  }

  const bars = { b2: [], b3: [], b5: [], b6: [] };
  const generated = {};
  let next = 0;
  function skippedVariant(bar,ext,text,skip) {
    const bytes = Buffer.from(text);
    const key = ext + ':' + sha(bytes);
    const counts = variantSkips.get(key)?.counts || {};
    bump(counts,bar);
    if (variantSkips.has(key)) return;
    const filename = 'variant-' + next++ + '.' + ext;
    save(filename,bytes);
    variantSkips.set(key,{skip,counts});
    base.push({filename,skip,shape:[],control:true});
  }
  function supply(bar, ext, files, pairs) {
    const remap = new Map();
    for (const [file,text] of files) {
      const name = 'variant-' + next++ + '.' + ext;
      const bytes = Buffer.from(text);
      if (predictedSkip(bytes)) throw Error('skipped file was offered to a bar');
      remap.set(file,name);
      save(name,bytes);
    }
    for (const input of pairs) {
      input.a.file = remap.get(input.a.file);
      input.b.file = remap.get(input.b.file);
      if (!input.a.file || !input.b.file) throw Error('case references an unfrozen input');
      bars[bar].push(input);
    }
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
  const total = { pairs: base.reduce((n,f)=>n+f.shape.length,0), byShape: {}, bodyless:0 };
  for (const f of base) for (const e of f.shape) {
    bump(total.byShape,e.shape);
    if (e.bodyless) total.bodyless++;
  }
  const skippedVariants = {};
  for (const {skip,counts} of variantSkips.values()) {
    const stat = skippedVariants[skip] ||= {files:0,attempts:{}};
    stat.files++;
    for (const [bar,n] of Object.entries(counts)) bump(stat.attempts,bar,n);
  }
  const nativeBars = Object.fromEntries(Object.entries(bars).map(([name,pairs])=>[name,nativeStats(pairs)]));
  nativeBars.b8 = total;
  const seal = { version:1, manifest:manifest.sha256, runtime:digest, instrument:instrumentDigest(),
    subjects:subjects.map(s=>s.pathDigest), inputDigests, bars, base };
  const bytes = Buffer.from(JSON.stringify(seal) + '\n');
  const receipt = { version:1, manifest:manifest.sha256, plan:sha(bytes), runtime:digest,
    instrument:seal.instrument, node:pins.node, subjects:subjects.map(s=>s.counts),
    minima, shapes, seeds:{b3:5403,b5:5405,b6:5406}, nativeBars, generated, skippedVariants };
  writeNew(path.join(args.private,'private-plan.json'),bytes);
  writeNew(path.join(args.private,'preflight.json'),JSON.stringify(receipt,null,2)+'\n');
}

function options(argv) {
  const mode = argv.shift();
  const fields = new Set(mode === 'dry' ? ['manifest','runtime','private'] :
    mode === 'run' ? ['manifest','runtime','private','reader','commit','seal'] : []);
  const args = {};
  while (argv.length) {
    const key = argv.shift();
    const value = argv.shift();
    if (!key.startsWith('--') || !fields.delete(key.slice(2)) || !value) throw Error('invalid or repeated argument');
    args[key.slice(2)] = ['--commit','--seal'].includes(key) ? value : path.resolve(value);
  }
  if (fields.size || !['dry','run'].includes(mode)) throw Error('use dry or run with the documented arguments');
  args.runtime = fs.realpathSync(args.runtime);
  return { mode, args };
}

async function main() {
  const { mode,args } = options(process.argv.slice(2));
  const environment = runtime(args.runtime);
  if (mode === 'dry') await freeze(args,environment);
  else require('./grade.cjs').run(args,environment.digest,instrumentDigest());
}
main().catch(e => { console.error('TypeScript holdout: ' + e.message); process.exitCode = 1; });
