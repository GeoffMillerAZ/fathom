#!/usr/bin/env python3
"""LP2-249 parity, one tree and one private cache at a time; JSONL on stdout."""
import argparse
import filecmp
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile

PINS = {
    'prometheus': '9ec59baffb547e24f1468a53eb82901e58feabd8',
    'client_golang': '8179a560819f2c64ef6ade70e6ae4c73aecaca3c',
    'kube-prometheus': '54a465834112664de359c82a1c5d117a580dc97e',
}
VERBS = ('affected callkeys closure commands check cycles deps dossier envjoin callfit '
         'unused-exports facts find inventory licences links mentions occurrences pack '
         'paths receipt review roles sbom stoppers tasks treedelta extract rollup bisect pathfilters boundaries needs serve').split()

def emit(**data):
    print(json.dumps(data, sort_keys=True), flush=True)

def args_for(verb, root, source):
    r = str(root)
    base = str(root.parent / 'base')
    if verb in ('callfit', 'receipt', 'review', 'treedelta'):
        return [base, r]
    if verb == 'bisect':
        return ['-predicate', 'exported', base, r]
    if verb == 'boundaries':
        rules = root.parent / 'rules.json'
        rules.write_text(json.dumps({'schema_version': 1, 'rules': [
            {'id': 'network', 'from': ['**/*.go'], 'deny': ['go:net/http/**'], 'reason': 'Offline fixture.'}]}))
        return ['-root', r, '-rules', str(rules)]
    if verb == 'needs':
        targets = sorted(root.rglob('*.ts'))
        if targets:
            return ['-root', r, '-target', targets[0].relative_to(root).as_posix()]
        return ['-root', r, '-provider', source.split('/')[0]]
    args = ['-root', r]
    extra = {
        'affected': [source], 'callkeys': ['-table', 'env'],
        'closure': [source], 'deps': ['-tree', '-companion', str(root.parent / 'companion.json')], 'find': ['New'],
        'occurrences': ['New'], 'pack': ['-at', source + ':1'],
        'paths': [source, source], 'stoppers': [source],
        'check': [source], 'extract': ['-walk', source], 'pathfilters': ['-changed', source],
    }
    return args + extra.get(verb, [])

def digest(path):
    h = hashlib.sha256()
    size = 0
    with path.open('rb') as f:
        while chunk := f.read(1024 * 1024):
            h.update(chunk)
            size += len(chunk)
    return {'sha256': h.hexdigest(), 'bytes': size}

def run(binary, verb, args, cache, dest, timeout, tree, phase):
    command = [binary, verb] + (['-result-cache', str(cache)] if cache else []) + args
    request = b''
    if verb == 'serve':
        describe = b'{"jsonrpc":"2.0","id":1,"method":"describe"}\n'
        response = subprocess.check_output([binary, 'serve'] + args, input=describe, timeout=timeout)
        tree_id = json.loads(response)['result']['tree']
        request = (json.dumps({'jsonrpc': '2.0', 'id': 2, 'method': 'find',
                               'params': {'tree': tree_id, 'args': ['New']}}) + '\n').encode()
    err = dest.with_suffix('.err')
    try:
        with dest.open('wb') as out, err.open('wb') as stderr:
            result = subprocess.run(command, stdout=out, stderr=stderr, input=request, timeout=timeout)
        status = result.returncode
        stderr = err.read_bytes()[:4096].decode('utf-8', 'replace')
        info = digest(dest)
        # Exit 1 can be a legitimate incomplete tree. Exit 2 and empty output are not answers.
        valid = status in (0, 1) and info['bytes'] > 0 and not any(
            s in stderr.lower() for s in ('flag provided but not defined', 'usage:', 'unknown flag'))
        if verb == 'serve':
            valid = valid and 'output' in json.loads(dest.read_bytes()).get('result', {})
        if verb == 'deps' and valid:
            info['companion'] = digest(Path(args[args.index('-companion')+1]))
        if cache and verb in ('find', 'links', 'serve', 'extract', 'review', 'inventory', 'sbom', 'facts', 'check', 'dossier'):
            info['entries'] = sum(1 for _ in (cache / 'results').glob('*.json'))
            valid = valid and info['entries'] > 0
        record = dict(tree=tree, verb=verb, phase=phase, exit=status, valid=valid,
                      stderr=stderr, **info)
    except subprocess.TimeoutExpired:
        record = dict(tree=tree, verb=verb, phase=phase, valid=False, error='timeout')
    emit(**record)
    return record

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binary', required=True, type=Path)
    parser.add_argument('--trees', required=True, type=Path)
    parser.add_argument('--scratch', required=True, type=Path)
    parser.add_argument('--tree', action='append', choices=PINS)
    parser.add_argument('--verb', action='append', choices=VERBS)
    parser.add_argument('--timeout', type=int, default=1200)
    opt = parser.parse_args()
    binary, trees, scratch = (x.resolve() for x in (opt.binary, opt.trees, opt.scratch))
    if not binary.is_file() or not os.access(binary, os.X_OK):
        parser.error('binary must be executable')
    scratch.mkdir(parents=True, exist_ok=True)
    failures = 0
    with tempfile.TemporaryDirectory(prefix='lp2-249-', dir=scratch) as tmp:
        work = Path(tmp)
        for name in opt.tree or PINS:
            original = trees / name
            if scratch == original or original in scratch.parents:
                raise ValueError('missing tree or scratch inside a tree: ' + str(original))
            commit = subprocess.check_output(['git', '--git-dir', str(trees / (name + '.git')),
                                              'rev-parse', PINS[name] + '^{commit}'], text=True).strip()
            if commit != PINS[name]:
                raise ValueError(f'{name}: bare commit {commit} != {PINS[name]}')
            root = work / 'tree'
            root.mkdir()
            # Read the pinned commit anew. Do not trust a mutable checkout.
            import tarfile
            with tempfile.TemporaryFile(dir=work) as archive:
                subprocess.run(['git', '--git-dir', str(trees / (name + '.git')),
                                'archive', commit], stdout=archive, check=True)
                archive.seek(0)
                with tarfile.open(fileobj=archive) as tar:
                    tar.extractall(path=root, filter='data')
            candidates = sorted(p for p in root.rglob('*.go') if p.is_file() and not p.is_symlink())
            if not candidates:
                raise ValueError(f'{name}: no Go source for mutation')
            source_path = next((p for p in candidates if not p.name.endswith('_test.go')), candidates[0])
            source = source_path.relative_to(root).as_posix()
            original_bytes = source_path.read_bytes()
            # Comparing a tree with itself gives review no files to read. Keep a
            # distinct old side fixed through both rounds of cache comparisons.
            old_root = work / 'base'
            shutil.copytree(root, old_root, symlinks=True)
            (old_root / source).write_bytes(original_bytes + b'\nfunc OldCacheProbeLP249() {}\n')
            for verb in opt.verb or VERBS:
                source_path.write_bytes(original_bytes)
                cache = work / 'cache'
                cache.mkdir()
                args = args_for(verb, root, source)
                outputs = []
                for phase, directory in [('uncached', None), ('empty', cache), ('warm', cache)]:
                    dest = work / (phase + '.out')
                    outputs.append((run(str(binary), verb, args, directory, dest, opt.timeout, name, phase), dest))
                source_path.write_bytes(original_bytes + b'\nfunc NewCacheProbeLP249() {}\n')
                fresh = work / 'fresh-cache'
                fresh.mkdir()
                for phase, directory in [('changed-uncached', None), ('changed-empty', fresh), ('changed-warm', cache)]:
                    dest = work / (phase + '.out')
                    outputs.append((run(str(binary), verb, args, directory, dest, opt.timeout, name, phase), dest))
                ok = True
                for group in (outputs[:3], outputs[3:]):
                    base, basepath = group[0]
                    for result, path in group:
                        if not base['valid'] or not result['valid'] or base.get('exit') != result.get('exit') or base.get('companion') != result.get('companion') or not filecmp.cmp(basepath, path, shallow=False):
                            ok = False
                if verb in ('find', 'serve', 'extract') and outputs[0][0].get('sha256') == outputs[3][0].get('sha256'):
                    ok = False
                emit(tree=name, verb=verb, phase='comparison', equal=ok, changed_file=source)
                failures += not ok
                shutil.rmtree(cache)
                shutil.rmtree(fresh)
            shutil.rmtree(root)
            shutil.rmtree(old_root)
    emit(phase='summary', failures=failures, trees=opt.tree or list(PINS), verbs=opt.verb or VERBS)
    return int(bool(failures))

if __name__ == '__main__':
    raise SystemExit(main())
