'use strict';
const fs = require('node:fs');
const path = require('node:path');
const cp = require('node:child_process');
const crypto = require('node:crypto');
const { findRepoRoot } = require('./repo-root.cjs');
const repo = findRepoRoot(__dirname);
if (process.argv[2] === '--print-repo-root') { console.log(repo); process.exit(0); }
const artifactsDir = process.env.LX53B_ARTIFACTS_DIR || path.join(repo, 'workspace/_lane-artifacts/lx54e');
const ts = require(path.join(artifactsDir, 'tools/typescript'));
const { rootNameKinds, siteKey, isCountableReaderSymbol } = require('./root-name-kinds.cjs');
const runtimeDir = process.env.LX53B_RUNTIME_DIR || path.join(repo, 'workspace/tmp/t76');
const outDir = process.env.LX53B_OUT_DIR || runtimeDir;
const manifest = JSON.parse(fs.readFileSync(path.join(runtimeDir, 'pools/manifest.json')));
const specializedKindManifestPath = path.join(runtimeDir, 'r2-specialized-kind-sites.json');
const specializedKindManifestBytes = fs.readFileSync(specializedKindManifestPath);
const specializedKindManifest = JSON.parse(specializedKindManifestBytes);
const specializedKindManifestSHA256 = crypto.createHash('sha256').update(specializedKindManifestBytes).digest('hex');
const fixtureOnly = process.env.LX53B_FIXTURE_ONLY === '1';
if (manifest.specializedKindSitesSHA256 !== specializedKindManifestSHA256) {
  throw new Error('specialized-kind site input digest mismatch');
}
if (specializedKindManifest.sourceP4SHA256 !== '899cb16da639a9a06b5b3de60dfd6ae26e36bad2640a6887598efb9434a4eb51') {
  throw new Error('T83 P4 specialized-kind source mismatch');
}
if (!fixtureOnly && (specializedKindManifestSHA256 !== '930f2c00259ba6e34ccc836491c4a1894dda297ce276eaed275e3c2296c531d7' || specializedKindManifest.sites.length !== 90)) {
  throw new Error('T83 specialized-kind site custody input drift');
}
const specializedKindSites = new Map(specializedKindManifest.sites.map(s => [
  siteKey(s.pool, s.path, s.name), new Set(s.readerSymbols.map(symbol => symbol.kind)),
]));
const reader = path.join(runtimeDir, 'fathom-lang');
const errorScanner = path.join(runtimeDir, 'ts-errors');
const pinnedReaderCommit = '1f873a9ccd2cfe3bafeeb1e463a1dd6f5e8878a8';
const readerTree = '8bb79ae5f4110b3f573c3a2394035f75b3dd66dd';
const sourceRepo = process.env.LX53B_SOURCE_REPO || path.join(runtimeDir, 'source');
const actualReaderCommit = cp.execFileSync('git',['-C',sourceRepo,'rev-parse','HEAD'],{encoding:'utf8'}).trim();
const expectedReaderCommit = process.env.LX53B_FIXTURE_ONLY === '1'
  ? process.env.LX53B_FIXTURE_READER_COMMIT
  : pinnedReaderCommit;
if (process.env.LX53B_FIXTURE_ONLY === '1' && !/^[0-9a-f]{40}$/.test(expectedReaderCommit || '')) {
  throw new Error('fixture mode requires an explicit 40-character reader commit');
}
if(actualReaderCommit!==expectedReaderCommit)throw new Error(`reader source ${actualReaderCommit} != ${expectedReaderCommit}`);
if(require(path.join(artifactsDir,'tools/typescript/package.json')).version!=='6.0.3')throw new Error('native TypeScript oracle pin drift');
const scriptKind = (p) => ({'.tsx':ts.ScriptKind.TSX,'.jsx':ts.ScriptKind.JSX,'.js':ts.ScriptKind.JS,'.mjs':ts.ScriptKind.JS,'.cjs':ts.ScriptKind.JS,'.mts':ts.ScriptKind.TS,'.cts':ts.ScriptKind.TS,'.ts':ts.ScriptKind.TS})[path.extname(p).toLowerCase()] || ts.ScriptKind.TS;
const nameText = (n, sf) => n && (ts.isIdentifier(n)||ts.isPrivateIdentifier(n)||ts.isStringLiteral(n)||ts.isNumericLiteral(n)) ? n.text : '';
function bindings(n, sf, out) {
  if (ts.isIdentifier(n)) { out.push({name:n.text, kind:'variable', start:n.getStart(sf), end:n.getEnd(), line:sf.getLineAndCharacterOfPosition(n.getStart(sf)).line+1}); return; }
  if (ts.isObjectBindingPattern(n)||ts.isArrayBindingPattern(n)) for (const e of n.elements) if (e.name) bindings(e.name,sf,out);
}
function utf8ByteOffset(text, utf16Offset) { return Buffer.byteLength(text.slice(0, utf16Offset), 'utf8'); }
const offsetControl = 'éconst x = 1;';
if (utf8ByteOffset(offsetControl, 1) !== 2) throw new Error('UTF-16 to UTF-8 byte-offset control failed');
function nativeInfo(file) {
  const source = fs.readFileSync(file);
  const text = source.toString('utf8');
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, scriptKind(file));
  const top=[];
  const push=(node,kind,n=node.name)=>{const name=nameText(n,sf);if(name)top.push({name,kind,start:n.getStart(sf),end:n.getEnd(),line:sf.getLineAndCharacterOfPosition(n.getStart(sf)).line+1});};
  const statements=[];
  for(const st of sf.statements){
    if(ts.isModuleDeclaration(st)&&ts.isStringLiteral(st.name)&&st.body&&ts.isModuleBlock(st.body))statements.push(...st.body.statements);
    else statements.push(st);
  }
  for(const st of statements){
    if(ts.isVariableStatement(st)){for(const d of st.declarationList.declarations)bindings(d.name,sf,top);}
    else if(ts.isFunctionDeclaration(st))push(st,'function');
    else if(ts.isClassDeclaration(st))push(st,'class');
    else if(ts.isInterfaceDeclaration(st))push(st,'interface');
    else if(ts.isTypeAliasDeclaration(st))push(st,'type');
    else if(ts.isEnumDeclaration(st))push(st,'enum');
    else if(ts.isModuleDeclaration(st)&&!ts.isStringLiteral(st.name))push(st,'module');
  }
  const methods=[];
  const visit=n=>{
    if(ts.isMethodDeclaration(n)||ts.isMethodSignature(n)||ts.isGetAccessor(n)||ts.isSetAccessor(n)||ts.isConstructorDeclaration(n)){
      const nm=ts.isConstructorDeclaration(n)?'constructor':nameText(n.name,sf);
      methods.push({name:nm,line:sf.getLineAndCharacterOfPosition(n.name?.getStart(sf)??n.getStart(sf)).line+1,parent:ts.SyntaxKind[n.parent.kind]});
    }
    ts.forEachChild(n,visit);
  }; visit(sf);
  return {diagnostics:sf.parseDiagnostics.length,top,methods,text,sourceSHA256:crypto.createHash('sha256').update(source).digest('hex')};
}
function rootNames(fileResult, errors, label, rel, nativeNames) {
  const symbols=fileResult?.result?.symbols||[];
  const module=symbols.find(s=>s.kind==='JSModule');
  const cleanKey=k=>k?.replace(/^"|"$/g,'');
  const prefix=cleanKey(module?.key)?.replace(/\.<module>$/,'')+'.';
  const set=new Set(); const invalidMethods=[];
  const allowedOwnerSites=new Map();
  for(const m of errors.ownedMethods||[]){const k=`${m.name}\0${m.line}`;allowedOwnerSites.set(k,(allowedOwnerSites.get(k)||0)+1);}
  for(const s of symbols){
    if(s.kind==='JSModule') continue;
    const basename=s.name.split('.').at(-1);
    const method=s.kind==='JSMethod';
    const ownerName=basename==='new'?'constructor':basename;
    const ownerKey=`${ownerName}\0${s.line}`;
    const validOwner=method&&(allowedOwnerSites.get(ownerKey)||0)>0;
    if(validOwner)allowedOwnerSites.set(ownerKey,allowedOwnerSites.get(ownerKey)-1);
    if(method&&!validOwner)invalidMethods.push(s);
    // Test nodes are observations, not declarations in the file's syntax.
    // They often use namespace-like keys at module depth and must not enter
    // the native declaration-name comparison.
    if(!isCountableReaderSymbol(s.kind,label,rel,basename,nativeNames,specializedKindSites))continue;
    const key=cleanKey(s.key);
    if(!prefix||!key?.startsWith(prefix))continue;
    const keyTail=key.slice(prefix.length);
    if(keyTail.includes('.'))continue;
    if(method){if(!validOwner)set.add(basename);continue;}
    set.add(basename);
  }
  return {set,invalidMethods};
}
function extractBatch(root, files) {
  const all=[];
  for(let i=0;i<files.length;i+=40){
    const batch=files.slice(i,i+40);
    const raw=cp.execFileSync(reader,['extract','-in-process','-root',root,...batch],{encoding:'utf8',maxBuffer:128*1024*1024});
    const doc=JSON.parse(raw);
    if(doc.files.length!==batch.length)throw new Error('reader batch omitted files');
    all.push(...doc.files);
  }
  return all;
}
function summarize(label,dialect,root,files,readerFiles,errorRows){
  const byPath=new Map(readerFiles.map(f=>[f.path,f])); const errByPath=new Map(errorRows.map(r=>[path.relative(root,r.path),r]));
  if(readerFiles.length!==files.length)throw new Error(`${label}: reader result count ${readerFiles.length} != source count ${files.length}`);
  if(errorRows.length!==files.length||errByPath.size!==files.length)throw new Error(`${label}: syntax scan rows ${errorRows.length} != distinct source count ${files.length}`);
  const rows=[];
  for(const rel of files){
    const abs=path.join(root,rel); const native=nativeInfo(abs); const fr=byPath.get(rel); const errors=errByPath.get(rel);
    if(!errors)throw new Error(`${label}: syntax scan missing for ${rel}`);
    if(errors.error)throw new Error(`${label}: syntax scan failed for ${rel}: ${errors.error}`);
    const nativeNames=new Set(native.top.map(x=>x.name));
    const got=rootNames(fr,errors,label,rel,nativeNames); const readerNames=got.set;
    const missing=[...nativeNames].filter(n=>!readerNames.has(n)).sort(); const extra=[...readerNames].filter(n=>!nativeNames.has(n)).sort();
    const complete=!!fr?.result&&!fr.error&&!fr.result.incomplete&&!fr.result.skipped;
    const accepted=native.diagnostics===0;
    const k1=complete&&accepted&&(missing.length>0||extra.length>0);
    const firstMissing=native.top.filter(x=>missing.includes(x.name)).reduce((n,x)=>Math.min(n,utf8ByteOffset(native.text,x.start)),Infinity);
    const issueOutside=(errors.issues||[]).some(e=>!(errors.bodies||[]).some(b=>b.start<=e.start&&e.start<b.end));
    const candA=(errors.issues||[]).length>0;
    const candB=issueOutside;
    const candC=got.invalidMethods.length>0;
    const allNativeRead=accepted&&missing.length===0;
    rows.push({subject:label,dialect,path:rel,sourceSHA256:native.sourceSHA256,readerComplete:complete,readerError:fr?.error||'',nativeAccepted:accepted,nativeDecls:nativeNames.size,readerTopNames:readerNames.size,k1,missing,extra,issueCount:(errors.issues||[]).length,issuesBeforeFirstMissing:Number.isFinite(firstMissing)?(errors.issues||[]).filter(e=>e.start<firstMissing).length:null,issuesAtOrAfterFirstMissing:Number.isFinite(firstMissing)?(errors.issues||[]).filter(e=>e.start>=firstMissing).length:null,issueOutsideFunction:candB,candidates:{a:candA,b:candB,c:candC},readerRootSymbols:(fr?.result?.symbols||[]).filter(s=>rootNameKinds.has(s.kind)).map(s=>({name:s.name.split('.').at(-1),kind:s.kind,key:s.key,line:s.line,node:s.node?{start_byte:s.node.start_byte,end_byte:s.node.end_byte}:null})),readerMethods:(fr?.result?.symbols||[]).filter(s=>s.kind==='JSMethod').map(s=>({name:s.name,line:s.line,key:s.key})),treeOwnedMethods:errors.ownedMethods||[],invalidMethods:got.invalidMethods.map(s=>({name:s.name,line:s.line,key:s.key})),allNativeRead});
  }
  const k1=rows.filter(r=>r.k1); const candidates={};
  for(const key of ['a','b','c']){const hit=rows.filter(r=>r.candidates[key]);candidates[key]={flagged:hit.length,k1Flagged:hit.filter(r=>r.k1).length,falseAlarms:hit.filter(r=>r.allNativeRead).length};}
  return {label,dialect,population:rows.length,k1Files:k1.length,k1BySubject:Object.fromEntries(Object.entries(Object.groupBy(k1,r=>r.subject)).map(([k,v])=>[k,v.length])),k1:k1.map(r=>({path:r.path,missing:r.missing,extra:r.extra,issueCount:r.issueCount,issuesBeforeFirstMissing:r.issuesBeforeFirstMissing,issuesAtOrAfterFirstMissing:r.issuesAtOrAfterFirstMissing,issueOutsideFunction:r.issueOutsideFunction,invalidMethods:r.invalidMethods})),candidates,rows};
}

// The tracked prepare step owns every cohort selection and materializes a
// single portable manifest. Measurement consumes that exact manifest instead
// of reaching into lane-only nested T66 artifacts.
const sets = manifest.pools.map(pool => ({
  label: pool.label,
  dialect: pool.dialect,
  root: pool.root,
  files: pool.files,
  sourceCommit: pool.sourceCommit,
  registeredSelectionDigest: pool.registeredSelectionDigest,
}));

const report=[];
const only=process.env.T76_ONLY||'';
const activeSets=only?sets.filter(s=>s.label.startsWith(only)):sets;
for(const set of activeSets){
 if(!set.files.length){
  const result={label:set.label,dialect:set.dialect,population:0,k1Files:0,k1BySubject:{},k1:[],candidates:{a:{flagged:0,k1Flagged:0,falseAlarms:0},b:{flagged:0,k1Flagged:0,falseAlarms:0},c:{flagged:0,k1Flagged:0,falseAlarms:0}},rows:[]};
  report.push(result); console.log(`${result.label} ${result.dialect}: files=0 K1=0 candidates=${JSON.stringify(result.candidates)}`); continue;
 }
 const extracted=extractBatch(set.root,set.files);
 const input=set.files.map(f=>`${set.dialect}\t${path.join(set.root,f)}`).join('\n')+'\n';
 const raw=cp.execFileSync(errorScanner,[],{input,encoding:'utf8',maxBuffer:64*1024*1024});
 const errors=raw.trimEnd()?raw.trimEnd().split('\n').map(x=>JSON.parse(x)):[];
 const result=summarize(set.label,set.dialect,set.root,set.files,extracted,errors); report.push(result);
 console.log(`${result.label} ${result.dialect}: files=${result.population} K1=${result.k1Files} candidates=${JSON.stringify(result.candidates)}`);
}
const pathDigest=files=>crypto.createHash('sha256').update(files.slice().sort((a,b)=>Buffer.compare(Buffer.from(a),Buffer.from(b))).map(x=>`${x}\0`).join('')).digest('hex');
const selectionManifest={readerCommit:actualReaderCommit,readerTree:actualReaderCommit===pinnedReaderCommit?readerTree:null,nativeTypeScript:'6.0.3',pools:activeSets.map(s=>({label:s.label,dialect:s.dialect,sourceCommit:s.sourceCommit||null,registeredSelectionDigest:s.registeredSelectionDigest||null,selectedFiles:s.files.length,selectedPathDigest:pathDigest(s.files)}))};
fs.writeFileSync(path.join(outDir,'selection-manifest.json'),JSON.stringify(selectionManifest,null,2)+'\n');
let prior=[];
if(only){try{prior=JSON.parse(fs.readFileSync(path.join(outDir,'report.json'),'utf8')).reports.filter(r=>!r.label.startsWith(only));}catch{}}
fs.writeFileSync(path.join(outDir,'report.json'),JSON.stringify({readerCommit:actualReaderCommit,readerTree:actualReaderCommit===pinnedReaderCommit?readerTree:null,typescript:'6.0.3',selectionManifest:'selection-manifest.json',positionControl:{source:'éconst x = 1;',typescriptUtf16Offset:1,treeSitterUtf8ByteOffset:utf8ByteOffset('éconst x = 1;',1),expectedByteOffset:2},reports:[...prior,...report]},null,2)+'\n');
