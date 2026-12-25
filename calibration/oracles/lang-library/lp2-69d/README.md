# LP2-69d: the wrappers read by the native tools

Outside build, gate and CI. The reading is `docs/bench/readings/library-platform/lp2-69d-wrappers.md`. The Go test
`TestLP269dWrappersRecord` in `cmd/langdist` grades the committed records in `records/`.

| File | Job |
|---|---|
| `pins.json` | versions of pip, npm, typescript and mypy, and the musl base image |
| `build.sh OUT` | four binaries, four wheels and five npm tarballs from this checkout |
| `install.py` | installs with pip and npm with the network off, runs the golden commands, tries the foreign archives |
| `types.py` | `tsc --strict` and `mypy --strict` over the goldens and the seeded wrong documents |
| `Dockerfile.musl` | the Alpine image the workflow runs the installer in |

## Linux

`.github/workflows/wrappers-reading.yml` runs only when a person starts it. The committed Linux records are its two artifacts
from GitHub Actions run 51866156789 on commit `f9e6f3508`. After a new run, replace them and rewrite the reading.

## Run here

Put the pinned tools in a temporary folder `$T`, outside the repository:

```bash
python3 -m venv "$T/mypy" && "$T/mypy/bin/python" -m pip install mypy==2.5.0
"$T/mypy/bin/python" -m pip download --no-deps pip==26.3.1 -d "$T/pip"
npm install --prefix "$T/npm" typescript@5.9.3 npm@11.21.3
./build.sh "$T/b"
```

Then run `types.py` and `install.py` as their first lines say. On macOS the network is turned off with
`sandbox-exec -p '(version 1)(allow default)(deny network*)'`.
