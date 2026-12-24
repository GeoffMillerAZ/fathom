# LP2-90: dependency answers that read complete and were wrong, 2026-12-24

Judges: Go 1.27.4 `go list -e -deps -test -json` for linux/amd64, npm 11.20.0 `npm ls --json --all
--package-lock-only`, CPython 3.13.17 `PathFinder` on the tree root and `src`. No project code ran. The program is
`calibration/oracles/lang-library/lp2-90/judge.py` and its output is `results.jsonl` beside it, with each commit.
Every project was read whole. Python was read with `-trust-unmeasured python`.

## Result

No wrong definite edge or version was found in what was compared.

| Project | Language | Definite imports | Compared | Wrong |
|---|---|---:|---:|---:|
| mkcert | Go | 67 | 67 | 0 |
| lazygit (vendored) | Go | 3,549 | 4,166 edges | 0 |
| syncthing | Go | 3,143 | 3,143 | 0 |
| boltons | Python | 151 | 151 | 0 |
| pendulum | Python | 74 | 74 | 0 |
| litestar | Python | 9,525 | 9,525 | 0 |
| axios | npm | 211 | 211 | 0 |
| dayjs | npm | 139 | 139 | 0 |
| socket.io (workspaces) | npm | 58 | 48 | 0 |
| commander.js | npm | 0 | 0 | 0 |
| opentelemetry-js (workspaces) | npm | 0 | 0 | 0 |

The vendored project, lazygit, reads 3,549 of 3,625 imports definite (0.979). The bar is 0.80. A vendored import
from another module has two edges, the pin and the vendor folder, so it compares more edges than imports.

## What this does not prove

- The npm judge checks pinned versions only. `npm ls` does not judge a file edge. commander.js and
  opentelemetry-js pin nothing, so they prove nothing. 10 socket.io pins have no `npm ls` row and are unjudged.
- socket.io is the only workspace project with compared pins. The override and nested cases rest on the fixture
  `pkg/lang/deps/testdata/npm-workspace` and the recorded `npm-ls.json`.
- The lockfile rows, the unreadable version and the Godot `preload` have fixtures only. No Godot engine judged them.
- A Go workspace with a `vendor` folder still reads unknown. So does a module whose `modules.txt` disagrees with
  `go.mod`.
- Go was judged for linux only.
- A file counts as a script by a `__main__.py` name, a shebang line or the words `__name__` and `__main__`. A file
  outside a package keeps the candidate.
