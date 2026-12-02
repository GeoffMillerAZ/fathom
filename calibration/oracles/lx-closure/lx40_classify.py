"""LX-40 residue classification and tallies (preregistered rules, applied unchanged).

Reads compare/NAME.json (written by cmd/fathom-lang TestClosureNativeAgreement) and the frozen
native truth, classifies every library-only item into RC1..RC8 or leaves it UNCLASSIFIED (a miss),
and tallies the per-language measures M1..M5 of the preregistration.
"""
import ast
import json
import re
import sys
from collections import Counter, defaultdict
from pathlib import Path

CONFIG_NAMES = {'go.mod', 'go.sum', 'package.json', 'pyproject.toml', 'setup.py', 'setup.cfg', 'tox.ini'}
CONFIG_EXT = ('.json', '.toml', '.cfg', '.ini', '.yaml', '.yml')
DECL = ('.d.ts', '.d.mts', '.d.cts')
ORDER = ['RC1', 'RC2', 'RC3', 'RC4', 'RC5', 'RC7', 'RC8']


def is_config(p):
    name = p.rsplit('/', 1)[-1]
    return name in CONFIG_NAMES or name.startswith(('tsconfig', 'jsconfig')) or name.endswith(CONFIG_EXT)


def node_path(node):
    return node[2:] if node.startswith(('f:', 'd:')) else node


def proj(lang, node, seed_dir):
    if node.startswith('d:'):
        return 'dir:' + node[2:].rstrip('/') if lang == 'go' and node[2:].rstrip('/') != seed_dir else ''
    if node.startswith('f:'):
        p = node[2:]
        if lang == 'go' and p.endswith('.go'):
            return '' if p.rsplit('/', 1)[0:1] == [seed_dir] or (seed_dir == '.' and '/' not in p) else 'dir:' + (p.rsplit('/', 1)[0] if '/' in p else '.')
        return 'file:' + p
    return ''


# ------------------------------------------------------------ guarded lines

def python_guarded_lines(source):
    """Lines covered by a TYPE_CHECKING, ImportError-guard or version/platform branch."""
    try:
        tree = ast.parse(source)
    except SyntaxError:
        return set()
    lines = set()

    def span(nodes):
        for n in nodes:
            for k in range(n.lineno, (n.end_lineno or n.lineno) + 1):
                lines.add(k)

    def names(e):
        if isinstance(e, ast.Name):
            return {e.id}
        if isinstance(e, ast.Attribute):
            return {e.attr}
        if isinstance(e, ast.Tuple):
            return set().union(*(names(x) for x in e.elts)) if e.elts else set()
        return set()

    def guard_test(t):
        for n in ast.walk(t):
            if isinstance(n, ast.Name) and n.id == 'TYPE_CHECKING':
                return True
            if isinstance(n, ast.Attribute) and n.attr == 'TYPE_CHECKING':
                return True
            if isinstance(n, ast.Attribute) and n.attr in ('version_info', 'platform') and isinstance(n.value, ast.Name) and n.value.id == 'sys':
                return True
        return False

    for n in ast.walk(tree):
        if isinstance(n, ast.If) and guard_test(n.test):
            span(n.body)
            span(n.orelse)
        elif isinstance(n, ast.Try):
            catches = any(h.type is None or names(h.type) & {'ImportError', 'ModuleNotFoundError', 'Exception', 'BaseException'}
                          for h in n.handlers)
            if catches:
                span(n.body)
                for h in n.handlers:
                    span(h.body)
                span(n.orelse)
    return lines


def js_try_lines(source):
    """Lines inside a try block or catch clause, by a lexical scan (strings and comments skipped)."""
    lines = set()
    stack = []  # (is_guard)
    i, line, n = 0, 1, len(source)
    prev_word = ''
    pending_guard = False
    while i < n:
        c = source[i]
        if c == '\n':
            line += 1
            i += 1
            continue
        if source.startswith('//', i):
            j = source.find('\n', i)
            i = n if j < 0 else j
            continue
        if source.startswith('/*', i):
            j = source.find('*/', i + 2)
            j = n if j < 0 else j + 2
            line += source.count('\n', i, j)
            i = j
            continue
        if c in '"\'`':
            q, j = c, i + 1
            while j < n and source[j] != q:
                if source[j] == '\\':
                    j += 1
                if j < n and source[j] == '\n':
                    line += 1
                j += 1
            i = j + 1
            continue
        if c.isalpha() or c in '_$':
            j = i
            while j < n and (source[j].isalnum() or source[j] in '_$'):
                j += 1
            word = source[i:j]
            if word in ('try', 'catch'):
                pending_guard = True
            if stack and any(stack):
                lines.add(line)
            prev_word = word
            i = j
            continue
        if c == '{':
            stack.append(pending_guard)
            pending_guard = False
        elif c == '}':
            if stack:
                stack.pop()
        elif c == '(' and prev_word == 'catch':
            pass
        elif c == ';':
            pending_guard = False
        if stack and any(stack):
            lines.add(line)
        i += 1
    return lines


class Guards:
    def __init__(self, root):
        self.root = Path(root)
        self.cache = {}

    def lines(self, rel):
        if rel not in self.cache:
            try:
                text = (self.root / rel).read_text(errors='replace')
            except OSError:
                text = ''
            self.cache[rel] = (python_guarded_lines(text) if rel.endswith('.py') else js_try_lines(text), text.split('\n'))
        return self.cache[rel]

    def guarded(self, rel, line):
        return line in self.lines(rel)[0]

    def text(self, rel, line):
        ls = self.lines(rel)[1]
        return ls[line - 1] if 0 < line <= len(ls) else ''


# ------------------------------------------------------------ classification

def arc_rule(lang, arc, item, ctx):
    """The class a single arc explains by rule, or None."""
    kind, line, raw, target = arc['kind'], arc['line'], arc.get('raw', ''), arc['target']
    tpath = node_path(target)
    src = arc['from']
    spath = node_path(src)
    if kind == 'config-ref' and is_config(tpath):
        return 'RC1'
    if kind == 'expansion' or src.startswith('d:'):
        return 'RC2'
    if lang == 'go':
        if spath in ctx['ignored'] or item in ctx['alt'] or item.removeprefix('dir:') in ctx['excluded_dirs']:
            return 'RC3'
    if lang in ('ts', 'js'):
        if (kind == 'config-ref' and line > 0) or tpath.endswith(DECL):
            return 'RC4'
        t = ctx['guards'].text(spath, line)
        if re.search(r'\b(import|export)\s+type\b', t):
            return 'RC4'
    if lang == 'py':
        if tpath.endswith('/__init__.py') or tpath == '__init__.py':
            pkg = tpath.rsplit('/', 1)[0] if '/' in tpath else ''
            if pkg and any(m.startswith('file:' + pkg + '/') for m in ctx['native_with_seed']):
                return 'RC5'
    bare = bool(raw) and not raw.startswith('.') and not raw.startswith('/')
    if 'node_modules/' in tpath or 'site-packages/' in tpath or (bare and arc.get('res') == 'file'):
        return 'RC7'
    if line > 0 and spath and ctx['guards'].guarded(spath, line):
        return 'RC8'
    return None


def classify_file(lang, f, ctx):
    """Returns {item: class or None}. None is unclassified (a miss)."""
    seed_dir = f['path'].rsplit('/', 1)[0] if '/' in f['path'] else '.'
    items = {i['item']: i for i in f['lib_only']}
    cls = {it: 'PENDING' for it in items}
    changed = True
    while changed:
        changed = False
        for it, rec in items.items():
            if cls[it] is None:
                continue
            best = None
            ok = True
            for arc in rec['in']:
                rule = arc_rule(lang, arc, it, ctx)
                if rule is None:
                    src_item = proj(lang, arc['from'], seed_dir)
                    if src_item in items and src_item != it and cls[src_item] is not None:
                        rule = cls[src_item] if cls[src_item] != 'PENDING' else 'PENDING'
                    else:
                        ok = False
                        break
                best = rule if best is None or (rule != 'PENDING' and (best == 'PENDING' or ORDER.index(rule) < ORDER.index(best))) else best
            if not ok or best is None:
                cls[it] = None
                changed = True
            elif best != cls[it] and cls[it] == 'PENDING' and best != 'PENDING':
                cls[it] = best
                changed = True
    for it in cls:
        if cls[it] == 'PENDING':
            cls[it] = None  # explained only by itself or by nothing: unclassified, a miss (K28)
    return cls


def rc5_ancestor(init_path, f):
    """RC5 as preregistered: the package directory of the initializer is a proper ancestor package
    of the seed or of a native closure member."""
    pkg = init_path.rsplit('/', 1)[0] if '/' in init_path else ''
    members = [f['path']] + [i.split(':', 1)[1] for i in f.get('native_members', [])]
    return any(m != init_path and (not pkg or m.startswith(pkg + '/')) for m in members)


def classify_native_only(lang, items, f):
    """Native-only items for M4: RC5 parent init, RC4 declaration, RC7 node_modules, RC2 directory, else None."""
    out = {}
    for it in items:
        p = it.split(':', 1)[1]
        if lang == 'py' and p.endswith('__init__.py') and rc5_ancestor(p, f):
            out[it] = 'RC5'
        elif p.endswith(DECL):
            out[it] = 'RC4'
        elif 'node_modules/' in p:
            out[it] = 'RC7'
        elif it.startswith('dir:'):
            out[it] = 'RC2'
        else:
            out[it] = None
    return out


def tally(subject_compare, truth, root, supplementary=False):
    lang = subject_compare['lang']
    guards = Guards(root)
    res = {'files': 0, 'file_complete': 0, 'closure_complete': 0, 'rc6': 0, 'm3_files': 0, 'm3_subset_exact': 0,
           'm3_subset_with_residue': 0, 'm3_miss_files': 0, 'm3_residue': Counter(), 'm3_unclassified': 0,
           'm4_files': 0, 'm4_equal': 0, 'm4_residue_files': 0, 'm4_miss_files': 0, 'm4_native_only': Counter(),
           'm4_residue': Counter(), 'm4_unclassified': 0, 'misses': []}
    stop_any, stop_alone = Counter(), Counter()
    for f in subject_compare['files']:
        res['files'] += 1
        res['file_complete'] += bool(f['file_complete'])
        res['closure_complete'] += bool(f['closure_complete'])
        codes = set()
        for s in f['stoppers']:
            codes.update(s['codes'])
        for c in codes:
            stop_any[c] += 1
        if len(codes) == 1:
            stop_alone[next(iter(codes))] += 1
        if not f['has_truth']:
            res['rc6'] += 1
            continue
        want_m3 = f['file_complete'] or supplementary
        want_m4 = f['closure_complete']
        if not (want_m3 or want_m4):
            continue
        ctx = {'ignored': set(truth.get('ignored_files', [])), 'excluded_dirs': set(truth.get('excluded_dirs', [])),
               'alt': set(f.get('native_alt') or []), 'guards': guards,
               'native_with_seed': {'file:' + f['path']} | set(truth['files'][f['path']]['items'])}
        cls = classify_file(lang, f, ctx)
        miss = [it for it, c in cls.items() if c is None]
        counts = Counter(c for c in cls.values() if c)
        if want_m3:
            res['m3_files'] += 1
            res['m3_residue'].update(counts)
            res['m3_unclassified'] += len(miss)
            if miss:
                res['m3_miss_files'] += 1
                if len(res['misses']) < 40:
                    res['misses'].append([f['path'], miss[:3]])
            elif cls:
                res['m3_subset_with_residue'] += 1
            else:
                res['m3_subset_exact'] += 1
        if want_m4:
            res['m4_files'] += 1
            nat = classify_native_only(lang, f['native_only'], dict(f, native_members=sorted(ctx['native_with_seed'])))
            res['m4_native_only'].update(c for c in nat.values() if c)
            bad = len(miss) + sum(1 for c in nat.values() if c is None)
            res['m4_unclassified'] += bad
            res['m4_residue'].update(counts)
            if bad:
                res['m4_miss_files'] += 1
            elif cls or nat:
                res['m4_residue_files'] += 1
            else:
                res['m4_equal'] += 1
    res['stop_any'], res['stop_alone'] = stop_any, stop_alone
    return res


def merge(a, b):
    for k, v in b.items():
        if isinstance(v, Counter):
            a.setdefault(k, Counter()).update(v)
        elif isinstance(v, list):
            a.setdefault(k, []).extend(v)
        else:
            a[k] = a.get(k, 0) + v
    return a


def main(work, supplementary=False):
    work = Path(work)
    by_lang = defaultdict(dict)
    per_subject = {}
    for m in json.loads((work / 'manifest.json').read_text()):
        cmp_ = json.loads((work / 'compare' / (m['name'] + '.json')).read_text())
        truth = json.loads(Path(m['truth']).read_text())
        r = tally(cmp_, truth, m['root'], supplementary)
        per_subject[m['name']] = r
        merge(by_lang[m['lang']], r)
    return per_subject, by_lang


def py_parent_init_sensitivity(work):
    """Post-hoc, not part of the verdict: Python M4 native-only items left unclassified by the
    preregistered RC5 text, and how many are inside the native closure of an ancestor package
    initializer (the broader reading of RC5)."""
    work = Path(work)
    out = {'files': 0, 'items': 0, 'covered_by_parent_init_closure': 0}
    for m in json.loads((work / 'manifest.json').read_text()):
        if m['lang'] != 'py':
            continue
        cmp_ = json.loads((work / 'compare' / (m['name'] + '.json')).read_text())
        truth = json.loads(Path(m['truth']).read_text())
        for f in cmp_['files']:
            if not (f['closure_complete'] and f['has_truth']):
                continue
            bad = [k for k, v in classify_native_only('py', f['native_only'], dict(f, native_members=['file:' + f['path']] + truth['files'][f['path']]['items'])).items() if v is None]
            if not bad:
                continue
            out['files'] += 1
            parts = f['path'].split('/')[:-1]
            anc = set()
            for i in range(1, len(parts) + 1):
                init = '/'.join(parts[:i]) + '/__init__.py'
                if init in truth['files']:
                    anc.add('file:' + init)
                    anc.update(truth['files'][init]['items'])
            out['items'] += len(bad)
            out['covered_by_parent_init_closure'] += sum(1 for k in bad if k in anc)
    return out


if __name__ == '__main__':
    if len(sys.argv) > 2 and sys.argv[2] == 'sensitivity':
        print(json.dumps(py_parent_init_sensitivity(sys.argv[1])))
        sys.exit(0)
    ps, bl = main(sys.argv[1], len(sys.argv) > 2 and sys.argv[2] == 'supplementary')
    def plain(x):
        return {k: (dict(v) if isinstance(v, Counter) else v) for k, v in x.items()}
    print(json.dumps({'by_subject': {k: plain(v) for k, v in ps.items()}, 'by_lang': {k: plain(v) for k, v in bl.items()}}, indent=1, sort_keys=True))
