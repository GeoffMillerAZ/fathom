LP2-69f verdict: NO-GO

# LP2-69f: the WASI build against the native binary

Read on 2026-12-25. The WASI target is documented as unsupported.

Verbs that failed: `cite`, `closure`, `cycles`, `delta`, `facts`, `outline`, `review`, `sbom`, `segment`.

## Pins

| item | value |
|---|---|
| module | `GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -buildvcs=false ./cmd/fathom-lang` |
| module SHA-256 | `648273b632eb36c574b42dd58aba8821763cff95c7c128e4c49cd395900021bb` |
| module size | 95,331,234 bytes (native binary 72,107,986 bytes) |
| Go | 1.27.4, on macOS arm64 |
| Node | v24.21.0, `node:wasi` with `version: 'preview1'` |
| Wasmtime | 52.0.1, release archive SHA-256 `3b4db97627b6f58737f9fda994a861a49a38044382eaf357625233361fa57ef3` |

## Counts

| measure | read | bar |
|---|---|---|
| golden commands | 152 | 40 |
| verbs | 32 | 15 |
| dialects that need a grammar | 12 | 10 |
| commands whose stdout or exit code differs under Node | 19 | 0 |
| commands whose stdout or exit code differs under Wasmtime | 21 | 0 |
| commands over 60 seconds under Node | 5 | 0 |
| commands over 60 seconds under Wasmtime | 9 | 0 |

The grammar dialects are bash, C, C#, Dockerfile, Java, Kotlin, Lua, PHP, Python, Ruby, Rust and TypeScript. A dialect
counts when a command loads its grammar. The goldens before this row loaded four, so eight outline goldens were added
(`cmd/fathom-lang/grammar_golden_test.go`, sources in `testdata/grammars`).

## Method

A golden command is a command whose output a golden file under `testdata/golden` pins. A copy of the package recorded
each one from the golden tests, with its arguments, stdin, working directory and temporary tree. Each was then run by the
native binary and by the module in both hosts, on a fresh copy of its tree. The comparison is stdout, exit code and the
files of the temporary tree. No file differed. The harness was thrown away. `calibration/oracles/lang-library/lp2-69f`
holds the record and recounts it.

Both hosts map one scratch directory to the same guest path, and each `-root` directory again to its own path. The
working directory is given with `PWD`, and the commands keep the arguments of the golden.

## Causes

| cause | commands | what differs |
|---|---|---|
| no executable digest | 11 (`closure`, `review`, `facts`, `sbom`) | the module cannot read its own file, so `binary_digest` becomes `binary_digest_unknown: executable-unknown`. This alone fails the bar |
| a file not read in time | 9 to 10 (`cite`, `closure`, `delta`, `outline`, `segment`) | the grammar engine runs as wasm inside wasm. A read passes its deadline and the answer is incomplete. `closure` and `segment` also exit 1 where native exits 0 |
| a claim set not whole | 1 (`cite`) | a set reads `whole: false` where native reads `true`. The cause was not traced |
| slow only | 3 (`closure`, `cycles`) | the bytes match and Wasmtime takes over 60 seconds |

The second group depends on time, so it moves with load. One C# outline differed under Wasmtime in the recorded run and
matched in a later one. The reason was read from the output for `closure`, `segment` and the Kotlin and Rust outlines.
For the other commands of the group it is inferred from their incomplete answers and their run times.

## One host difference in mapping

With only the parent directory mapped, Node reported the `-root` of a tree walk as `unreadable` when `find` named a
directory below it, and Wasmtime read it. `facts`, `sbom` and `cite` showed differences of the same kind. Mapping the
`-root` directory itself removed it. A user of Node must map the root itself. The commands under 12 seconds were run again
with this mapping, and the slower ones kept their first run with the single mapping.

## Times

`version`, five runs each:

| | native | Node | Wasmtime |
|---|---|---|---|
| start | 0.02 to 0.03 s | 0.31 to 0.44 s | 0.44 to 0.54 s |

The first Wasmtime start with an empty compile cache took 12.05 s.

Slowest command: `closure -kinds order` on the graph fixture. Native 1.24 s, Node 229.98 s, Wasmtime 243.89 s.

| command over 60 s | native | Node | Wasmtime |
|---|---|---|---|
| `closure -kinds order` | 1.24 | 229.98 | 243.89 |
| `segment` | 1.22 | 143.44 | 58.63 |
| `delta -parameters` (script) | 0.96 | 88.01 | 137.57 |
| `outline` (Kotlin) | 0.59 | 85.14 | 35.46 |
| `outline` (Ruby) | 0.55 | 75.16 | 73.28 |

The table holds the five commands over 60 seconds under Node. The record holds every time, and Wasmtime's nine also
include `closure` and `cycles` runs. The machine ran other builds, at times two replays ran at once, and each time is one run.
Read them as sizes, not as a speed result. The whole replay took more than the 20 minutes a measurement should take.

## The parser bomb

One bomb of `TestParserBomb`, `deep.py`, just under 2 MiB, through `extract`.

| | exit | seconds | peak resident memory | answer |
|---|---|---|---|---|
| native | 0 | 0.26 | 178 MB | incomplete, `module-memory-limit` (64 MiB) |
| Node | 0 | 20.85 | 747 MB | incomplete, `parse-deadline` (10 s) |
| Wasmtime | 0 | 16.82 | 640 MB | incomplete, `parse-deadline` (10 s) |

Both hosts saw a normal exit, the one line about the missing process boundary on stderr, and no trap. The module's own
parse deadline ended this read. Nothing here shows that a host can end a read that ignores that deadline.

## Verbs that start a process

`prepare-package-record` starts `go`, so it cannot run under WASI. It pins no golden command and is outside the 32 verbs.
No golden command changed its native output when `PATH` was empty. The `-git` flags were not read under WASI, because no
golden command uses them.

## Not proven

Linux hosts, other versions of Node and Wasmtime, and Wasmtime options such as ahead-of-time compilation were not read.
