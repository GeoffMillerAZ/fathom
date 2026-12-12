const fs=require('fs'),path=require('path');
const S=process.env.S;
const {native,ts,prettier}=require(S+'/tools/lx54j.cjs');
const groups=[['pool-react-bootstrap.json','react-bootstrap'],['pool-headlessui.json','headlessui'],['manifests/redash-jsx.json','redash'],['manifests/redash-tsx.json','redash'],['manifests/grommet-js+jsx.json','grommet'],['manifests/grommet-tsx.json','grommet'],['manifests/excalidraw-tsx.json','excalidraw']];
function find(sf){const out=[];(function w(n){if((n.kind===ts.SyntaxKind.JsxElement||n.kind===ts.SyntaxKind.JsxFragment)&&n.children.length===1&&n.children[0].kind===ts.SyntaxKind.JsxText&&/^\s+$/.test(n.children[0].text)){out.push(n.children[0].pos)}ts.forEachChild(n,w)})(sf);return out;}
(async()=>{for(const [m,s] of groups){let o=0,f=0,files=0;for(const r of JSON.parse(fs.readFileSync(path.join(S,m)))){const raw=fs.readFileSync(path.join(S,'subjects',s,r.path));const p=native.parse(r.path,raw);if(!p.sf)continue;const a=find(p.sf).length;let b=0;
if(a||1){try{const out=await prettier.format(p.sf.text,{parser:native.javascript(r.path)?'babel':'typescript',filepath:r.path});const q=native.parse(r.path,out);if(q.sf)b=find(q.sf).length;}catch{}}
o+=a;f+=b;if(a||b)files++;}
console.log(m,'orig',o,'formatted',f,'files',files);}})();
