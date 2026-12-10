'use strict';
const fs=require('node:fs'),path=require('node:path'),cp=require('node:child_process'),crypto=require('node:crypto');
const repoRoot=path.resolve(process.env.FATHOM_REPO_ROOT||process.cwd());
const artifactsRoot=path.resolve(process.env.T66_ARTIFACTS_ROOT||path.join(repoRoot,'workspace/_lane-artifacts'));
const spentRoot=path.resolve(process.env.T66_SPENT_ROOT||path.join(repoRoot,'workspace/_lane-artifacts/t66-checkout/workspace/_lane-artifacts/t66/spent'));
const native=require(path.join(repoRoot,'calibration/oracles/lang-library/lx54e-holdout/native.cjs'));
const bin0=path.resolve(process.env.T66_BIN_BEFORE||path.join(artifactsRoot,'t66/bin/fathom-lang-before'));
const bin1=path.resolve(process.env.T66_BIN_AFTER||path.join(artifactsRoot,'t66/bin/fathom-lang-after'));
const output=path.resolve(process.env.T66_CAUSE_OUTPUT||path.join(repoRoot,'calibration/oracles/lang-library/lx54e-development/t66-cause-regrade.json'));
const roots=[
 ['fp-ts',path.join(artifactsRoot,'lx54e/subjects/fp-ts/src'),path.join(artifactsRoot,'lx54e/subjects/fp-ts/paths.json')],
 ['rxjs',path.join(artifactsRoot,'lx54e/subjects/rxjs/src'),path.join(artifactsRoot,'lx54e/subjects/rxjs/paths.json')],
 ['react-bootstrap',path.join(artifactsRoot,'lx54e/subjects/react-bootstrap/src'),path.join(artifactsRoot,'lx54e/subjects/react-bootstrap/paths.json')],
 ['headlessui',path.join(artifactsRoot,'lx54e/subjects/headlessui/src'),path.join(artifactsRoot,'lx54e/subjects/headlessui/paths.json')],
 ['kysely',path.join(spentRoot,'ts-kysely')],
 ['date-fns',path.join(spentRoot,'ts-date-fns')],
 ['mikro-orm',path.join(spentRoot,'ts-mikro-orm')],
 ['vscode-ls',path.join(spentRoot,'ts-vscode-ls')],
];
const dialect='typescript', ext=/\.(?:ts|mts|cts)$/;
const bump=(o,k,n=1)=>o[k]=(o[k]||0)+n;
const sha=x=>crypto.createHash('sha256').update(x).digest('hex');
function files(root,manifest){const raw=manifest?JSON.parse(fs.readFileSync(manifest,'utf8')):cp.execFileSync('git',['-C',root,'ls-files','-z'],{encoding:'buffer'}).toString('utf8').split('\0').filter(Boolean);return raw.filter(p=>ext.test(p)&&!p.split('/').some(x=>x==='node_modules')&&!/\.d\.(?:ts|mts|cts)$/.test(p)).sort();}
function sourceDigest(root,paths){const h=crypto.createHash('sha256');for(const p of paths){const b=fs.readFileSync(path.join(root,p));h.update(p);h.update('\0');h.update(String(b.length));h.update('\0');h.update(sha(b));h.update('\n');}return h.digest('hex');}
function nativeFor(root,paths){const m=new Map();for(const p of paths){const raw=fs.readFileSync(path.join(root,p));const got=native.parse(p,raw);m.set(p,{got,entries:got.sf?native.list(got.sf):[]});}return m;}
function read(bin,root,paths){const m=new Map();for(let i=0;i<paths.length;i+=30){const batch=paths.slice(i,i+30),r=cp.spawnSync(bin,['extract','-in-process','-root',root,...batch],{encoding:'utf8',maxBuffer:96*1024*1024});if(r.error||![0,1].includes(r.status))throw Error('product extraction batch failed');const doc=JSON.parse(r.stdout);if(doc.files.length!==batch.length)throw Error('product result count mismatch');for(const f of doc.files)m.set(f.path,f);}return m;}
function evaluate(paths,natives,product){const out={eligible:{},missing:{},missingCause:{readerOmission:{},nativeOverAdmission:{},ambiguousJoin:{},unresolved:{}},incompleteFiles:0,incompleteDeclarations:0};for(const p of paths){const f=product.get(p),nf=natives.get(p),entries=nf.entries.filter(e=>!e.reason&&nf.got.sf);if(!f||f.error||f.result?.incomplete||f.result?.skipped||f.result?.dialect!==dialect){out.incompleteFiles++;out.incompleteDeclarations+=entries.length;continue;}const syms=f.result.symbols||[],used=new Set();for(const e of entries){bump(out.eligible,e.shape);const candidates=syms.filter((s,i)=>{if(used.has(i)||!s.line||!e.lines.has(s.line)||!native.kindSets[e.shape]?.includes(s.kind))return false;const parts=s.name.split('.'),base=parts.pop();return e.name===base&&(parts.length===0||e.owner.slice(-parts.length).join('.')===parts.join('.'));});if(candidates.length!==1){bump(out.missing,e.shape);const related=syms.filter(s=>s.name.split('.').at(-1)===e.name);let cause='unresolved';if(candidates.length>1||related.length>1)cause='ambiguousJoin';else if(related.length===0)cause='readerOmission';else{const start=Buffer.byteLength(nf.got.sf.text.slice(0,e.start));if(related[0].node?.start_byte===start&&!native.kindSets[e.shape]?.includes(related[0].kind))cause='nativeOverAdmission';}bump(out.missingCause[cause],e.shape);continue;}used.add(syms.indexOf(candidates[0]));}}
return out;}
const report={version:2,inputs:[],cohorts:[],totals:{before:{eligible:{},missing:{},missingCause:{}},after:{eligible:{},missing:{},missingCause:{}}}};
for(const [name,root,manifest] of roots){const ps=files(root,manifest),ns=nativeFor(root,ps),b=read(bin0,root,ps),a=read(bin1,root,ps),before=evaluate(ps,ns,b),after=evaluate(ps,ns,a);report.inputs.push({cohort:name,files:ps.length,sourceFilesSha256:sourceDigest(root,ps),...(manifest?{pathManifestSha256:sha(fs.readFileSync(manifest))}:{gitHead:cp.execFileSync('git',['-C',root,'rev-parse','HEAD'],{encoding:'utf8'}).trim()})});report.cohorts.push({cohort:name,files:ps.length,before,after});}
for(const side of ['before','after'])for(const key of ['eligible','missing','missingCause'])for(const cohort of report.cohorts)for(const [shape,value] of Object.entries(cohort[side][key])){if(key==='missingCause'){report.totals[side][key][shape]??={};for(const [cause,count] of Object.entries(value))bump(report.totals[side][key][shape],cause,count);}else bump(report.totals[side][key],shape,value);}
fs.writeFileSync(output,JSON.stringify(report,null,2)+'\n',{mode:0o600,flag:'w'});
console.log(JSON.stringify({inputs:report.inputs,cohorts:report.cohorts.map(c=>({cohort:c.cohort,files:c.files,before:c.before,after:c.after})),totals:report.totals}));
