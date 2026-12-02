"""LX-40 post-hoc diagnostics (F19-R4, F19-R5): supplementary M5 and two stop tallies. No bar.

Usage: python3.13 -I -B -S lx40_m5_tallies.py WORK M5DIR
  WORK   directory with manifest.json and compare/NAME.json (the verdict population, every deps kind)
  M5DIR  directory with manifest.json, compare/NAME.json (deps kinds import,embed) and unknowns/NAME.json
Prints markdown. Only file names, codes and construct labels are printed, never file text: source
lines and configuration files are read to choose a label and are not echoed.
"""
import json
import re
import sys
from collections import Counter, defaultdict
from pathlib import Path


def strip_jsonc(t):
    out, i, n, q = [], 0, len(t), False
    while i < n:
        c = t[i]
        if q:
            out.append(c)
            if c == '\\' and i + 1 < n:
                out.append(t[i + 1])
                i += 1
            elif c == '"':
                q = False
        elif c == '"':
            q = True
            out.append(c)
        elif t.startswith('//', i):
            while i < n and t[i] != '\n':
                i += 1
            continue
        elif t.startswith('/*', i):
            j = t.find('*/', i + 2)
            i = n if j < 0 else j + 2
            continue
        else:
            out.append(c)
        i += 1
    return re.sub(r',(\s*[}\]])', r'\1', ''.join(out))


TS_OPTION_KEYS = {'rootdirs', 'modulesuffixes', 'customconditions', 'resolvemoduleimportsatpackagejson',
                  'resolvepackagejsonexports', 'resolvepackagejsonimports', 'allowarbitraryextensions',
                  'jsximportsource', 'typeroots', 'pathsbasepath', 'moduledetection'}


class Source:
    """Reads config files and source lines to pick labels. Nothing read here is printed."""

    def __init__(self, root):
        self.root = Path(root)
        self.lines = {}
        self.cfg = {}

    def line(self, rel, n):
        if rel not in self.lines:
            try:
                self.lines[rel] = (self.root / rel).read_text(errors='replace').split('\n')
            except OSError:
                self.lines[rel] = []
        ls = self.lines[rel]
        return ls[n - 1] if 0 < n <= len(ls) else ''

    def tsconfig_triggers(self, rel):
        """Names of the settings that make the deps reader treat a tsconfig as unprovable."""
        if rel in self.cfg:
            return self.cfg[rel]
        trig = []
        try:
            cfg = json.loads(strip_jsonc((self.root / rel).read_text(errors='replace')))
            co = {k: v for k, v in (cfg.get('compilerOptions') or {}).items()}
            low = {k.lower(): v for k, v in co.items()}
            if cfg.get('extends'):
                trig.append('extends')
            if cfg.get('references'):
                trig.append('references')
            res = str(low.get('moduleresolution', '')).lower()
            mod = str(low.get('module', '')).lower()
            if not res and mod not in ('', 'commonjs', 'esnext', 'preserve', 'es2022', 'es2020', 'es2015', 'es6', 'node16', 'node18', 'node20', 'nodenext'):
                trig.append('moduleResolution-unknown')
            if res and res not in ('node', 'node10', 'node16', 'nodenext', 'bundler'):
                trig.append('moduleResolution:' + res)
            for k in sorted(low):
                if k in TS_OPTION_KEYS:
                    trig.append(k)
                elif k in ('noresolve', 'importhelpers') and low[k] is True:
                    trig.append({'noresolve': 'noResolve', 'importhelpers': 'importHelpers'}[k])
                elif k == 'types' and low[k] not in ([], None):
                    trig.append('types')
        except (OSError, ValueError):
            trig.append('config-unreadable')
        self.cfg[rel] = sorted(set(trig)) or ['other']
        return self.cfg[rel]


def name_class(p):
    base = p.rsplit('/', 1)[-1]
    if base in ('package.json', 'package-lock.json', 'go.mod', 'go.sum', 'pyproject.toml', 'Makefile', 'Dockerfile'):
        return base
    if re.fullmatch(r'(ts|js)config(\..+)?\.json', base):
        return base.split('.')[0] + '*.json'
    if base.startswith('.') and '.' not in base[1:]:
        return 'dotfile'
    if '.' in base:
        return '*.' + base.rsplit('.', 1)[1]
    return 'no-extension'


def comment_text(src, rel, line):
    """The comment that starts on this line (up to 200 lines), or the line itself."""
    t = src.line(rel, line).strip()
    if '/*' not in t:
        return t
    buf = [t[t.index('/*'):]]
    n = line
    while '*/' not in buf[-1] and n < line + 200:
        n += 1
        buf.append(src.line(rel, n))
    return ' '.join(buf)


def ts_line_label(src, rel, line):
    t = src.line(rel, line).strip()
    if t.startswith('///'):
        return 'triple-slash-reference'
    if re.search(r'\b(eval|Function|define|require|createRequire|requirejs)\b', t):
        return 'other-loader-call'
    c = comment_text(src, rel, line)
    if '@import' in c:
        return 'jsdoc-import-tag'
    if 'import(' in c or 'import (' in c:
        return 'jsdoc-import-type'
    if re.search(r'\b(declare|namespace)\b', t):
        return 'ambient-declaration'
    if c.startswith('/*'):
        return 'jsdoc-other'
    return 'import-tail-or-other'


GOOS = ('aix', 'android', 'darwin', 'dragonfly', 'freebsd', 'hurd', 'illumos', 'ios', 'js', 'linux', 'nacl', 'netbsd', 'openbsd', 'plan9', 'solaris', 'wasip1', 'windows', 'zos')
GOARCH = ('386', 'amd64', 'amd64p32', 'arm', 'armbe', 'arm64', 'arm64be', 'loong64', 'mips', 'mipsle', 'mips64', 'mips64le', 'mips64p32', 'mips64p32le', 'ppc', 'ppc64', 'ppc64le', 'riscv', 'riscv64', 's390', 's390x', 'sparc', 'sparc64', 'wasm')


def go_label(raw):
    base = raw.rsplit('/', 1)[-1]
    if base == 'go.work':
        return 'go.work-present'
    if base == 'vendor':
        return 'vendor-directory'
    if base.endswith('_test.go'):
        return 'sibling-test-file'
    if base.endswith('.go'):
        parts = base[:-3].split('_')
        if len(parts) > 1 and (parts[-1] in GOOS or parts[-1] in GOARCH):
            return 'sibling-os-arch-file'
        return 'sibling-build-constraint-cgo-or-package-mismatch'
    return 'native-companion-file'


def label(lang, src, rec, u):
    code, by, raw, line = u['code'], tuple(sorted(u['by'])), u['raw'], u['line']
    path = rec['path']
    if code == 'missing-config':
        if lang == 'py':
            if raw.startswith('.'):
                return 'relative-import-no-package-root'
            top = raw.split('.')[0]
            if top in STDLIB:
                return 'stdlib-module-no-python-path'
            if any((src.root / p).exists() for p in (top, top + '.py', 'src/' + top, 'src/' + top + '.py')):
                return 'in-tree-package-no-python-path'
            return 'third-party-no-python-path'
        return 'missing-config:' + '+'.join(by)
    # unsupported-construct
    if not rec['dialect'] and not by:
        return 'no-reader:' + name_class(path)
    if rec['dialect'] in ('typescript', 'javascript'):
        if line == 0 and raw and re.search(r'(ts|js)config\.json$', raw):
            return 'tsconfig-unprovable:' + '+'.join(src.tsconfig_triggers(raw))
        if line == 0 and not raw and by == ('config-file', 'toolchain'):
            return 'automatic-jsx-runtime'
        if raw == '***':
            return 'non-literal-operand'
        if raw.startswith('#'):
            return 'subpath-import'
        if raw:
            return 'package-resolution-unsupported'
        if by == ('declaration', 'toolchain'):
            return 'same-line-ambiguous-operands'
        if by == ('observation', 'toolchain'):
            return 'loader-call-shape'
        if by == ('config-file', 'toolchain'):
            return ts_line_label(src, path, line)
    if rec['dialect'] == 'go':
        return go_label(raw)
    return 'other:%s:%s' % (rec['dialect'] or '-', '+'.join(by))


STDLIB = set(sys.stdlib_module_names)


def load(work):
    work = Path(work)
    man = json.loads((work / 'manifest.json').read_text())
    return man


def closures(cmp_, code_filter=None):
    """Per selected file: stoppers as {path: set(codes)}."""
    for f in cmp_['files']:
        st = {}
        for s in f['stoppers']:
            if s['id'].startswith('f:'):
                st[s['id'][2:]] = set(s['codes'])
        yield f, st


def pct(a, b):
    return '%.1f%%' % (100.0 * a / b) if b else 'n/a'


def main(work, m5):
    man = load(m5)
    langname = {'py': 'Python', 'ts': 'TypeScript', 'js': 'JavaScript', 'go': 'Go'}
    order = ['py', 'ts', 'js', 'go']
    base_cmp, m5_cmp, unk = {}, {}, {}
    for m in man:
        base_cmp[m['name']] = json.loads((Path(work) / 'compare' / (m['name'] + '.json')).read_text())
        m5_cmp[m['name']] = json.loads((Path(m5) / 'compare' / (m['name'] + '.json')).read_text())
        u = json.loads((Path(m5) / 'unknowns' / (m['name'] + '.json')).read_text())
        unk[m['name']] = {r['path']: r for r in u['files']}
    out = []
    # ---- M5 share
    out.append('M5 share')
    out.append('| Language | Subject | Selected | Read complete | Closure complete, every kind | Closure complete, import+embed (M5) |')
    out.append('|---|---|---:|---:|---:|---:|')
    tot = defaultdict(lambda: [0, 0, 0, 0])
    for lg in order:
        for m in [m for m in man if m['lang'] == lg]:
            b, c = base_cmp[m['name']]['files'], m5_cmp[m['name']]['files']
            n, fc = len(c), sum(1 for f in c if f['file_complete'])
            cb, cc = sum(1 for f in b if f['closure_complete']), sum(1 for f in c if f['closure_complete'])
            out.append('| %s | %s | %d | %d (%s) | %d (%s) | %d (%s) |' % (langname[lg], m['name'], n, fc, pct(fc, n), cb, pct(cb, n), cc, pct(cc, n)))
            for i, v in enumerate((n, fc, cb, cc)):
                tot[lg][i] += v
        n, fc, cb, cc = tot[lg]
        out.append('| %s | all | %d | %d (%s) | %d (%s) | %d (%s) |' % (langname[lg], n, fc, pct(fc, n), cb, pct(cb, n), cc, pct(cc, n)))
    # ---- tally (a)
    runs = [('unsupported-construct', 'every kind (verdict population)', base_cmp, order),
            ('missing-config', 'every kind (verdict population)', base_cmp, order),
            ('unsupported-construct', 'import+embed (M5 population)', m5_cmp, ['ts', 'js'])]
    for code, tag, cset, langs in runs:
        out.append('')
        out.append('TALLY A %s, %s' % (code, tag))
        out.append('| Subject | Label | Closures stopped | Files carrying (stoppers) | Selected |')
        out.append('|---|---|---:|---:|---:|')
        for m in [m for m in man if m['lang'] in langs]:
            name, lg = m['name'], m['lang']
            src = Source(m['root'])
            closures_by, files_by = Counter(), defaultdict(set)
            cmp_ = cset[name]
            for f, st in closures(cmp_):
                seen = set()
                for p, codes in st.items():
                    if code not in codes or p not in unk[name]:
                        continue
                    rec = unk[name][p]
                    for u in rec['unknowns']:
                        if u['code'] == code:
                            lab = label(lg, src, rec, u)
                            seen.add(lab)
                            files_by[lab].add(p)
                for lab in seen:
                    closures_by[lab] += 1
            n = len(cmp_['files'])
            rows = sorted(closures_by.items(), key=lambda kv: (-kv[1], kv[0]))[:5]
            if not rows:
                out.append('| %s | none | 0 | 0 | %d |' % (name, n))
            for lab, c in rows:
                out.append('| %s | `%s` | %d | %d | %d |' % (name, lab, c, len(files_by[lab]), n))
    # ---- stop codes on the M5 population (F17-R3 table recomputed)
    out.append('')
    out.append('STOP CODES import+embed (M5 population)')
    out.append('| Language | Subject | Stop code | Closures stopped | Stopped by it alone | Selected |')
    out.append('|---|---|---|---:|---:|---:|')
    for m in [m for m in man if m['lang'] in ('ts', 'js')] + [None]:
        if m is None:
            continue
        any_, alone = Counter(), Counter()
        cmp_ = m5_cmp[m['name']]
        for f, st in closures(cmp_):
            codes = set().union(*st.values()) if st else set()
            for c in codes:
                any_[c] += 1
            if len(codes) == 1:
                alone[next(iter(codes))] += 1
        for c, k in sorted(any_.items(), key=lambda kv: (-kv[1], kv[0]))[:5]:
            out.append('| %s | %s | `%s` | %d | %d | %d |' % (langname[m['lang']], m['name'], c, k, alone[c], len(cmp_['files'])))
    # ---- tally (b)
    for tag, cmpset in (('every kind (verdict population)', base_cmp), ('import+embed (M5 population)', m5_cmp)):
        out.append('')
        out.append('TALLY B ' + tag)
        out.append('| Language | Stop code | Hub file (subject: path) | Closures stopped | Of selected |')
        out.append('|---|---|---|---:|---:|')
        for lg in order:
            hubs = defaultdict(Counter)
            n = 0
            for m in [m for m in man if m['lang'] == lg]:
                for f, st in closures(cmpset[m['name']]):
                    n += 1
                    for p, codes in st.items():
                        for c in codes:
                            hubs[c][m['name'] + ': ' + p] += 1
            for c in sorted(hubs, key=lambda c: (-sum(hubs[c].values()), c)):
                for hub, k in sorted(hubs[c].items(), key=lambda kv: (-kv[1], kv[0]))[:3]:
                    out.append('| %s | `%s` | `%s` | %d | %d |' % (langname[lg], c, hub, k, n))
    print('\n'.join(out))


if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2])
