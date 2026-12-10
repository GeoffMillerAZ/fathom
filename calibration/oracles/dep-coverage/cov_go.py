"""Offline Go native adapter for COV-M3; no product reader is imported.

Raw command streams stay private. Truth requires native membership and a
named-file listing, never a package import union attributed to each member.
"""
import argparse
from collections import Counter
from dataclasses import dataclass
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
from typing import Optional


def encoded(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':')).encode()


def digest(value):
    return hashlib.sha256(encoded(value)).hexdigest()


def stream(data):
    decoder = json.JSONDecoder()
    text = data.decode()
    rows = []
    whitespace = re.compile(r'\s*')
    end = 0
    while (start := whitespace.match(text, end).end()) < len(text):
        row, end = decoder.raw_decode(text, start)
        rows.append(row)
    return rows


def environment(cgo):
    env = {k: v for k, v in os.environ.items() if not k.startswith(('GO', 'CGO_'))}
    env.update(GOENV='off', GOFLAGS='-mod=readonly', GOTOOLCHAIN='local',
               GOPROXY='off', GOSUMDB='off', GOWORK='off', GOOS='darwin',
               GOARCH='arm64', CGO_ENABLED=cgo)
    for key in ('GOTMPDIR', 'GOMODCACHE', 'GOPATH', 'GOCACHE', 'GOMAXPROCS'):
        if key in os.environ:
            env[key] = os.environ[key]
    return env


OUTSIDE_NATIVE = re.compile(
    r'^(?:go: (?:cannot find GOROOT directory|GOCACHE is not defined|build cache is disabled)'
    r'|panic: |fatal error: )'
    r'|: (?:no space left on device|disk quota exceeded|read-only file system|too many open files)$'
    r'|: (?:dial tcp[ :]|read tcp[ :]|write tcp[ :]|proxyconnect tcp:|net/http:|x509:|tls:)'
    r'|: (?:context deadline exceeded|unexpected EOF|http: server gave HTTP response to HTTPS client)$'
    r'|: (?:429|5[0-9][0-9]) [A-Za-z ]+$',
    re.MULTILINE,
)


def instrument_fault(exit_code, stderr):
    return exit_code < 0 or bool(OUTSIDE_NATIVE.search(stderr))


class NativeFailure(ValueError):
    def __init__(self, raw):
        super().__init__('native command exited nonzero or returned invalid JSON')
        self.raw = raw


def native_environment(cgo, cache):
    env = environment(cgo)
    if cache is not None:
        env.update(GOMODCACHE=str(cache), GOVCS='*:off', GOTELEMETRY='off',
                   GONOPROXY='none', GOPRIVATE='', GONOSUMDB='')
    return env


def check_cache_locations(checkout, cwd, env):
    """Require effective Go caches and every GOPATH entry outside the checkout."""
    keys = ('GOMODCACHE', 'GOCACHE', 'GOPATH')
    values = json.loads(subprocess.check_output(['go', 'env', '-json', *keys],
                                                cwd=cwd, env=env, timeout=30))
    checkout = checkout.resolve()
    for key in keys:
        entries = values.get(key, '').split(os.pathsep) if key == 'GOPATH' else [values.get(key, '')]
        for entry in entries:
            location = Path(entry)
            if not location.is_absolute():
                raise ValueError(f'native preflight requires an absolute {key}')
            if location.resolve().is_relative_to(checkout):
                raise ValueError(f'native preflight refuses {key} under the subject checkout')


def native(root, args, cgo, raw, cache=None, strict=False, *, allow_package_errors=True):
    env = native_environment(cgo, cache)
    flags = ['-e'] if allow_package_errors else []
    proc = subprocess.run(['go', 'list', *flags, *args], cwd=root,
                          env=env, capture_output=True, timeout=180)
    raw.append({'args': args, 'stdout': proc.stdout.decode(),
                'stderr': proc.stderr.decode(errors='replace'), 'exit': proc.returncode})
    if strict and proc.returncode:
        raise NativeFailure(raw)
    try:
        return stream(proc.stdout)
    except ValueError as err:
        raise NativeFailure(raw) from err


def relative(root, full):
    if not full:
        return None
    try:
        return Path(full).resolve().relative_to(root.resolve()).as_posix()
    except (ValueError, TypeError):
        return None


def edge(kind, raw, to, resolution='file'):
    return {'Kind': kind, 'Raw': raw, 'Line': 0, 'Resolution': resolution, 'To': to}


def native_import(root, modules, operand, target, import_identity):
    """Classify an import using native module identity before using its directory."""
    package = target.get('ImportPath')
    if not package:
        return None
    identity = {'package': package, 'standard': bool(target.get('Standard'))}
    result = edge('import', operand, 'go:' + operand, 'external')
    if not identity['standard']:
        module = target.get('Module') or {}
        if replacement := module.get('Replace'):
            if not replacement.get('Version'):
                return None
            module = replacement
        path, version = module.get('Path'), module.get('Version', '')
        if not path:
            return None
        identity.update(module=path, version=version)
        if not version:
            manifest = Path(module.get('GoMod') or '')
            if not module.get('Main') or not manifest.is_absolute() or manifest.name != 'go.mod':
                return None
            if relative(root, manifest) in modules:
                directory = relative(root, target['Dir'])
                if directory is None or not Path(target['Dir']).resolve().is_relative_to(manifest.resolve().parent):
                    return None
                result = edge('import', operand, directory, 'directory')
    if import_identity:
        result['NativeImport'] = identity
    return result


def module_manifests(tracked):
    """Return the module files visited by native capture with GOWORK off."""
    return sorted(name for name in tracked if Path(name).name == 'go.mod')


def module_files(tracked, selected):
    """Assign each selected file to its closest tracked module manifest."""
    modules = {Path(name).parent: [] for name in module_manifests(tracked)}
    for name in selected:
        for directory in Path(name).parents:
            if directory in modules:
                modules[directory].append(name)
                break
    return {(directory / 'go.mod').as_posix(): files for directory, files in modules.items()}


def ordinary_package_record(package):
    return not package.get('ForTest') and not package.get('ImportPath', '').endswith('.test')


@dataclass
class PackageListing:
    packages: Optional[list]
    raw: dict


@dataclass
class ModuleListing:
    wildcard: PackageListing
    explicit: dict


def omitted_directories(root, mod, files, packages):
    """Find directories held by this module that its wildcard did not report."""
    reported = {relative(root, package.get('Dir')) for package in packages
                if ordinary_package_record(package) and
                (package.get('Module') or {}).get('GoMod') == str(root / mod)}
    return sorted({Path(name).parent.as_posix() for name in files} - reported)


def index_listing(root, mod, packages, tracked, by_import, membership, excluded,
                  import_identity, explicit_directory=None):
    for package in packages:
        if not ordinary_package_record(package):
            continue
        name = package.get('ImportPath', '')
        if explicit_directory is not None:
            by_import.setdefault(name, package)
        elif name not in by_import or package.get('Dir'):
            by_import[name] = package
        directory = relative(root, package.get('Dir'))
        if directory is None or (explicit_directory is not None and directory != explicit_directory):
            continue
        for field in ('GoFiles', 'CgoFiles', 'TestGoFiles', 'XTestGoFiles'):
            for base in package.get(field, []):
                file = (Path(directory) / base).as_posix()
                if file in tracked and (not import_identity or
                                        (package.get('Module') or {}).get('GoMod') == str(root / mod)):
                    membership[file] = (package, field)
        for base in package.get('IgnoredGoFiles', []) + package.get('InvalidGoFiles', []):
            excluded.add((Path(directory) / base).as_posix())


def capture(root, selected, cgo, tracked=None, *, import_identity=False, cache=None,
            module_listings=None):
    root = root.resolve()
    check_cache_locations(root, root, native_environment(cgo, cache))
    tracked = set(tracked if tracked is not None else
                  (p.relative_to(root).as_posix() for p in root.rglob('*') if p.is_file()))
    tree_modules = set(module_manifests(tracked))
    modules = sorted(tree_modules) if module_listings is None else sorted(module_listings)
    raw = []
    tables = {}
    membership = {}
    excluded = set()
    attempted = set()
    refused = set()
    for mod in modules:
        moddir = root / Path(mod).parent
        by_import = tables.setdefault(moddir if import_identity else root, {})
        explicit = {}
        if module_listings is None:
            packages = native(moddir, ['-deps', '-test', '-json', './...'], cgo, raw, cache, import_identity)
        else:
            listing = module_listings[mod]
            packages = listing.wildcard.packages
            raw.append(listing.wildcard.raw)
            explicit = listing.explicit
        index_listing(root, mod, packages, tracked, by_import, membership, excluded, import_identity)
        for directory, listing in sorted(explicit.items()):
            attempted.add(directory)
            raw.append(listing.raw)
            if listing.packages is None:
                refused.add(directory)
            else:
                index_listing(root, mod, listing.packages, tracked, by_import, membership, excluded,
                              import_identity, explicit_directory=directory)
    truth, gaps = [], {}
    for file in selected:
        if Path(file).parent.as_posix() in refused:
            gaps[file] = 'native-explicit-package-refused'
            continue
        member = membership.get(file)
        if member is None:
            gaps[file] = 'native-build-excluded' if file in excluded else 'native-unlisted'
            continue
        p, field = member
        native_fields = ('CgoFiles', 'CFiles', 'CXXFiles', 'MFiles', 'HFiles',
                         'FFiles', 'SFiles', 'SwigFiles', 'SwigCXXFiles', 'SysoFiles')
        if any(p.get(f) for f in native_fields):
            gaps[file] = 'native-cgo-attribution'
            continue
        module_dir = Path((p.get('Module') or {}).get('GoMod', root / 'go.mod')).parent
        named_file = os.path.relpath(root / file, module_dir)
        try:
            single = native(module_dir, ['-json', named_file], cgo, raw, cache,
                            strict=import_identity or module_listings is not None)
        except NativeFailure:
            row = raw[-1]
            if (module_listings is None or not row['exit'] or
                    instrument_fault(row['exit'], row['stderr'])):
                raise
            gaps[file] = 'native-named-file-error'
            continue
        entries = [q for q in single if q.get('ImportPath') == 'command-line-arguments']
        if len(entries) != 1 or entries[0].get('Error') or entries[0].get('InvalidGoFiles'):
            gaps[file] = 'native-named-file-error'
            continue
        q = entries[0]
        if q.get('CgoFiles'):
            gaps[file] = 'native-cgo-attribution'
            continue
        mod = p.get('Module') or {}
        go_mod = relative(root, mod.get('GoMod'))
        if go_mod not in tracked:
            gaps[file] = 'native-module-unavailable'
            continue
        edges = [edge('config-ref', go_mod, go_mod)]
        go_sum = str(Path(go_mod).with_name('go.sum'))
        if go_sum in tracked:
            edges.append(edge('config-ref', go_sum, go_sum))
        fields = ['GoFiles', 'CgoFiles']
        if field == 'TestGoFiles':
            fields.append('TestGoFiles')
        elif field == 'XTestGoFiles':
            fields = ['XTestGoFiles']
        directory = relative(root, p['Dir'])
        siblings = sorted({(Path(directory) / n).as_posix() for f in fields for n in p.get(f, [])})
        if any(n not in tracked for n in siblings):
            gaps[file] = 'native-generated-input-unavailable'
            continue
        edges += [edge('build-input', n, n) for n in siblings if n != file]
        gap = None
        import_field = {'TestGoFiles': 'TestImports', 'XTestGoFiles': 'XTestImports'}.get(field, 'Imports')
        by_import = tables[module_dir if import_identity else root]
        for operand in q.get(import_field, []):
            mapped = q.get('ImportMap', {}).get(operand, operand)
            target = by_import.get(mapped)
            if target is None or not target.get('Dir') or target.get('Error'):
                gap = 'native-import-unavailable'
                break
            bound = native_import(root, tree_modules, operand, target, import_identity)
            if bound is None:
                gap = 'native-import-identity-unavailable'
                break
            edges.append(bound)
        embed_prefix = {'TestGoFiles': 'Test', 'XTestGoFiles': 'XTest'}.get(field, '')
        patterns = q.get(embed_prefix + 'EmbedPatterns', [])
        if patterns:
            if len(patterns) != 1 or not q.get(embed_prefix + 'EmbedFiles'):
                gap = 'native-embed-attribution'
            else:
                for name in q[embed_prefix + 'EmbedFiles']:
                    to = (Path(file).parent / name).as_posix()
                    if to not in tracked:
                        gap = 'native-generated-input-unavailable'
                    edges.append(edge('embed', patterns[0], to))
        if gap:
            gaps[file] = gap
        else:
            truth.append({'Path': file, 'Edges': sorted(edges, key=encoded)})
    result = {'truth': truth, 'gaps': gaps, 'raw': raw}
    if module_listings is not None:
        result['explicit'] = [name for name in selected if Path(name).parent.as_posix() in attempted]
    return result


def git(root, *args):
    return subprocess.check_output(['git', '-C', str(root), *args], stderr=subprocess.PIPE)


def tree_entries(root, revision):
    """Read path, mode and object ID from the pinned tree without opening source."""
    for row in git(root, 'ls-tree', '-rz', revision).split(b'\0'):
        if not row:
            continue
        meta, name = row.split(b'\t', 1)
        mode, _, oid = meta.decode().split()
        yield name.decode(), mode, oid


def freeze(root, pin):
    if git(root, 'rev-parse', 'HEAD').decode().strip() != pin['commit']:
        raise ValueError('subject commit differs from preregistration')
    if git(root, 'status', '--porcelain', '--untracked-files=all', '--ignored=matching'):
        raise ValueError('subject checkout is not clean')
    tracked, selected, manifest, modes = [], [], [], Counter()
    for name, mode, oid in tree_entries(root, 'HEAD'):
        modes[mode] += 1
        if mode in ('100644', '100755'):
            data = (root / name).read_bytes()
            tracked.append(name)
            if name.endswith('.go'):
                selected.append(name)
        elif mode == '120000':
            data = os.readlink(root / name).encode()
        else:
            data = oid.encode()
        manifest.append([name, mode, hashlib.sha256(data).hexdigest()])
    selected.sort()
    selection = hashlib.sha256(b''.join(n.encode() + b'\0' for n in selected)).hexdigest()
    if len(selected) != pin['files'] or selection != pin['selection_sha256']:
        raise ValueError('selection differs from preregistration')
    return tracked, selected, {'selection_sha256': selection, 'manifest_sha256': digest(manifest), 'modes': dict(modes)}


def campaign(sources, output):
    pins = json.loads(Path(__file__).with_name('cov_go_pins.json').read_text())
    go = Path(subprocess.check_output(['which', 'go']).decode().strip())
    if hashlib.sha256(go.read_bytes()).hexdigest() != pins['go_sha256']:
        raise ValueError('native executable digest mismatch')
    if subprocess.check_output(['go', 'version']).decode().split()[2] != pins['go_version']:
        raise ValueError('native version mismatch')
    output.mkdir(parents=True, exist_ok=False)
    for pin in pins['subjects']:
        name = pin['subject']
        subject = output / name
        subject.mkdir()
        captures = []
        receipts = []
        for location in ('primary', 'relocated'):
            dest = subject / location
            subprocess.run(['git', 'clone', '--quiet', '--no-hardlinks', '--no-checkout', str(sources / name), str(dest)], check=True)
            subprocess.run(['git', '-C', str(dest), 'checkout', '--quiet', '--detach', pin['commit']], check=True)
            tracked, selected, before = freeze(dest, pin)
            if location == 'primary':
                for context in pins['contexts']:
                    result = capture(dest, selected, context['CGO_ENABLED'], tracked)
                    raw = result.pop('raw')
                    raw_bytes = encoded(raw)
                    (subject / ('native-cgo' + context['CGO_ENABLED'] + '.json')).write_bytes(raw_bytes)
                    (subject / ('truth-cgo' + context['CGO_ENABLED'] + '.json')).write_bytes(encoded(result))
                    captures.append({'cgo': context['CGO_ENABLED'], 'raw_sha256': hashlib.sha256(raw_bytes).hexdigest(), 'truth_sha256': digest(result)})
            _, _, after = freeze(dest, pin)
            if before != after:
                raise ValueError('native run changed tracked inputs')
            receipts.append(before)
        if receipts[0] != receipts[1]:
            raise ValueError('relocation inputs differ')
        (subject / 'receipt.json').write_bytes(encoded({'inputs': receipts[0], 'captures': captures}))
        print(name + ': native capture preserved', flush=True)


if __name__ == '__main__':
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('sources', type=Path, nargs='?')
    ap.add_argument('output', type=Path, nargs='?')
    ap.add_argument('--fixture', type=Path)
    args = ap.parse_args()
    if args.fixture:
        root = args.fixture.resolve()
        selected = sorted(p.relative_to(root).as_posix() for p in root.rglob('*.go') if p.is_file())
        print(encoded(capture(root, selected, '0')).decode())
    elif args.sources and args.output:
        campaign(args.sources.resolve(), args.output.resolve())
    else:
        ap.error('provide sources and output, or --fixture')
