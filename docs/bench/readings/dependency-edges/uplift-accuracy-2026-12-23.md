# Dependency readers against the languages' own tools, 2026-12-23

A check of `pkg/lang/deps` on ten public projects. No earlier dependency reading
names them. One, TanStack/query, is also a subject of LP2-47e. It is not an admission reading: the projects are heads at one date,
no bar was preregistered, and the comparison scripts stayed in scratch.

## Subjects

| Language | Project | Commit |
|---|---|---|
| Go | syncthing/syncthing | `3875bc41607eb4843d7d95deb607ac5fe5d6efde` |
| Go | jesseduffield/lazygit | `cd7033881ce9bd7e6892216aac212ca6885f1158` |
| Go | FiloSottile/mkcert | `1c1dc4ed27ed5936046b6398d39cab4d657a2d8e` |
| Python | litestar-org/litestar | `547cb2c57eb6419c6f35c7d030b414bc649c3268` |
| Python | mahmoud/boltons | `d31d821d56c8f7756af9c30a864077f2e5855321` |
| Python | python-pendulum/pendulum | `74e7b19cba01de22b8cc44612143243aff4d0813` |
| TS/JS | TanStack/query | `40991b1632e48d50b43c0016fdf4253bd78bc62e` |
| TS/JS | tj/commander.js | `6d7d1143f1a681dae2116f216cf255212a6208f8` |
| TS/JS | chalk/chalk | `96a79b9fd859b1d0b9e2d2a6ea53803262f22a7f` |
| TS/JS | iamkun/dayjs | `5dbb6d880be9b4e86d34e5d8272776db3374f70b` |

## Judges

- Go 1.27.5 `go list -deps -test -json`, on linux, and again for windows,
  darwin, freebsd, openbsd, solaris and android on syncthing and mkcert.
  Import targets, module versions and same-package build inputs compared.
- CPython 3.13.18 `importlib.machinery.PathFinder`, with the project root
  (and `src`) on the path. Nothing from a project was executed.
- TypeScript 6.0.2 `resolveModuleName` and Node 22 `require.resolve`. No
  project was installed.

## Wrong answers

| Language | Import edges compared | Wrong and definite |
|---|---:|---|
| Go | 3,214 (linux) | 0. lazygit has none to compare: every import is unknown |
| Python | 11,109 | 0. 50 candidate edges are wrong, each beside a `missing-config` unknown |
| TS/JS | 3,529 | 1 defect, fixed |

**Fixed.** A declaration file, or a TypeScript source, that won type
resolution replaced the JavaScript Node loads. chalk's `test/_fixture.js`
read `complete` with an edge to `source/index.d.ts` only, so a change to
`source/index.js` reached no dependent. Compiler agreement could not show
this: `tsc` answers the type question. Regression:
`TestTSJSRuntimeSibling`.

**Not changed, a design question.** A Python file inside a package gets a
candidate edge from its own directory, for a direct script launch. So
`import typing` in `litestar/app.py` lists `litestar/typing.py`, and
`from datetime import datetime` in pendulum lists
`src/pendulum/datetime.py`. The file reads incomplete, and an existing test
requires the candidate.

## How often the answer is unknown

Files not complete: 6,674 of 7,426 (89.9%). Go 2,920 of 3,150, Python
1,217 of 1,455, TS/JS 2,537 of 2,821. lazygit alone is 2,595 of the Go count.
Python is read with `-trust-unmeasured python`.

Three most common reasons, by files that carry them:

1. `unsupported-construct`, 5,288 files. Go: platform or build-constrained
   members of a package, and any `vendor` directory. TS/JS: a `tsconfig`
   the reader cannot prove, for example one that sets `types`.
2. `unresolved-alias`, 3,864 files. Workspace and self package names that
   only an install resolves. In a vendored Go module even `fmt` reads
   unknown.
3. `dynamic-import`, 921 files. Python from-list imports and runtime hooks.

## Limits of this check

- Edges from a committed `node_modules` whose `types` and `main` differ
  under `exports` were not measured.
- A TypeScript value import used only as a type is erased, but still lists
  the JavaScript beside the declaration.
- `node:` built-ins read `external` with `external-unpinned`, though no
  lockfile can pin them.
