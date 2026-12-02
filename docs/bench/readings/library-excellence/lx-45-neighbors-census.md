CEILING: LX-45 same-file (C1) clears the 20 percent floor only in JavaScript (24.6, one subject); imported (C2) only in Go (imported-package, 43.9, one subject) and TypeScript (29.1); Java, C, C++ and C# are not counted. Nothing is built in this lane.

# LX-45 name neighbors: census before build

LX-45's note counts before it builds: per ring 1 language, on the development pool, how many native call pairs
each name-match strategy could reach at all. Under the floor (N_same or N_imp below 20 percent of N_native) that
strategy is not built for that language. The ruling for this lane is census only: no reader, view or CLI
change. This reading is the count and the code that produced it (`calibration/oracles/lx-neighbors/`); the
frozen counts are `lx-45-census-<language>.json` beside it.

## Count (development pool, native oracle, definition grain)

| Language | N_native | N_same | share | same-file floor | N_imp | share | imported floor |
|---|---:|---:|---:|---|---:|---:|---|
| go | 13,928 | 2,004 | 14.4% | under | 6,121 | 43.9% (imported-package) | **holds** |
| python | 4,452 | 652 | 14.6% | under | 401 | 9.0% | under |
| typescript | 5,947 | 242 | 4.1% | under; sample below minimum | 1,729 | 29.1% | **holds** |
| javascript | 12,012 | 2,953 | 24.6% | **holds** | 2,079 | 17.3% | under |
| rust | 20,180 | 1,486 | 7.4% | under | 2,515 | 12.5% | under |
| java, c, cpp, csharp | not counted | | | | | | |

Every counted cell holds the 300-pair sample minimum except TypeScript same-file (N_same 242), which reads
`sample below minimum` under B2 and would be withheld even above the floor. The floor and the minimum are separate
checks, and the floor decides here.

Per subject (pairs; share of the subject's N_native):

| Language | Subject | Oracle | N_native | N_same | N_imp |
|---|---|---|---:|---:|---:|
| go | spf13/cobra 40b5bc14 | scip-go 0.2.7 (go1.27.3) | 1,536 | 343 (22.3%) | 97 (6.3%) |
| go | cli/cli 45ffa3c6 | scip-go 0.2.7 (go1.27.3) | 12,392 | 1,661 (13.4%) | 6,024 (48.6%) |
| python | fastapi 864b569c | scip-python 0.6.6 (venv) | 3,439 | 545 (15.8%) | 316 (9.2%) |
| python | flask 22d92470 | scip-python 0.6.6 (venv) | 1,013 | 107 (10.6%) | 85 (8.4%) |
| typescript | nestjs/nest 9ff83d54 | scip-typescript 0.4.0 | 4,581 | 84 (1.8%) | 1,319 (28.8%) |
| typescript | colinhacks/zod 1fb56a5c | scip-typescript 0.4.0 | 1,366 | 158 (11.6%) | 410 (30.0%) |
| javascript | expressjs/express df0abc93 | scip-typescript 0.4.0 | 17 | 17 (100%) | 0 |
| javascript | webpack/webpack 5a106753 | scip-typescript 0.4.0 | 11,995 | 2,936 (24.5%) | 2,079 (17.3%) |
| rust | BurntSushi/ripgrep 4649aa97 | rust-analyzer 1.98.1, all features | 7,134 | 1,006 (14.1%) | 1,720 (24.1%) |
| rust | clap-rs/clap ac5fda6a | rust-analyzer 1.98.1, all features | 13,046 | 480 (3.7%) | 795 (6.1%) |

Where the rest of N_native goes (pooled pairs neither rule takes):

| Reason | go | python | typescript | javascript | rust |
|---|---:|---:|---:|---:|---:|
| callee in the caller's file, every call written qualified (`s.Save()`, `self.f()`, `this.f()`, `Self::f()`) | 1,273 | 189 | 1,194 | 3,415 | 3,450 |
| callee in the caller's file, the bare name defined more than once there | 7 | 19 | 205 | 199 | 144 |
| callee in a directly imported file or package, the name defined more than once across them | 1,885 | 8 | 460 | 1,159 | 1,047 |
| callee in a file the caller does not import directly | 2,638 | 3,174 | 2,115 | 2,194 | 11,528 |
| written name differs from the callee's (an import alias) | 0 | 9 | 2 | 13 | 10 |

"Not imported directly" is Go's same package in another file, and for the others mostly a name imported through
a re-export (a package `__init__`, a barrel `index.ts`, a `pub use`) or a method reached through a typed receiver.
Counting the files the index resolves each imported name to (the re-export followed to its definition) as
imported too gives `n_imp_through_reexports`: Python 2,799 (62.9%), TypeScript 3,207 (53.9%), Rust 5,378 (26.7%);
JavaScript and Go are unchanged. That is a different strategy from the note's `imported-file` (a reader would
have to follow the re-export), so it is reported, not floored; it is not in D5's closed list.

Counted and reported outside the floor (call sites, not pairs):

| Site class | go | python | typescript | javascript | rust |
|---|---:|---:|---:|---:|---:|
| callee outside the index (dependency, standard library) | 0 | 8,395 | 45,909 | 31,248 | 25,838 |
| callee a local (closure, parameter, local binding) | 715 | 1,356 | 3,866 | 8,882 | 390 |
| no enclosing definition (module level, an anonymous callback such as a test body) | 38 | 1,042 | 20,021 | 3,323 | 41 |
| oracle-blind: `name(` outside comments and strings with no occurrence (approximate lexical count) | 25,881 | 1,404 | 3,022 | 9,167 | 4,117 |

Deficits each count carries:

- scip-go 0.2.7 writes no occurrence at a call to a function outside the module in this VM (`fmt.Errorf`, a
  dependency's methods), so Go has no external call sites: those calls read oracle-blind, as do Go's predeclared
  calls (`len`, `append`), which have no symbol. None can enter N_native, whose callee must be in the index.
- scip-python runs with each subject's dependencies in a venv (O263 avoided); a call on an unannotated parameter
  is still unresolved and reads as a site outside the index or blind.
- express is untyped CommonJS: scip-typescript resolves 17 pairs on it (8,671 blind sites), so JavaScript's pool
  is webpack in practice. A later bar on JavaScript fails B3's spread (one subject above 50 percent).
- Go's imported-package share rests on one subject: cli/cli gives 6,024 of the 6,121 pooled pairs, and
  spf13/cobra alone reads 6.3 percent, under the floor. A later bar on Go imported-package fails B3's spread as
  JavaScript's does.
- TypeScript test bodies are anonymous callbacks: 20,021 sites have no enclosing definition and no caller.
- rust-analyzer names a macro invocation `m!(` a call to the macro; with `cargo.features = all`, code under other
  `cfg` settings is outside the index.

## Decision at the floor

- C1 `same-file`: the floor admits JavaScript alone; the floor is not lowered for the others.
- C2 `imported-file`: not built for Python, JavaScript or Rust. TypeScript's count holds the floor; Go's
  `imported-package` holds it and waits for LX-13 as the note says. Python, JavaScript and TypeScript C2 also wait
  for a direct-edge census of the library's own reader that is not vacuous (R4).
- Java, C, C++ and C#: no count, so nothing is admitted; their census is owed (see below).
- C3 `tree-name` has no floor in the note; nothing is counted for it.
- The LX-R2 trigger holds for find-only use: LX-10 and LX-4a are landed, LX-4b and LX-4c are open.

## Method

- A pair is (caller definition, callee definition) as the index resolves the call. The caller is the narrowest
  index definition whose enclosing range holds the call; the callee is a definition in the index that is not a
  namespace, parameter or type parameter. A call is a reference whose written name is followed by `(`, allowing
  Go `[..]` and TypeScript `<..>` type arguments, TypeScript `!` and `?.`, and Rust's macro `!`. A constructor
  or accessor is named as written (`new K(` calls K). Pairs count once; sites are in the JSON.
- `bare` (E3): no `.`, `->` or `::` before the written name on its line; `qualified` otherwise.
- N_same: some call of the pair is bare, the callee is in the caller's file, and the caller's file has exactly
  one index definition with the written name.
- N_imp: the callee is outside the caller's file and is the only index definition with the written name across
  the files the caller's file imports directly (Go: the packages it imports). The direct edges are the oracle's:
  the module each import statement names (`import`, `from .. import`, `require('..')`, `use`, `mod x;`), as the
  index resolves that module reference to its file.
- Pools: `calibration/corpus.d/{go,python,rust}.yaml` repos (holdouts excluded: Rust's `holdout:` block, Go's
  separate holdout file). Every subject in `corpus.d/typescript.yaml` and `javascript.yaml` is a holdout, so
  TypeScript and JavaScript use the cohorts already pinned in `calibration/corpus.yaml` (nest, zod; express,
  webpack), registered before this census. Indexes were taken in scratch outside the repository with the pinned
  recipes. The census reads the index and the source only; it runs no tool and uses no network or git.

## Not counted

- java (guava, retrofit): scip-java 0.12.3 needs JDK 21 and a full build of each subject; not reached in this run.
- c (libuv, curl, libevent) and cpp (fmt, nlohmann/json, spdlog): scip-clang 0.4.0 needs a compile database per
  subject and writes no `enclosing_range`, so the caller of a call needs the `clang-ast-defs` companion's
  definition spans, which this census does not read yet; not reached. C also needs a ruling on what a direct import is when the callee is defined in a `.c`
  file and the caller includes only its header.
- csharp (Newtonsoft.Json, Polly, UnityLibrary): no .NET SDK in this VM for scip-dotnet and Roslyn calls mode.

## Bars

No bar is read here: the census grades nothing. It counts only pairs a strategy reaches correctly and never
counts a wrong emission, so each share is a recall ceiling; clearing the floor says nothing about the 0.95
precision bar (B1). B1 to B6 apply to the later candidate rows. No holdout was
opened; one is owed per bar cell (B6, D4).
