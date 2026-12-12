import json, collections
C = ['jsx-text', 'jsx-structure', 'jsx-expression', 'non-jsx', 'mixed', 'unmapped']
def load(p): return [json.loads(l) for l in open(p) if '"verdict"' in l]
def tab(label, rows):
    v = collections.Counter(r['verdict'] for r in rows)
    ch = [r for r in rows if r['verdict'] == 'changed-stream']
    c = collections.Counter(r.get('cls') for r in ch)
    unk = collections.Counter(r.get('cause') for r in rows if r['verdict'] == 'unknown')
    unk.update({'absent': v['absent']} if v['absent'] else {})
    unch = v['equal-changed-span'] + v['equal-unchanged-span']
    mixes = collections.Counter('+'.join(r['regions']) for r in ch if r.get('cls') == 'mixed')
    print(f"| {label} | {len(rows)} | {len(ch)} | " + ' | '.join(str(c[k]) for k in C) + f" | {unch} | {v['unknown'] + v['absent']} | {v['absent']} |")
    return ch, mixes, unk
print('| pool | denom | changed | ' + ' | '.join(C) + ' | unchanged | unknown | unknown: absent |')
print('|' + '---|' * (len(C) + 6))
import sys
D = sys.argv[1] if len(sys.argv) > 1 else 'run'
rb = load(f'{D}/cls-pool-react-bootstrap.jsonl'); hl = load(f'{D}/cls-pool-headlessui.jsonl')
extra = {}
for lab, rows in [('react-bootstrap .tsx', rb), ('headlessui .tsx', hl), ('T50-R11 1,377', rb + hl)] + \
        [(f'{m}', load(f'{D}/cls-{m}.jsonl')) for m in ['redash-jsx', 'redash-tsx', 'grommet-js+jsx', 'grommet-tsx', 'excalidraw-tsx']]:
    extra[lab] = tab(lab, rows)
print()
for lab, (ch, mixes, unk) in extra.items():
    print(lab, 'mixed:', dict(mixes.most_common(6)), 'unknown:', dict(unk))
# repro consistency
for s, rows in [('react-bootstrap', rb), ('headlessui', hl)]:
    rep = [json.loads(l) for l in open(f'run/repro-{s}.jsonl')]
    a = [(r['path'], r['key'], r['start'], r['verdict']) for r in rep]; b = [(r['path'], r['key'], r['start'], r['verdict']) for r in rows]
    print(s, 'verdicts identical to reproduction:', a == b)
# what non-jsx changes are: top changed token pairs not computed here; shape split for 1,377
sh = collections.Counter((r['shape'], r.get('cls')) for r in rb + hl if r['verdict'] == 'changed-stream')
print('1377 by shape:', sorted(sh.items()))
