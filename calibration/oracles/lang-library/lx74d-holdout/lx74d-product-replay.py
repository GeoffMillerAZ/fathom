"""Compare the Markdown path-tier product against the native witness; emits aggregates only."""
import base64, collections, importlib.util, json, subprocess
from pathlib import Path

ROOT=Path.cwd()
COUNT=ROOT/'calibration/oracles/lang-library/lx74d-holdout/lx74d-count.py'
spec=importlib.util.spec_from_file_location('lx74d_count',COUNT)
count=importlib.util.module_from_spec(spec); spec.loader.exec_module(count)
selection=json.loads((ROOT/'workspace/tmp/lx74d-selection-r3.json').read_bytes())
oracle=ROOT/'workspace/tmp/lx74d-runtime/oracle'
node=count.Stream(['node',str(ROOT/'calibration/oracles/lang-library/lx74d-holdout/lx74d-native.cjs'),str(oracle)])
product=subprocess.Popen([str(ROOT/'workspace/tmp/lx74d-path-adapter')],stdin=subprocess.PIPE,stdout=subprocess.PIPE)
baseline=subprocess.Popen([str(ROOT/'workspace/tmp/lx74d-baseline-adapter')],stdin=subprocess.PIPE,stdout=subprocess.PIPE)
def ask(proc,request):
    proc.stdin.write(json.dumps(request,separators=(',',':')).encode()+b'\n'); proc.stdin.flush()
    line=proc.stdout.readline()
    if not line: raise RuntimeError('adapter ended during replay')
    return json.loads(line)
def field_path(entry):
    identity=entry.get('identity',{})
    return (entry.get('kind'),identity.get('name'),tuple(identity.get('heading_path') or ()))
summary=collections.Counter(); first=[]
witness_path=ROOT/'workspace/tmp/lx74d-path-witness-input.jsonl'
witness=witness_path.open('w')
import os
os.chmod(witness_path,0o600)
try:
    for subject in selection['selection']:
        blobs=count.Stream(['git','-C',subject['root'],'cat-file','--batch'])
        try:
            for site in subject['files']:
                path=site['path']; raw=[blobs.blob(site[k]) for k in ('before','after')]
                req={'id':0,'path':path,'paths':[path,path],'source':[base64.b64encode(x).decode() for x in raw]}
                new=ask(product,req); old=ask(baseline,req)
                native_sides=[count.snapshot(node,path,source) for source in raw]
                for source in raw:
                    snap=count.snapshot(node,path,source)
                    if snap['pathUsable'] and snap['sections']:
                        expected=[{'name':section['name'],'line':section['start'],'path':section['outline']} for section in snap['sections']]
                        witness.write(json.dumps({'file':path,'source':base64.b64encode(source).decode(),'expected':expected},separators=(',',':'))+'\n')
                native=count.grade_revision(node,blobs,site)
                rows=native['path_rows']; tier=bool(native['path'])
                expected=collections.Counter()
                for state,name,p,x,y in rows:
                    if state not in ('added','removed','changed'): continue
                    chosen=y[0] if y else x[0]
                    expected[(state,name,tuple(chosen['outline']))]+=1
                got=collections.Counter(field_path(e) for e in new['document']['entries'] if e.get('identity',{}).get('heading_path') is not None)
                summary['revisions']+=1
                summary['path_expected_entries']+=sum(expected.values())
                summary['path_actual_entries']+=sum(got.values())
                if expected!=got:
                    summary['path_entry_mismatch_revisions']+=1
                    if len(first)<10: first.append({'subject':subject['name'],'path':path,'expected':dict(expected),'actual':dict(got)})
                if not tier:
                    if new['document']!=old['document']:
                        summary['no_path_byte_diff_revisions']+=1
                        if len(first)<10: first.append({'subject':subject['name'],'path':path,'issue':'no-path document differs from main'})
                else:
                    old_flat=[e for e in old['document']['entries'] if not e.get('identity',{}).get('heading_path')]
                    new_flat=[e for e in new['document']['entries'] if not e.get('identity',{}).get('heading_path')]
                    if old_flat!=new_flat:
                        summary['flat_entry_regression_revisions']+=1
                        if len(first)<10: first.append({'subject':subject['name'],'path':path,'issue':'entry without heading_path differs'})
                    if native['usable'] and not native['path'].get('unusable-side-members:endpoints'):
                        before_res=collections.defaultdict(lambda:[0,0])
                        actual_res=collections.defaultdict(lambda:[0,0])
                        for destination,doc in ((before_res,old['document']),(actual_res,new['document'])):
                            for residual in doc['residuals']:
                                key=residual['record']+':'+residual['reason']
                                destination[key][0]+=residual['before']; destination[key][1]+=residual['after']
                        groups=[count.groups(side['sections'],count.headkey) for side in native_sides]
                        tier_names={n for n in groups[0].keys()|groups[1].keys() if len(groups[0].get(n,[]))>=2 or len(groups[1].get(n,[]))>=2}
                        tier_counts=[sum(len(rows.get(n,[])) for n in tier_names) for rows in groups]
                        expected_res=collections.defaultdict(lambda:[0,0])
                        for key,value in before_res.items(): expected_res[key]=value.copy()
                        expected_res['symbol:unknown-occurrence'][0]-=tier_counts[0]
                        expected_res['symbol:unknown-occurrence'][1]-=tier_counts[1]
                        path_metrics=native['path']
                        if path_metrics.get('unknown-identity-tiling:endpoints'):
                            expected_res['symbol:unknown-identity'][0]+=tier_counts[0]
                            expected_res['symbol:unknown-identity'][1]+=tier_counts[1]
                        else:
                            for state,name,p,x,y in rows:
                                if len(x)>1 or len(y)>1:
                                    expected_res['symbol:unknown-occurrence'][0]+=len(x)
                                    expected_res['symbol:unknown-occurrence'][1]+=len(y)
                                elif state.startswith('unknown-identity'):
                                    expected_res['symbol:unknown-identity'][0]+=len(x)
                                    expected_res['symbol:unknown-identity'][1]+=len(y)
                        expected_res={k:v for k,v in expected_res.items() if any(v)}
                        actual_res={k:v for k,v in actual_res.items() if any(v)}
                        if actual_res!=expected_res:
                            summary['path_residual_mismatch_revisions']+=1
                            if len(first)<10: first.append({'subject':subject['name'],'path':path,'issue':'path residual counts differ','expected':dict(expected_res),'actual':dict(actual_res)})
        finally:
            blobs.close()
finally:
    witness.close()
    for proc in (product,baseline):
        proc.stdin.close(); proc.wait()
    node.close()
out={'summary':dict(sorted(summary.items())),'first_mismatches':first}
dest=ROOT/'workspace/tmp/lx74d-product-replay-r1.json'
dest.write_text(json.dumps(out,sort_keys=True,indent=2)+'\n')
print(json.dumps(out['summary'],sort_keys=True))
if summary['path_entry_mismatch_revisions'] or summary['no_path_byte_diff_revisions'] or summary['flat_entry_regression_revisions'] or summary['path_residual_mismatch_revisions']:
    raise SystemExit(1)
