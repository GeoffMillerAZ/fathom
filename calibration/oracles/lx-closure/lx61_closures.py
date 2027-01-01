"""LX-61. Recount LX-40 section 10.4 on the pinned JavaScript development files.

Run python3.13 -I -B -S lx61_closures.py WORK with the LX-40 truth in
WORK/truth and TestClosureNativeAgreement's import,embed run in WORK/compare.
'Alone' is a file-stopper count, never a change to the graph's classification.
"""
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
from lx40_closure_native import selection
from lx40_m5_tallies import closures


def tally(pin, truth, doc):
    name = pin['name']
    paths = truth['selected']
    if (truth['subject'] != name or doc['subject'] != name or truth['commit'] != pin['commit']
            or doc['lang'] != 'js' or sorted(doc['deps_kinds']) != ['embed', 'import']
            or len(paths) != pin['files'] or len(set(paths)) != len(paths)
            or selection(paths) != pin['selectionSHA256'] or truth['selection_sha256'] != pin['selectionSHA256']
            or sorted(f['path'] for f in doc['files']) != sorted(paths)
            or truth['gaps'] or sorted(truth['files']) != sorted(paths)):
        raise ValueError(f'{name}: wrong population or missing native truth')
    counts = dict(selected=len(paths), complete=0, tree_complete=0, tree_equal=0,
                  stopped=0, alone=0, alone_equal=0, alone_tree_complete=0)
    for f, stops in closures(doc):
        path = f['path']
        can_complete = all(s['class'] == 'cannot' for s in f['stoppers'])
        if (f['tree_complete'] != can_complete or (f['closure_complete'] and not can_complete)
                or not f['has_truth'] or f.get('gap')
                or f['native_items'] != len(set(truth['files'][path]['items']))
                or not isinstance(f['lib_only'], list) or not isinstance(f['native_only'], list)):
            raise ValueError(f'{name}/{path}: inconsistent comparison')
        if (f['lib_items'] - len(f['lib_only']) != f['native_items'] - len(f['native_only'])
                or f['lib_items'] < len(f['lib_only'])):
            raise ValueError(f'{name}/{path}: inconsistent item counts')
        equal = not f['lib_only'] and not f['native_only']
        counts['complete'] += f['closure_complete']
        counts['tree_complete'] += f['tree_complete']
        counts['tree_equal'] += f['tree_complete'] and equal
        codes = set().union(*stops.values())
        if 'external-unpinned' in codes:
            counts['stopped'] += 1
            if len(codes) == 1:
                counts['alone'] += 1
                counts['alone_equal'] += equal
                counts['alone_tree_complete'] += f['tree_complete']
    return counts


def main(work):
    pins = json.loads((HERE.parent / 'deps-tsjs' / 'pins.json').read_text())['subjects']
    results = {}
    for pin in pins:
        if pin['dialect'] != 'javascript':
            continue
        name = pin['name']
        truth = json.loads((work / 'truth' / (name + '.json')).read_text())
        doc = json.loads((work / 'compare' / (name + '.json')).read_text())
        results[name] = tally(pin, truth, doc)
    print(json.dumps(results, indent=2, sort_keys=True))


if __name__ == '__main__':
    main(Path(sys.argv[1]))
