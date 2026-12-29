"""LP2-249. Alternate cold and filled-cache find runs on LP2-237's Prometheus tree."""

import argparse
import hashlib
import json
import os
from pathlib import Path
from statistics import median
import subprocess
import tempfile
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--binary', type=Path, required=True)
    parser.add_argument('--tree', type=Path, required=True)
    parser.add_argument('--scratch', type=Path, required=True)
    opt = parser.parse_args()
    opt.scratch.mkdir(parents=True, exist_ok=True)
    command = [str(opt.binary.resolve()), 'find', '-root', str(opt.tree.resolve()), '-deadline', '10m']
    elapsed = {'cold': [], 'filled': []}
    expected = None
    with tempfile.TemporaryDirectory(dir=opt.scratch.resolve()) as cache:
        for pair in range(4):
            for mode in elapsed:
                args = command + (['-result-cache', cache] if mode == 'filled' else []) + ['New']
                load = os.getloadavg()[0]
                start = time.monotonic()
                result = subprocess.run(args, capture_output=True, timeout=660)
                seconds = time.monotonic() - start
                actual = (result.returncode, result.stdout)
                if expected is None:
                    expected = actual
                entries = sum(1 for _ in (Path(cache) / 'results').glob('*.json'))
                print(json.dumps(dict(pair=pair, mode=mode, seconds=seconds, load=load,
                                      end_load=os.getloadavg()[0], entries=entries,
                                      status=result.returncode, size=len(result.stdout),
                                      digest=hashlib.sha256(result.stdout).hexdigest())), flush=True)
                if (actual != expected or not result.stdout or result.returncode not in (0, 1)
                        or (mode == 'filled' and not entries)):
                    raise SystemExit('Missing cache entries, failed read, or different answers')
                if pair:
                    elapsed[mode].append(seconds)
    cold, filled = (median(elapsed[mode]) for mode in ('cold', 'filled'))
    print(json.dumps(dict(cold=cold, filled=filled, ratio=filled / cold)))
    return 0 if filled <= cold * 0.25 else 1


if __name__ == '__main__':
    raise SystemExit(main())
