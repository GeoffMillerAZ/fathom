"""LX-40d (F33-R2): tree-complete share and exact native equality on that population.

Usage: python3.13 -I -B -S lx40d_tree.py NAME=WORK [NAME=WORK ...]
  WORK  directory with manifest.json and compare/NAME.json written by cmd/fathom-lang
        TestClosureNativeAgreement (FATHOM_LX40_NATIVE=WORK), and the frozen truth the manifest names.

Per population, language and subject: selected files, closure-complete files (complete), tree-complete
files (tree_complete, the library's own flag), and the tree-only gain (tree-complete, not complete) with
the codes of its stoppers. On the tree-complete files with native truth the bar is exact equality of the
library closure and the pinned native closure, both projected to tree items by the LX-40 instrument (files;
Go: in-module package directories and embed files), with no residue class: an item on one side only is an
inequality. Files without native truth (the instrument's RC6 gaps) are counted and not graded.
Diagnostic, no bar: for Python, how many native-only items of an unequal closure are an ancestor package
initializer of the seed or in such an initializer's native closure (the LX-56 effect, lx40_classify sensitivity),
and how many library-only items are an ancestor package initializer of the seed reached only by implied arcs
(line 0, no operand: LX-56) of a seed the native instrument runs with no package context (no pinned root from
which every parent directory of the seed holds an __init__.py, lx40_closure_native), class "init-no-native-package".
Consistency checks (a failure exits 1): a complete closure is tree-complete, and tree_complete is true
exactly when every stopper the harness recorded is classed cannot.
"""
import json
import sys
from collections import Counter
from pathlib import Path

LANGS = {'py': 'Python', 'ts': 'TypeScript', 'js': 'JavaScript', 'go': 'Go'}
PY_PINS = Path(__file__).resolve().parents[1] / 'deps-python' / 'pins.json'


def ancestor_inits(path):
    """The __init__.py of every directory above path, as tree paths."""
    parts = path.split('/')[:-1]
    return {'/'.join(parts[:i]) + '/__init__.py' for i in range(1, len(parts) + 1)}


def native_package_context(root, roots, path):
    """True when lx40_closure_native runs path as a package member: some pinned root holds it and every
    parent directory between that root and path holds an __init__.py."""
    for r in roots:
        base = Path(root) / r
        full = Path(root) / path
        if not full.resolve().is_relative_to(base.resolve()):
            continue
        parents = full.resolve().relative_to(base.resolve()).parts[:-1]
        if all(p.isidentifier() for p in parents) and all(
                base.resolve().joinpath(*parents[:i], '__init__.py').is_file() for i in range(1, len(parents) + 1)):
            return True
    return False


def lib_only_class(rec, path, root, roots):
    """init-no-native-package when the item is an ancestor initializer of the seed reached only by implied arcs
    of a seed run with no native package context, else None (unclassified)."""
    item = rec['item']
    implied = rec['in'] and all(a['kind'] == 'import' and a['line'] == 0 and not a.get('raw') for a in rec['in'])
    if (item.startswith('file:') and item[5:] in ancestor_inits(path) and implied
            and not native_package_context(root, roots, path)):
        return 'init-no-native-package'
    return None


def tally(work):
    """Return {lang: {subject: row}} for one work directory."""
    out = {}
    bad = []
    py_roots = {s['name']: s['roots'] for s in json.loads(PY_PINS.read_text())['subjects']}
    for m in json.loads((work / 'manifest.json').read_text()):
        doc = json.loads((work / 'compare' / (m['name'] + '.json')).read_text())
        truth = json.loads(Path(m['truth']).read_text()) if m['lang'] == 'py' else None
        row = {'deps_kinds': doc['deps_kinds'], 'selected': 0, 'complete': 0, 'tree_complete': 0, 'tree_only': 0,
               'tree_only_codes': Counter(), 'graded': 0, 'equal': 0, 'unequal': [], 'no_truth': 0,
               'native_only_items': 0, 'lib_only_items': 0, 'native_only_parent_init': 0,
               'lib_only_classes': Counter()}
        for f in doc['files']:
            row['selected'] += 1
            classes = {s['class'] for s in f['stoppers']}
            if f['tree_complete'] != (classes <= {'cannot'}):
                bad.append((m['name'], f['path'], 'tree_complete disagrees with stopper classes'))
            if f['closure_complete'] and not f['tree_complete']:
                bad.append((m['name'], f['path'], 'complete but not tree_complete'))
            row['complete'] += f['closure_complete']
            if not f['tree_complete']:
                continue
            row['tree_complete'] += 1
            if not f['closure_complete']:
                row['tree_only'] += 1
                for s in f['stoppers']:
                    row['tree_only_codes'].update(s['codes'])
            if not f['has_truth']:
                row['no_truth'] += 1
                continue
            row['graded'] += 1
            lib_only = [x['item'] for x in f['lib_only']]
            row['lib_only_items'] += len(lib_only)
            lib_classes = {}
            if m['lang'] == 'py':
                lib_classes = {x['item']: lib_only_class(x, f['path'], m['root'], py_roots[m['name']])
                               for x in f['lib_only']}
            row['lib_only_classes'].update(str(c) for c in lib_classes.values())
            row['native_only_items'] += len(f['native_only'])
            if truth is not None and f['native_only']:
                parts = f['path'].split('/')[:-1]
                anc = set()
                for i in range(1, len(parts) + 1):
                    init = '/'.join(parts[:i]) + '/__init__.py'
                    if init in truth['files']:
                        anc.add('file:' + init)
                        anc.update(truth['files'][init]['items'])
                row['native_only_parent_init'] += sum(1 for x in f['native_only'] if x in anc)
            if lib_only or f['native_only']:
                row['unequal'].append({'path': f['path'], 'complete': f['closure_complete'],
                                       'lib_only': lib_only, 'lib_only_classes': lib_classes,
                                       'native_only': f['native_only']})
            else:
                row['equal'] += 1
        row['tree_only_codes'] = dict(sorted(row['tree_only_codes'].items()))
        row['lib_only_classes'] = dict(sorted(row['lib_only_classes'].items()))
        out.setdefault(LANGS[m['lang']], {})[m['name']] = row
    return out, bad


def main(argv):
    pops = [a.split('=', 1) for a in argv if '=' in a]
    if not pops:
        print(__doc__, file=sys.stderr)
        return 2
    result, failures = {}, []
    for name, work in pops:
        by_lang, bad = tally(Path(work))
        failures += [[name, *b] for b in bad]
        for lang, subjects in by_lang.items():
            total = {k: sum(r[k] for r in subjects.values())
                     for k in ('selected', 'complete', 'tree_complete', 'tree_only', 'graded', 'equal', 'no_truth',
                               'native_only_items', 'lib_only_items', 'native_only_parent_init')}
            total['unequal'] = sum(len(r['unequal']) for r in subjects.values())
            total['lib_only_classes'] = dict(sorted(sum((Counter(r['lib_only_classes']) for r in subjects.values()),
                                                        Counter()).items()))
            total['bar'] = 'PASS' if total['unequal'] == 0 and total['graded'] > 0 else (
                'MISS' if total['unequal'] else 'EMPTY')
            subjects['all'] = total
        result[name] = by_lang
    json.dump({'populations': result, 'consistency_failures': failures}, sys.stdout, indent=1, sort_keys=True)
    sys.stdout.write('\n')
    return 1 if failures else 0


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
