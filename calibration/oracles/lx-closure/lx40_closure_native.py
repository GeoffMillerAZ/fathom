"""LX-40 native closure truth (bar 3). New instrument; no preregistered oracle is edited.

Writes frozen truth JSON per subject: {"selected": [...], "files": {path: {"items": [...]}}, "gaps": {path: why}}.
Items: "file:<path>" for Python, TypeScript, JavaScript; "dir:<dir>" and "file:<embed>" for Go.
The Python closure is transitive modulefinder (stock, with a namespace-package find_module fallback, a stdlib block,
parent-initializer scanning and a native-gap check for unresolved tracked relative imports). Go is
`go list -deps -test -json` per file's package. CPython, modulefinder and the Go toolchain are checked against the pins.
TypeScript and JavaScript call lx40_closure_ts.cjs. Run Python as: python3.13 -I -B -S.
"""
import ast
import hashlib
import json
import modulefinder
from importlib.machinery import PathFinder
import os
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
DEP = HERE.parent / 'dep-coverage'
ORACLES = HERE.parent


def enc(v):
    return json.dumps(v, sort_keys=True, separators=(',', ':'))


def git(root, *a):
    return subprocess.check_output(['git', '-C', str(root), *a])


def tracked_files(root):
    out = []
    for row in git(root, 'ls-tree', '-rz', 'HEAD').split(b'\0'):
        if not row:
            continue
        meta, name = row.split(b'\t', 1)
        mode = meta.split()[0]
        if mode in (b'100644', b'100755'):
            out.append(os.fsdecode(name))
    return sorted(out)


def selection(files):
    return hashlib.sha256(b''.join(n.encode() + b'\0' for n in sorted(files))).hexdigest()


def check_python_pin():
    p = json.loads((ORACLES / 'deps-python' / 'pins.json').read_text())
    version = '.'.join(map(str, sys.version_info[:3]))
    digest = hashlib.sha256(Path(modulefinder.__file__).read_bytes()).hexdigest()
    if (sys.implementation.name, version, digest, sys.version_info.releaselevel) != (
            p['implementation'], p['version'], p['modulefinder_sha256'], 'final'):
        raise SystemExit('CPython or modulefinder identity differs from deps-python/pins.json')
    if not (sys.flags.isolated and sys.flags.dont_write_bytecode and sys.flags.no_site):
        raise SystemExit('invoke the pinned Python with -I -B -S')


def check_go_pin():
    p = json.loads((DEP / 'cov_go_pins.json').read_text())
    go = Path(subprocess.check_output(['which', 'go']).decode().strip())
    if hashlib.sha256(go.read_bytes()).hexdigest() != p['go_sha256']:
        raise SystemExit('go executable digest differs from cov_go_pins.json')
    if subprocess.check_output(['go', 'version']).decode().split()[2] != p['go_version']:
        raise SystemExit('go version differs from cov_go_pins.json')


def pins():
    out = {}
    for f in ('deps-python', 'deps-tsjs'):
        for s in json.loads((ORACLES / f / 'pins.json').read_text())['subjects']:
            out[s['name']] = dict(s, dialect=s.get('dialect', 'python'))
    for s in json.loads((DEP / 'cov_go_pins.json').read_text())['subjects']:
        out[s['subject']] = dict(s, name=s['subject'])
    return out


def select(root, pin):
    t = tracked_files(root)
    if pin['dialect'] == 'python':
        return [n for n in t if n.endswith('.py')], t
    if pin['dialect'] == 'go':
        return [n for n in t if n.endswith('.go')], t
    return [n for n in t if any(n.startswith(p) for p in pin['prefixes']) and any(n.endswith(x) for x in pin['suffixes'])], t


# ---------------------------------------------------------------- Python

def _tracked_module(tracked_set, base):
    """Tracked file for a module path (without suffix) under base, or None."""
    for cand in (base + '.py', base + '/__init__.py' if base else '__init__.py'):
        if cand in tracked_set:
            return cand
    return None


def unresolved_relative_imports(root, tracked_set, rel, f):
    """Native gap (K23): modulefinder records a relative import it cannot place in a package in
    badmodules and the closure silently omits it. When the path-relative target is a tracked file
    that the closure does not contain, the file has no native truth (RC6), never a smaller truth."""
    reached = set()
    for m in f.modules.values():
        fn = getattr(m, '__file__', None)
        if fn:
            try:
                reached.add(Path(fn).resolve().relative_to(root.resolve()).as_posix())
            except ValueError:
                pass
    reached.add(rel)
    for m in sorted(reached):
        if m not in tracked_set or not m.endswith('.py'):
            continue
        try:
            tree = ast.parse((root / m).read_bytes())
        except (SyntaxError, ValueError):
            continue
        for node in ast.walk(tree):
            if not isinstance(node, ast.ImportFrom) or not node.level:
                continue
            base = Path(m).parent
            for _ in range(node.level - 1):
                base = base.parent
            if node.module:
                targets = [(base / node.module.replace('.', '/')).as_posix()]
            else:
                targets = [(base / a.name).as_posix() for a in node.names]
            for t in targets:
                t = t.removeprefix('./')
                hit = _tracked_module(tracked_set, t)
                if hit and hit != rel and hit not in reached:
                    if os.environ.get('LX40_DEBUG'):
                        print('MISS', m, node.lineno, hit)
                    return 'native-gap:unresolved-relative-import'
    return None


def python_closure(root, roots, tracked, rel, stdlib):
    """Transitive modulefinder closure of one file. Returns (items, gap)."""
    tracked_set = set(tracked)
    abs_roots = [(root / r).resolve() for r in roots]
    entry_path = (root / rel)

    class Finder(modulefinder.ModuleFinder):
        ns = {}

        def find_module(self, name, path, parent=None):
            if path is None and name in stdlib:
                raise ImportError(name)
            try:
                return super().find_module(name, path, parent)
            except AttributeError:
                # Stock modulefinder cannot load a namespace package (loader is None).
                PathFinder.invalidate_caches()
                spec = PathFinder.find_spec(name, self.path if path is None else path)
                if spec is not None and spec.loader is None and spec.submodule_search_locations:
                    locations = list(spec.submodule_search_locations)
                    self.ns[locations[0]] = locations
                    return None, locations[0], ('', '', modulefinder._PKG_DIRECTORY)
                raise ImportError(name)

        def load_package(self, fqname, pathname):
            if pathname in self.ns:
                m = self.add_module(fqname)
                m.__path__ = self.ns[pathname]
                return m
            return super().load_package(fqname, pathname)

    f = Finder(path=[*map(str, abs_roots), *sys.path])
    source = entry_path.read_bytes()
    try:
        code = compile(source, str(entry_path), 'exec', dont_inherit=True)
    except (SyntaxError, ValueError):
        return None, 'native-compile-failure'
    entry = None
    parents_to_scan = []
    for r in abs_roots:
        if not entry_path.is_relative_to(r):
            continue
        src = entry_path.relative_to(r)
        parents = src.parts[:-1]
        if not all(p.isidentifier() for p in parents):
            continue
        if not all(r.joinpath(*parents[:i], '__init__.py').is_file() for i in range(1, len(parents) + 1)):
            continue
        for i in range(1, len(parents) + 1):
            pkg = f.add_module('.'.join(parents[:i]))
            pkg.__path__ = [str(r.joinpath(*parents[:i]))]
            pkg.__file__ = str(Path(pkg.__path__[0], '__init__.py'))
        # Importing a module executes its parent packages' initializers first, so the
        # closure scans them (v2: v1 declared them without scanning their imports).
        for i in range(1, len(parents) + 1):
            pkg_name = '.'.join(parents[:i])
            init = r.joinpath(*parents[:i], '__init__.py')
            if init == entry_path:
                continue
            try:
                init_code = compile(init.read_bytes(), str(init), 'exec', dont_inherit=True)
            except (SyntaxError, ValueError):
                return None, 'native-compile-failure'
            parents_to_scan.append((init_code, f.modules[pkg_name]))
        if parents and src.name == '__init__.py':
            entry = pkg
        elif src.stem.isidentifier():
            entry = f.add_module('.'.join((*parents, src.stem)) if parents else '__main__')
            entry.__file__ = str(entry_path)
        if entry is not None:
            break
    if entry is None:
        entry = f.add_module('__main__')
        entry.__file__ = str(entry_path)
    try:
        for init_code, pkg in parents_to_scan:
            f.scan_code(init_code, pkg)
        f.scan_code(code, entry)
    except Exception as err:  # modulefinder failures are native gaps, not truth
        if os.environ.get('LX40_DEBUG'):
            import traceback
            traceback.print_exc()
        return None, 'native-failure:' + type(err).__name__
    items = set()
    gap = unresolved_relative_imports(root, tracked_set, rel, f)
    if gap:
        return None, gap
    for m in f.modules.values():
        fn = getattr(m, '__file__', None)
        if not fn:
            continue
        p = Path(fn)
        for r in [root.resolve()]:
            try:
                relp = p.resolve().relative_to(r).as_posix()
            except ValueError:
                continue
            if relp in tracked_set and relp != rel:
                items.add('file:' + relp)
    # the entry's own parent packages are native members; the seed is excluded
    return sorted(items), None


def truth_python(root, pin):
    selected, tracked = select(root, pin)
    stdlib = set(sys.stdlib_module_names) - {n.split('/')[0].removesuffix('.py') for n in tracked}
    files, gaps = {}, {}
    for rel in selected:
        items, gap = python_closure(root, pin['roots'], tracked, rel, stdlib)
        if gap:
            gaps[rel] = gap
        else:
            files[rel] = {'items': items}
    return {'selected': selected, 'selection_sha256': selection(selected), 'files': files, 'gaps': gaps}


# ---------------------------------------------------------------- Go

def goenv(cgo):
    env = {k: v for k, v in os.environ.items() if not k.startswith(('GO', 'CGO_'))}
    env.update(GOENV='off', GOFLAGS='-mod=readonly', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
               GOWORK='off', GOOS='darwin', GOARCH='arm64', CGO_ENABLED=cgo)
    for k in ('GOTMPDIR', 'GOMODCACHE', 'GOPATH', 'GOCACHE'):
        if k in os.environ:
            env[k] = os.environ[k]
    return env


GO_RUNS = []


def go_list(moddir, cgo):
    proc = subprocess.run(['go', 'list', '-e', '-deps', '-test', '-json', './...'], cwd=moddir, env=goenv(cgo),
                          capture_output=True, timeout=900)
    GO_RUNS.append({'moddir': Path(moddir).name, 'cgo': cgo, 'exit': proc.returncode,
                    'stderr_sha256': hashlib.sha256(proc.stderr).hexdigest(),
                    'stdout_sha256': hashlib.sha256(proc.stdout).hexdigest(),
                    'error_rows': proc.stdout.count(b'"Error":')})
    dec = json.JSONDecoder()
    text = proc.stdout.decode()
    rows, i = [], 0
    while True:
        while i < len(text) and text[i].isspace():
            i += 1
        if i >= len(text):
            break
        row, i = dec.raw_decode(text, i)
        rows.append(row)
    return rows


def rel_in(root, full):
    if not full:
        return None
    try:
        return Path(full).resolve().relative_to(root.resolve()).as_posix()
    except ValueError:
        return None


class GoContext:
    """Package tables of one build context, per module."""

    def __init__(self, root, tracked, cgo):
        self.root, self.tracked, self.cgo = root, set(tracked), cgo
        self.members = {}     # file -> (module key, package row, field)
        self.tables = {}      # module dir -> {import path -> row}
        self.ignored = set()  # tracked go files the context excludes or cannot build
        self.cgo_pkgs = set() # package dirs with cgo files
        self.excluded_dirs = set()
        for mod in sorted(n for n in tracked if Path(n).name == 'go.mod'):
            moddir = root / Path(mod).parent
            table = self.tables.setdefault(str(moddir), {})
            for p in go_list(moddir, cgo):
                if p.get('ForTest') or p.get('ImportPath', '').endswith('.test'):
                    continue
                name = p.get('ImportPath', '')
                if name not in table or p.get('Dir'):
                    table[name] = p
                d = rel_in(root, p.get('Dir'))
                if d is None:
                    continue
                if (p.get('Module') or {}).get('GoMod') and (p.get('Module') or {}).get('GoMod') != str(root / mod):
                    continue
                if p.get('CgoFiles'):
                    self.cgo_pkgs.add(d)
                for field in ('GoFiles', 'CgoFiles', 'TestGoFiles', 'XTestGoFiles'):
                    for base in p.get(field, []):
                        fn = (Path(d) / base).as_posix()
                        if fn in tracked:
                            self.members[fn] = (str(moddir), p, field)
                ign = [(Path(d) / b).as_posix() for b in p.get('IgnoredGoFiles', []) + p.get('InvalidGoFiles', [])]
                self.ignored.update(ign)
                if not any(p.get(f) for f in ('GoFiles', 'CgoFiles', 'TestGoFiles', 'XTestGoFiles')) and ign:
                    self.excluded_dirs.add(d)

    def closure(self, rel):
        m = self.members.get(rel)
        if m is None:
            return None
        moddir, p, field = m
        table = self.tables[moddir]
        if field == 'TestGoFiles':
            roots = list(p.get('Imports', [])) + list(p.get('TestImports', []))
            embeds = list(p.get('EmbedFiles', [])) + list(p.get('TestEmbedFiles', []))
            own = [p['ImportPath']]
        elif field == 'XTestGoFiles':
            roots = list(p.get('XTestImports', []))
            embeds = list(p.get('XTestEmbedFiles', []))
            own = []
        else:
            roots = list(p.get('Imports', []))
            embeds = list(p.get('EmbedFiles', []))
            own = []
        own_dir = rel_in(self.root, p.get('Dir'))
        reached = set()
        for r in roots + own:
            mapped = p.get('ImportMap', {}).get(r, r)
            reached.add(mapped)
            row = table.get(mapped)
            if row:
                reached.update(row.get('Deps', []))
        items = set()
        for ip in reached:
            row = table.get(ip)
            if not row or row.get('Standard'):
                continue
            d = rel_in(self.root, row.get('Dir'))
            if d is None:
                continue
            if d != own_dir:
                items.add('dir:' + d)
            for e in row.get('EmbedFiles', []):
                items.add('file:' + (Path(d) / e).as_posix())
        for e in embeds:
            items.add('file:' + (Path(own_dir) / e).as_posix())
        return sorted(items)


def truth_go(root, pin):
    selected, tracked = select(root, pin)
    c0, c1 = GoContext(root, tracked, '0'), GoContext(root, tracked, '1')
    files, gaps = {}, {}
    for rel in selected:
        a = c0.closure(rel)
        b = c1.closure(rel)
        if a is None and b is None:
            gaps[rel] = 'native-build-excluded' if rel in c0.ignored or rel in c1.ignored else 'native-unlisted'
            continue
        files[rel] = {'items': a if a is not None else b, 'context': '0' if a is not None else '1',
                      'alt': b if (a is not None and b is not None) else []}
    return {'selected': selected, 'selection_sha256': selection(selected), 'files': files, 'gaps': gaps,
            'ignored_files': sorted(c0.ignored | c1.ignored), 'cgo_dirs': sorted(c0.cgo_pkgs | c1.cgo_pkgs),
            'excluded_dirs': sorted(c0.excluded_dirs & c1.excluded_dirs), 'go_list_runs': GO_RUNS,
            'go_modcache': os.environ.get('GOMODCACHE') or subprocess.check_output(['go', 'env', 'GOMODCACHE']).decode().strip()}


# ---------------------------------------------------------------- TS and JS

def truth_ts(root, pin, work):
    selected, tracked = select(root, pin)
    pins_ts = json.loads((ORACLES / 'deps-tsjs' / 'pins.json').read_text())
    compiler = os.environ['LX40_TS_COMPILER']
    lst = Path(work) / (pin['name'] + '-ts-input.json')
    lst.write_text(json.dumps({'selected': selected, 'tracked': tracked}))
    out = Path(work) / (pin['name'] + '-ts-output.json')
    subprocess.run(['node', str(HERE / 'lx40_closure_ts.cjs'), compiler, str(root), str(lst), str(out),
                    pins_ts['compilerSHA256'], pins_ts['typescript'], pins_ts['node']], check=True)
    r = json.loads(out.read_text())
    return {'selected': selected, 'selection_sha256': selection(selected), 'files': r['files'], 'gaps': r['gaps']}


def main(argv):
    cmd, name, root, out = argv[1], argv[2], Path(argv[3]).resolve(), Path(argv[4])
    pin = pins()[name]
    if git(root, 'rev-parse', 'HEAD').decode().strip() != pin['commit']:
        raise SystemExit('commit differs from pin')
    if git(root, 'status', '--porcelain'):
        raise SystemExit('checkout not clean')
    if cmd == 'py':
        check_python_pin()
        t = truth_python(root, pin)
    elif cmd == 'go':
        check_go_pin()
        t = truth_go(root, pin)
    else:
        t = truth_ts(root, pin, out.parent)
    t['subject'], t['commit'] = name, pin['commit']
    out.write_text(enc(t) + '\n')
    print(name, len(t['selected']), 'truth', len(t['files']), 'gaps', len(t['gaps']))


if __name__ == '__main__':
    main(sys.argv)
