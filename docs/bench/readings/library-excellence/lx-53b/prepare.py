#!/usr/bin/env python3
"""Materialize the pinned LX-53b cohorts under workspace/ from tracked manifests."""
import hashlib
import base64
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tarfile


def find_repo_root(start):
    current = pathlib.Path(start).resolve()
    if current.is_file():
        current = current.parent
    for candidate in (current, *current.parents):
        if (candidate / 'go.mod').is_file():
            return candidate
    raise RuntimeError(f'cannot find go.mod above {start}')


ROOT = find_repo_root(__file__)
if sys.argv[1:] == ['--print-repo-root']:
    print(ROOT)
    raise SystemExit(0)
CONFIG = pathlib.Path(os.environ.get('LX53B_CONFIG_DIR', pathlib.Path(__file__).parent)).resolve()
BASE = pathlib.Path(os.environ.get('LX53B_ARTIFACTS_DIR', ROOT / 'workspace/_lane-artifacts/lx54e')).resolve()
ARTIFACT_ROOT = BASE.parent
OUT = pathlib.Path(os.environ.get('LX53B_OUT_DIR', ROOT / 'workspace/tmp/t76/pools')).resolve()
RUNTIME = pathlib.Path(os.environ.get('LX53B_RUNTIME_DIR', OUT.parent)).resolve()
OUT.mkdir(parents=True, exist_ok=True)
READER_COMMIT = '1f873a9ccd2cfe3bafeeb1e463a1dd6f5e8878a8'
TYPESCRIPT_VERSION = '6.0.3'
TYPESCRIPT_INTEGRITY = 'sha512-y2TvuxSZPDyQakkFRPZHKFm+KKVqIisdg9/CZwm9ftvKXLP8NRWj38/ODjNbr43SsoXqNuAisEf1GdCxqWcdBw=='


def run(args, **kwargs):
    return subprocess.run(args, check=True, **kwargs)


def tracked(repo, commit):
    raw = subprocess.check_output(['git', '-C', str(repo), 'ls-tree', '-r', commit], text=True)
    rows = []
    for line in raw.splitlines():
        meta, path = line.split('\t', 1)
        mode, typ, oid = meta.split()
        if mode in ('100644', '100755') and typ == 'blob':
            rows.append((path, mode, oid))
    return rows


def select(repo, commit, prefixes, suffixes, digest):
    rows = [(p, m, o) for p, m, o in tracked(repo, commit)
            if (not prefixes or any(p.startswith(x) for x in prefixes))
            and any(p.endswith(x) for x in suffixes)]
    rows.sort(key=lambda x: x[0].encode())
    got = hashlib.sha256(b''.join(p.encode() + b'\0' for p, _, _ in rows)).hexdigest()
    if digest and got != digest:
        raise SystemExit(f'selection digest mismatch {repo} {got} != {digest}')
    return rows


def slug(name):
    table = {'gcanti/fp-ts': 'fp-ts', 'ReactiveX/rxjs': 'rxjs',
             'react-bootstrap/react-bootstrap': 'react-bootstrap',
             'tailwindlabs/headlessui': 'headlessui', 'eslint/eslint': 'eslint',
             'openlayers/openlayers': 'openlayers', 'webpack/webpack': 'webpack'}
    return table.get(name, name.split('/')[-1])


def ensure_bare_repo(url, commit, dest):
    dest = pathlib.Path(dest)
    if not dest.exists():
        dest.parent.mkdir(parents=True, exist_ok=True)
        run(['git', 'clone', '--bare', '--filter=blob:none', url, str(dest)])
    try:
        subprocess.run(['git', '-C', str(dest), 'cat-file', '-e', commit + '^{commit}'],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except subprocess.CalledProcessError:
        run(['git', '-C', str(dest), 'fetch', '--filter=blob:none', 'origin', commit])
    run(['git', '-C', str(dest), 'cat-file', '-e', commit + '^{commit}'],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def ensure_checkout(url, commit, dest):
    dest = pathlib.Path(dest)
    if not dest.exists():
        dest.parent.mkdir(parents=True, exist_ok=True)
        run(['git', 'clone', '--filter=blob:none', '--no-checkout', url, str(dest)])
    try:
        subprocess.run(['git', '-C', str(dest), 'cat-file', '-e', commit + '^{commit}'],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    except subprocess.CalledProcessError:
        run(['git', '-C', str(dest), 'fetch', '--filter=blob:none', 'origin', commit])
    run(['git', '-C', str(dest), 'checkout', '--detach', commit], stdout=subprocess.DEVNULL)
    actual = subprocess.check_output(['git', '-C', str(dest), 'rev-parse', 'HEAD'], text=True).strip()
    if actual != commit:
        raise SystemExit(f'checkout pin mismatch {dest}: {actual} != {commit}')


def materialize_primary_sources(primary_pins):
    for row in primary_pins['subjects']:
        name = row['name']
        s = slug(name)
        repo = BASE / 'subjects' / s / 'git'
        ensure_bare_repo(row['url'], row['commit'], repo)
        selected = select(repo, row['commit'], row.get('prefixes', []), row['suffixes'], row.get('selectionSHA256'))
        dest = BASE / 'subjects' / s / 'src'
        if dest.exists():
            shutil.rmtree(dest)
        dest.mkdir(parents=True, exist_ok=True)
        archive = subprocess.check_output(['git', '-C', str(repo), 'archive', '--format=tar', row['commit']])
        with tarfile.open(fileobj=io.BytesIO(archive), mode='r:') as tf:
            tf.extractall(dest)
        paths = [p for p, _, _ in selected]
        (dest.parent / 'paths.json').write_text(json.dumps(paths, indent=2) + '\n')


def materialize_additional_sources(cohort_manifest):
    spent_root = ARTIFACT_ROOT / 't66' / 'spent'
    jx_root = RUNTIME / 'jx-dev'
    seen = set()
    for row in cohort_manifest['pools']:
        layout = row.get('sourceLayout')
        if layout not in ('spent', 'jx'):
            continue
        key = (layout, row['sourceDir'], row['sourceCommit'])
        if key in seen:
            continue
        seen.add(key)
        dest = (spent_root if layout == 'spent' else jx_root) / row['sourceDir']
        ensure_checkout(row['sourceURL'], row['sourceCommit'], dest)


def ensure_selected_repositories(pool_manifest):
    for row in pool_manifest['subjects']:
        repo = BASE / 'subjects' / slug(row['name']) / 'git'
        ensure_bare_repo(row['url'], row['commit'], repo)


def materialize_specialized_kind_sites():
    source = pathlib.Path(os.environ.get('LX53B_SPECIALIZED_SITES', '')).resolve()
    if not source.is_file():
        raise SystemExit('LX53B_SPECIALIZED_SITES must point to the operator-held T83 site input')
    raw = source.read_bytes()
    digest = hashlib.sha256(raw).hexdigest()
    data = json.loads(raw)
    if data.get('sourceP4SHA256') != '899cb16da639a9a06b5b3de60dfd6ae26e36bad2640a6887598efb9434a4eb51':
        raise SystemExit('T83 P4 specialized-kind source mismatch')
    if os.environ.get('LX53B_FIXTURE_ONLY') == '1':
        if not isinstance(data.get('sites'), list):
            raise SystemExit('fixture specialized-kind sites must be a list')
    elif digest != '930f2c00259ba6e34ccc836491c4a1894dda297ce276eaed275e3c2296c531d7' or len(data.get('sites', [])) != 90:
        raise SystemExit(f'T83 specialized-kind site custody input mismatch: {digest}')
    target = RUNTIME / 'r2-specialized-kind-sites.json'
    target.parent.mkdir(parents=True, exist_ok=True)
    if source != target.resolve():
        target.write_bytes(raw)
    return digest


def provision_tools():
    """Fetch only the pinned oracle package and build the two tracked tools."""
    if os.environ.get('LX53B_FIXTURE_ONLY') == '1':
        return
    node_version = subprocess.check_output(['node', '--version'], text=True).strip()
    if node_version != primary_pins['node']:
        raise SystemExit(f"Node pin mismatch: {node_version} != {primary_pins['node']}")
    tools = BASE / 'tools'
    package = tools / 'typescript'
    if package.exists():
        shutil.rmtree(package)
    package.parent.mkdir(parents=True, exist_ok=True)
    pack_dir = RUNTIME / 'npm-pack'
    pack_dir.mkdir(parents=True, exist_ok=True)
    packed = json.loads(subprocess.check_output(
        ['npm', 'pack', '--json', '--pack-destination', str(pack_dir), f'typescript@{TYPESCRIPT_VERSION}'],
        text=True,
    ))[0]
    archive = pack_dir / packed['filename']
    digest = base64.b64encode(hashlib.sha512(archive.read_bytes()).digest()).decode()
    if f'sha512-{digest}' != TYPESCRIPT_INTEGRITY:
        raise SystemExit(f'Typescript oracle integrity mismatch: sha512-{digest}')
    package.mkdir(parents=True)
    with tarfile.open(archive, 'r:gz') as tf:
        for member in tf.getmembers():
            if not member.name.startswith('package/') or '..' in pathlib.PurePosixPath(member.name).parts:
                raise SystemExit(f'unexpected npm package member: {member.name}')
            member.name = str(pathlib.PurePosixPath(member.name).relative_to('package'))
            if member.name:
                tf.extract(member, package)
    version = json.loads((package / 'package.json').read_text())['version']
    if version != TYPESCRIPT_VERSION:
        raise SystemExit(f'Typescript oracle version mismatch: {version}')

    source_repo = pathlib.Path(os.environ.get('LX53B_SOURCE_REPO', RUNTIME / 'source')).resolve()
    origin = subprocess.check_output(['git', '-C', str(ROOT), 'remote', 'get-url', 'origin'], text=True).strip()
    ensure_checkout(origin, READER_COMMIT, source_repo)
    reader = RUNTIME / 'fathom-lang'
    scanner = RUNTIME / 'ts-errors'
    run(['go', 'build', '-o', str(reader), './cmd/fathom-lang'], cwd=source_repo,
        env={**os.environ, 'GOWORK': 'off'})
    scanner_source = ROOT / 'docs/bench/readings/library-excellence/lx-53b/ts-errors.go'
    run(['go', 'build', '-o', str(scanner), str(scanner_source)], cwd=ROOT,
        env={**os.environ, 'GOWORK': 'off'})
    reader_commit = subprocess.check_output(['git', '-C', str(source_repo), 'rev-parse', 'HEAD'], text=True).strip()
    if reader_commit != READER_COMMIT:
        raise SystemExit(f'reader build source mismatch: {reader_commit}')


def add(group, row):
    s = slug(row['name'])
    repo = BASE / 'subjects' / s / 'git'
    commit = row['commit']
    subprocess.check_call(['git', '-C', str(repo), 'cat-file', '-e', commit + '^{commit}'])
    rows = select(repo, commit, row.get('prefixes', []), row['suffixes'], row.get('selectionSHA256'))
    dest = OUT / group / s
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(parents=True)
    arc = subprocess.check_output(['git', '-C', str(repo), 'archive', '--format=tar', commit])
    with tarfile.open(fileobj=io.BytesIO(arc), mode='r:') as tf:
        tf.extractall(dest)
    paths = [p for p, _, _ in rows]
    (dest.parent / (s + '.paths')).write_text('\n'.join(paths) + '\n')
    return {'name': row['name'], 'slug': s, 'commit': commit, 'paths': len(paths),
            'digest': row.get('selectionSHA256'), 'root': str(dest)}


def files_for(row, pins_by_slug):
    label, file_set = row['label'], row['fileSet']
    if file_set in ('lx6', 'lx54-tsx'):
        group = 'lx6' if file_set == 'lx6' else 'lx54'
        root = OUT / group / row['sourceDir']
        names = (root.parent / (row['sourceDir'] + '.paths')).read_text().splitlines()
        if label.startswith('LX-6-TSX/') or file_set == 'lx54-tsx':
            files = [p for p in names if p.endswith('.tsx')]
        else:
            files = [p for p in names if pathlib.PurePosixPath(p).suffix.lower() in ('.ts', '.mts', '.cts')]
    elif file_set in ('primary-typescript', 'primary-javascript'):
        root = BASE / 'subjects' / row['sourceDir'] / 'src'
        names = json.loads((root.parent / 'paths.json').read_text())
        if file_set == 'primary-typescript':
            files = [p for p in names if pathlib.PurePosixPath(p).suffix.lower() in ('.ts', '.mts', '.cts') and not pathlib.PurePosixPath(p).name.lower().endswith(('.d.ts', '.d.mts', '.d.cts'))]
        else:
            files = [p for p in names if pathlib.PurePosixPath(p).suffix.lower() in ('.js', '.cjs', '.mjs')]
    elif file_set in ('spent-typescript', 'spent-javascript'):
        root = ARTIFACT_ROOT / 't66' / 'spent' / row['sourceDir']
        names = subprocess.check_output(['git', '-C', str(root), 'ls-files', '-z']).decode().split('\0')
        suffixes = ('.ts', '.mts', '.cts') if file_set == 'spent-typescript' else ('.js', '.cjs', '.mjs')
        files = [p for p in names if p and pathlib.PurePosixPath(p).suffix.lower() in suffixes
                 and 'node_modules' not in pathlib.PurePosixPath(p).parts
                 and not (file_set == 'spent-typescript' and pathlib.PurePosixPath(p).name.lower().endswith(('.d.ts', '.d.mts', '.d.cts')))]
    elif file_set == 'jx-tsx':
        root = RUNTIME / 'jx-dev' / row['sourceDir']
        raw = subprocess.check_output(['git', '-C', str(root), 'ls-tree', '-r', '-z', row['sourceCommit']])
        files = []
        for item in raw.split(b'\0'):
            if not item:
                continue
            meta, path = item.split(b'\t', 1)
            mode = meta.split(b' ', 1)[0]
            p = path.decode()
            if mode in (b'100644', b'100755') and p.endswith('.tsx'):
                files.append(p)
    else:
        raise SystemExit(f'unknown file set {file_set}')
    files = sorted(files, key=lambda x: x.encode())
    digest = hashlib.sha256(''.join(p + '\0' for p in files).encode()).hexdigest()
    if len(files) != row['selectedFiles'] or digest != row['selectedPathDigest']:
        raise SystemExit(f"pool selection mismatch {label}: files={len(files)} digest={digest}")
    return {'label': label, 'dialect': row['dialect'], 'root': str(root), 'files': files,
            'sourceCommit': row['sourceCommit'], 'registeredSelectionDigest': row.get('registeredSelectionDigest')}


primary_pins = json.loads((CONFIG / 'r2-primary-pins.json').read_text())
if primary_pins.get('typescript') != TYPESCRIPT_VERSION or primary_pins.get('npmIntegrity') != TYPESCRIPT_INTEGRITY:
    raise SystemExit('pinned TypeScript package metadata mismatch')
lx6_pools = json.loads((CONFIG / 'r2-lx6-pools.json').read_text())
cohorts = json.loads((CONFIG / 'r2-manifest.json').read_text())
specialized_kind_sites_sha256 = materialize_specialized_kind_sites()
materialize_primary_sources(primary_pins)
materialize_additional_sources(cohorts)
ensure_selected_repositories(lx6_pools)
provision_tools()
lx6rows = [add('lx6', r) for r in lx6_pools['subjects']]
lx54rows = [add('lx54', r) for r in primary_pins['subjects']]
pools = [files_for(row, {}) for row in cohorts['pools']]
json.dump({'lx6': lx6rows, 'lx54': lx54rows, 'pools': pools,
           'specializedKindSitesSHA256': specialized_kind_sites_sha256}, open(OUT / 'manifest.json', 'w'), indent=2)
print(json.dumps({'lx6': len(lx6rows), 'lx54': len(lx54rows), 'pools': len(pools),
                  'selectedFiles': sum(len(x['files']) for x in pools)}, indent=2))
