#!/usr/bin/env python3
"""Private LX-73g H2 grade. One frozen product read, independent native arms."""
from collections import Counter, defaultdict
import hashlib
import json
import os
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parent
PUBLIC = Path(os.environ['LX73G_A4_NATIVE_PUBLIC'])
sys.path.insert(0, str(PUBLIC))
from preflight import ARMS, bounds, own_header_constraint, source, sibling_evidence, target_name, tracked

def sha(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()

def observed(edges):
    return {(e['kind'],e['raw'],e['resolution'],e['to'],e.get('version',''))
            for e in edges if e['kind'] in ('import','embed')}

def expected(edges):
    projected=set()
    for e in edges:
        kind=e['Kind']
        if kind not in ('import','embed'):
            continue
        raw,way,to=e['Raw'],e['Resolution'],e['To']
        version=''
        if kind=='import' and way=='external':
            target=e['NativeImport']
            if target['standard']:
                way,to='runtime','go:'+target['package']
            else:
                way,to,version='external','go:'+target['module']+'+'+target['package'],target['version']
                if not version or not target['module']:
                    raise ValueError('incomplete native external identity')
        projected.add((kind,raw,way,to,version))
    return projected

def edge_difference(native_edges, product_edges):
    want=expected(native_edges); have=observed(product_edges)
    return want-have,have-want

def b4_change(before, after, marked):
    if before==after:
        return 'same'
    if before=='unverified' and after=='clean' and marked:
        return 'move'
    return 'wrong'

def analyze(config, product):
    manifest=json.loads((ROOT/'manifest.json').read_bytes())
    preflight=json.loads((ROOT/'receipt.json').read_bytes())
    if bounds(manifest)!=preflight or not preflight['b3_floor_possible'] or not preflight['b4_floor_possible']:
        raise ValueError('frozen native preflight differs')
    if config['native_manifest_sha256']!=sha(ROOT/'manifest.json') or config['native_receipt_sha256']!=sha(ROOT/'receipt.json'):
        raise ValueError('native custody digest differs')
    if config['product_sha256']!=sha(ROOT/'sdk-reader') or config['grader_sha256']!=sha(__file__):
        raise ValueError('product or grader digest differs')
    by_id={s['id']:s for s in manifest['subjects']}
    if set(by_id)!={row['id'] for row in product} or len(product)!=3:
        raise ValueError('product subject population differs')
    totals=Counter()
    subjects=[]
    private=[]
    graded_distinct=set()
    for result in product:
        ident=result['id'];sub=by_id[ident];root=Path(sub['root'])
        names,modules,selection=tracked(root,sub['commit'])
        files=result['files']
        if len(files)!=len(names) or {f['path'] for f in files}!=set(names):
            raise ValueError('product file partition differs')
        by_path={f['path']:f for f in files}
        if len(by_path)!=len(files) or len(result['baseline'])!=len(files) or len(result['product'])!=len(files):
            raise ValueError('product verdict population differs')
        marked={f['path'] for f in files if {'embed','import'} <= set(f.get('complete_kinds') or ())}
        headers={n for n in names if own_header_constraint(source(root,n))}
        by_dir=defaultdict(list)
        for n in names:by_dir[str(Path(n).parent)].append(n)
        candidate=set(); native_truth_any=set(); native_selected_any=set(); native_gaps=Counter()
        b3_pairs=0;missing=wrong=0
        for arm in ARMS:
            artifact=json.loads(Path(sub['captures'][arm]['path']).read_bytes())
            selected=set(artifact['selected']);truth=set(artifact['truth'])
            raw_path=root/'.git/lx73g-native'/arm/'truth.json'
            adapter_receipt=json.loads(Path(sub['captures'][arm]['receipt_path']).read_bytes())
            if sha(raw_path)!=adapter_receipt['inputs']['truth']:
                raise ValueError('native truth bytes differ from frozen adapter input')
            raw=json.loads(raw_path.read_bytes())
            native_by_path={r['Path']:r['Edges'] for r in raw['truth']}
            if set(native_by_path)!=truth:
                raise ValueError('native truth path mismatch')
            native_selected_any|=selected;native_truth_any|=truth
            native_gaps.update(artifact['gaps'].values())
            candidate|={n for n in selected if n not in headers and (target_name(n) or sibling_evidence(n,by_dir[str(Path(n).parent)],selected,headers,modules))}
            for n in marked & truth:
                left,right=edge_difference(native_by_path[n],by_path[n]['edges'])
                b3_pairs+=1;missing+=len(left);wrong+=len(right)
                graded_distinct.add((ident,n))
                if left or right:
                    private.append({'subject':ident,'arm':arm,'path':n,'missing':sorted(left),'wrong':sorted(right)})
        if not marked <= candidate:
            private.append({'subject':ident,'unexpected_marked':sorted(marked-candidate)})
        b4_moves=0;other_moves=Counter()
        for f,before,after in zip(files,result['baseline'],result['product']):
            classification=b4_change(before,after,f['path'] in marked)
            if classification=='same':continue
            if classification=='move':
                b4_moves+=1
            else:
                other_moves[(before,after)]+=1
                private.append({'subject':ident,'wrong_b4_attribution':f['path'],'before':before,'after':after})
        whole=Counter()
        for n in native_truth_any:
            f=by_path[n]
            codes={u.get('code','unknown') for u in f.get('unknowns',[])}
            causes=codes & {'read-limit','parse-error','unmeasured-reader'}
            if not f.get('measured') or f.get('dialect')!='go':
                causes=causes or codes or {'unknown'}
            if causes:
                whole.update(causes)
                if 'unknown' in causes:private.append({'subject':ident,'unnamed_whole_file':n})
        summary={'subject':ident,'tracked_go':len(names),'selected_any':len(native_selected_any),
                 'native_truth_any':len(native_truth_any),'native_gaps':dict(sorted(native_gaps.items())),
                 'product_marked':len(marked),'candidate_upper':len(candidate),'b3_pairs':b3_pairs,
                 'b3_missing':missing,'b3_wrong':wrong,'b4_moves':b4_moves,
                 'b4_other_changes':{str(k):v for k,v in sorted(other_moves.items())},
                 'whole_file_causes':dict(sorted(whole.items())),
                 'read_error':result.get('read_error','')}
        subjects.append(summary)
        totals.update(product_marked=len(marked),b3_pairs=b3_pairs,b3_missing=missing,b3_wrong=wrong,b4_moves=b4_moves)
        totals.update(b4_other_changes=sum(other_moves.values()),unexpected_marked=len(marked-candidate),whole_file_withheld=sum(whole.values()))
    aggregate={'source_revision':config['source_revision'],'native_manifest_sha256':config['native_manifest_sha256'],
               'native_receipt_sha256':config['native_receipt_sha256'],'product_sha256':config['product_sha256'],
               'product_output_sha256':sha(ROOT/'product.ndjson'),'grader_sha256':config['grader_sha256'],
               'subjects':subjects,'pooled':dict(sorted(totals.items())),'b3_distinct':len(graded_distinct),
               'b3_pass':len(graded_distinct)>=100 and totals['b3_missing']==totals['b3_wrong']==0,
               'b4_pass':totals['b4_moves']>=100 and totals['b4_other_changes']==0 and totals['unexpected_marked']==0,
               'unknown_whole_file_cases':sum('unnamed_whole_file' in x for x in private)}
    return aggregate,private

def selftest():
    fixture={'Kind':'import','Raw':'fmt','Resolution':'external','To':'go:fmt','NativeImport':{'package':'fmt','standard':True}}
    product={'kind':'import','raw':'fmt','resolution':'runtime','to':'go:fmt','version':''}
    assert edge_difference([fixture],[product])==(set(),set())
    assert len(edge_difference([fixture],[])[0])==1
    assert len(edge_difference([fixture],[product|{'to':'go:os'}])[1])==1
    assert b4_change('unverified','clean',True)=='move'
    assert b4_change('unverified','clean',False)=='wrong'
    assert b4_change('unverified','violated',True)=='wrong'
    print('native mismatch and wrong B4 attribution controls reject')

if __name__=='__main__':
    if sys.argv[1:]==['--selftest']:
        selftest()
    elif sys.argv[1:]==['--grade']:
        config=json.loads((ROOT/'arm.json').read_bytes())
        product=[json.loads(line) for line in (ROOT/'product.ndjson').read_bytes().splitlines()]
        aggregate,private=analyze(config,product)
        (ROOT/'private-cases.json').write_text(json.dumps(private,sort_keys=True,indent=2)+'\n')
        (ROOT/'aggregate.json').write_text(json.dumps(aggregate,sort_keys=True,indent=2)+'\n')
        print(json.dumps({'b3_distinct':aggregate['b3_distinct'],'b3_pass':aggregate['b3_pass'],
                          'b4_moves':aggregate['pooled']['b4_moves'],'b4_pass':aggregate['b4_pass'],
                          'private_cases':len(private)}))
    else:
        raise SystemExit('use --selftest or --grade')
