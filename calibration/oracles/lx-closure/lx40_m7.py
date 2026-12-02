"""LX-40 M7 (F33-R7 item 1): how useful an incomplete answer is. No bar.

Usage: python3.13 -I -B -S lx40_m7.py OUT.json NAME=WORK [NAME=WORK ...] [--all]
  WORK  directory with manifest.json and compare/NAME.json (and the frozen truth the manifest names)
Per population and language (and subject with --all), over closures with native truth:
recall = |library and native| / |native|, precision = |library and native| / |library|, pooled
(sum of intersections over sum of sizes) and median per closure, raw first. The adjusted columns
count lx40_classify residue classes as agreement (post-hoc, preregistered only for py RC5 and js
RC4; the Go adjusted recall is not meaningful). Closures with an empty side are excluded from that
side's median and counted (empty_native, empty_lib). Complete and incomplete are split by the
closure_complete flag.
"""
import json, sys, statistics as st
from pathlib import Path
from collections import Counter, defaultdict
sys.path.insert(0, str(Path(__file__).resolve().parent))
import lx40_classify as C
POPS = {a.split('=', 1)[0]: Path(a.split('=', 1)[1]) for a in sys.argv[2:] if '=' in a}
def med(x): return round(st.median(x), 4) if x else None
def agg(rows):
    # rows: (n,l,i,ia_n,ia_l)
    r = {'closures': len(rows), 'native': sum(x[0] for x in rows), 'library': sum(x[1] for x in rows), 'inter': sum(x[2] for x in rows)}
    rn = [x for x in rows if x[0] > 0]; pl = [x for x in rows if x[1] > 0]
    r['empty_native'] = len(rows) - len(rn); r['empty_lib'] = len(rows) - len(pl)
    sn = sum(x[0] for x in rn); sl = sum(x[1] for x in pl)
    f = lambda a, b: round(a/b, 4) if b else None
    r['rec_pool'] = f(sum(x[2] for x in rn), sn); r['rec_med'] = med([x[2]/x[0] for x in rn])
    r['prec_pool'] = f(sum(x[2] for x in pl), sl); r['prec_med'] = med([x[2]/x[1] for x in pl])
    r['recA_pool'] = f(sum(x[3] for x in rn), sn); r['recA_med'] = med([x[3]/x[0] for x in rn])
    r['precA_pool'] = f(sum(x[4] for x in pl), sl); r['precA_med'] = med([x[4]/x[1] for x in pl])
    return r
out = {}
for pop, work in POPS.items():
    rows = defaultdict(list); kinds = Counter()
    for m in json.loads((work/'manifest.json').read_text()):
        cmp_ = json.loads((work/'compare'/(m['name']+'.json')).read_text())
        truth = json.loads(Path(m['truth']).read_text()); guards = C.Guards(m['root']); lang = m['lang']
        for f in cmp_['files']:
            if not f['has_truth']: continue
            n, l = f['native_items'], f['lib_items']
            i = n - len(f['native_only'])
            tf = truth['files'].get(f['path'])
            nm = ['file:'+f['path']] + (tf['items'] if isinstance(tf, dict) else [])
            ctx = {'ignored': set(truth.get('ignored_files', [])), 'excluded_dirs': set(truth.get('excluded_dirs', [])),
                   'alt': set(f.get('native_alt') or []), 'guards': guards, 'native_with_seed': set(nm)}
            cls = C.classify_file(lang, f, ctx)
            for it in f['lib_only']:
                for a in it['in']: kinds[a['kind']] += 1
            nat = C.classify_native_only(lang, f['native_only'], dict(f, native_members=nm))
            ia_n = i + sum(1 for c in nat.values() if c)
            ia_l = i + sum(1 for c in cls.values() if c)
            comp = 'complete' if f['closure_complete'] else 'incomplete'
            row = (n, l, i, ia_n, ia_l)
            for k in [(lang, m['name'], comp), (lang, m['name'], 'all'), (lang, 'ALL', comp), (lang, 'ALL', 'all')]:
                rows[k].append(row)
    out[pop] = {'/'.join(k): agg(v) for k, v in sorted(rows.items())}
    out[pop]['_arc_kinds_in_lib_only'] = dict(kinds)
Path(sys.argv[1]).write_text(json.dumps(out, indent=1))
for pop, d in out.items():
    print('##', pop, d['_arc_kinds_in_lib_only'])
    for k, r in d.items():
        if k.startswith('_'): continue
        if k.split('/')[1] == 'ALL' or '--all' in sys.argv:
            print(k, *[f'{a}={r[a]}' for a in ['closures','native','library','inter','rec_pool','rec_med','prec_pool','prec_med','recA_pool','recA_med','precA_pool','precA_med','empty_native','empty_lib']])
