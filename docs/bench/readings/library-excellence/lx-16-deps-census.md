LX-16 reading: C exact core K1 0 wrong of 1,738 graded edges, K2 0 missing over 197 complete files (113 with an edge, 84 without; extended 2026-12-02), K5 identical, graded on clang 18.1.3, not the pinned 21.0.0 vendor build; C++ CEILING 9.9 percent; C# count only; development pool only, a holdout reading is owed; the row stays open.

# LX-16 C, C++ and C# dependency census

Lane brief: issue #331 under the lane protocol (#11). Rulings D1 to D6 are the owner's, final for this lane.
This reading reads the development pool only. No holdout was opened; a holdout reading is owed.

## 1. Count (committed before any reader code)

### Corpus

Pins: [`calibration/oracles/deps-cfamily/pins.json`](../../../../calibration/oracles/deps-cfamily/pins.json).
Three C subjects and two C# subjects are `calibration/corpus.yaml`'s; the third C++ subject follows ruling D3 by
the rule written into the pins file before any count: candidates google/leveldb, uxlfoundation/oneTBB,
facebook/folly, taskflow/taskflow in that order, first with at least 300 tracked C++ files, named in no committed
reading, pinned at its newest version tag. leveldb 1.23 has 131 files and failed; oneTBB v2023.2.0 (709 files) was
taken. The clones live in a scratch directory outside the repository. The selection is every tracked regular file
with the language's `corpus.yaml` extensions (C: `.c .h`; C++: `.cpp .cc .cxx .hpp .hh .h .hxx .ipp .tcc`; C#: `.cs`).

### Instrument

A throwaway classifier under `workspace/` (never committed, decides no edge, graded by no K bar). It joins
backslash-newline splices, replaces comments with a space, tokenizes string, character (with digit separators) and
raw-string literals, and reads a directive as a logical line whose first token is `#` or `%:`. Each include site
(every `include`, `include_next`, `import` or `embed` directive) gets exactly one class, first match wins:

| Class | Meaning |
| --- | --- |
| lexer-failure | the file has an unterminated comment or literal (core rule 1) |
| raw-or-trigraph-file | the file has a raw string literal or a trigraph (rule 2) |
| has-include-file | the file uses `__has_include` or `__has_include_next` (rule 2) |
| next-import-embed | `include_next`, `import` or `embed` (rule 3) |
| conditional | an `include` inside an open `if`/`ifdef`/`ifndef` group (rule 4) |
| computed | a bare identifier operand (rule 5) |
| malformed | no operand or trailing tokens (rule 5) |
| angle | `<x>` outside groups (rule 7: unknown) |
| quoted-beside | `"x"` admitted by rule 6: no `..`, no leading `/`, every directory component a tracked directory, target a tracked regular file, byte-exact (D1) |
| quoted-other | `"x"` that rule 6 does not admit (unknown) |

**Core-decided** means a site the exact core turns into a definite edge: `quoted-beside` only. Rule 7 sites end
as unknowns and are not counted as decided. **Core-complete file**: it lexes, carries no rule 2 construct, and
every include site is `quoted-beside` (a file with no include counts). **Guard-only**: a conditional site whose
single enclosing group is the file's first directive `#ifndef M` followed by `#define M` (the L1 share).

### C (pool of 3, 1,635 files)

| Subject | Files | With include | Sites | quoted-beside | quoted-other | angle | conditional (guard-only) | malformed | Core-decided share | Core-complete files (with include) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| curl | 882 | 832 | 4,991 | 1,275 | 576 | 618 | 2,522 (326) | 0 | 25.5% | 75 (25) |
| libuv | 358 | 346 | 1,861 | 317 | 279 | 904 | 361 (93) | 0 | 17.0% | 16 (4) |
| sqlite | 395 | 373 | 1,593 | 222 | 134 | 649 | 586 (58) | 2 | 13.9% | 106 (84) |
| **pool** | **1,635** | **1,551** | **8,445** | **1,814** | **989** | **2,171** | **3,469 (477)** | **2** | **21.5%** | **197 (113)** |

No C file fails the lexer or carries a raw string, trigraph, `__has_include` or `include_next`/`import`/`embed`.
No subject tracks a compile database. Pool shares: conditional 41.1%, angle 25.7%, quoted-beside 21.5%,
quoted-other 11.7%.

### C++ (pool of 3, 1,255 files)

| Subject | Files | With include | Sites | quoted-beside | quoted-other | angle | conditional (guard-only) | has-include file | raw/trigraph file | next/import/embed | Core-decided share | Core-complete files (with include) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| json | 476 | 471 | 2,179 | 71 | 64 | 1,168 | 241 (116) | 409 | 226 | 0 | 3.3% | 9 (4) |
| fmt | 70 | 70 | 734 | 39 | 75 | 170 | 267 (34) | 183 | 0 | 0 | 5.3% | 2 (2) |
| oneTBB | 709 | 649 | 4,164 | 589 | 1,037 | 669 | 1,800 (1,260) | 61 | 0 | 8 | 14.1% | 112 (52) |
| **pool** | **1,255** | **1,190** | **7,077** | **699** | **1,176** | **2,007** | **2,308 (1,410)** | **653** | **226** | **8** | **9.9%** | **123 (58)** |

No C++ file fails the lexer. No subject tracks a compile database. Pool shares: conditional 32.6%, angle 28.4%,
quoted-other 16.6%, quoted-beside 9.9%, has-include file 9.2%, raw-string file 3.2%, next/import/embed 0.1%.

### Audit (K4)

100 sites per language drawn with `random.Random(16).sample` over the site list, classified by hand against the
source line, the enclosing `#if`/`#ifdef`/`#ifndef`/`#endif` lines found by a separate line grep, and the
existence of the beside target on disk; the raw-string and `__has_include` flags were checked with grep.

| Language | Sampled | Disagreements | Rate |
| --- | ---: | ---: | ---: |
| C | 100 | 0 | 0% |
| C++ | 100 | 0 | 0% |

Both rates are under 5 percent, so the floors are reported as points, not ranges.

### Decision gate (applied per language)

| Language | Sites (min 1,000) | Files (min 300) | Core-decided | Share | Gate |
| --- | ---: | ---: | ---: | ---: | --- |
| C | 8,445 | 1,635 | 1,814 | 21.5% | PASS: build the exact core |
| C++ | 7,077 | 1,255 | 699 | 9.9% | CEILING: build nothing |

C++ CEILING 9.9 percent. What would decide the rest: L1 include guards (1,410 guard-only sites, 19.9%; with the
core that is 29.8%), L0 standard names for angle includes (2,007 sites, 28.4%), and L2 compile-database roots for
quoted includes outside the including directory (1,176 sites, 16.6%; no C++ subject tracks a compile database,
risk R7). `__has_include` makes 653 sites' files unsupported (9.2%), nearly all in nlohmann/json and fmt
portability headers.

### C# F1 facts (count only, D4)

Same classifier family, a small C# lexer that blanks comments, strings (regular, verbatim, interpolated, raw) and
characters. It ignores `#if` regions, so a using under a false conditional counts. "Declared" means a `namespace`
block or file-scoped declaration in a tracked `.cs` file of the same subject.

| Subject | `.cs` files | Using sites | Namespace declared in one file | in several files | in no file | Alias | Static | Global | Namespaces declared | Types declared | Types in several files | ProjectReference literal / property-built | ImplicitUsings |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Newtonsoft.Json | 944 | 4,973 | 153 | 904 | 3,265 | 651 | 0 | 0 | 42 | 1,576 | 54 | 3 / 0 | none |
| Polly | 797 | 740 | 14 | 435 | 273 | 18 | 0 | 0 | 92 | 789 | 44 | 31 / 0 | enable 2, true 1 |
| serilog | 214 | 107 | 1 | 6 | 17 | 3 | 0 | 80 | 44 | 261 | 1 | 6 / 0 | enable 2 |
| **pool** | **1,955** | **5,820** | **168** | **1,345** | **3,555** | **672** | **0** | **80** | | | **99** | **40 / 0** | |

Roslyn `file_edges` per subject: not counted. The session has no .NET SDK, and the `calls` mode needs
`dotnet restore` with the network. A namespace using names no file (61.1% of using sites, chiefly `System.*`
and test frameworks) or several files (23.1%); only 2.9% name a namespace one tracked file declares. No C#
reader is built in this lane (D4).

## 2. C exact core (built because the C gate passed)

`pkg/lang/deps/c.go`, dialect `c`, kind `include`, provenance `builtin`, resolution `file`. Rules 1 to 8 of the
design note's exact core, with these conservative choices, each an `unsupported-construct` that stops the file:
a backslash separated from its new-line by white space, a carriage return outside a CRLF pair, a digit separator
(`1'000`, not a C17 token), and a `#` after a comment that spans a new-line (clang 18 reads that `#` as a
directive; the standard text does not settle it). `__has_include` keeps the file's edges and adds one file-wide
unknown. A parse error or a raw string drops every edge of the file. Admission (rule 6) is the closed set of
`validPath` names (no `.`, `..` or empty element, no leading slash, characters `A-Za-z0-9._@+~ -`), every element
a directory entry matched byte for byte, no symlink anywhere, target a regular file. The reader never infers the
dialect from a path, never runs a tool, reads nothing outside the view and stays unmeasured: a holdout reading
is owed before any admission. Unknown codes reused, with their counts on the C pool:

| Code | DecidableBy | Construct | Count |
| --- | --- | --- | ---: |
| `missing-config` | `config-file` | angle include (2,171); quoted include rule 6 does not admit (989) | 3,160 |
| `unsupported-construct` | none | include inside a conditional group (3,469); file-wide constructs (0 on the pool) | 3,469 |
| `computed-path` | none | macro operand, including a macro call such as `INC__STRINGIFY(SQLITE_C)` | 2 |
| `parse-error` | none | unterminated comment or literal, unbalanced `#if`/`#endif` | 0 |

The census classifier labeled the two macro-call sites `malformed`; the reader's rule 5 reads any identifier
operand as computed. Every other per-site class agrees: 1,814 reader edges equal the census's 1,814
quoted-beside sites.

### Oracle

`calibration/oracles/deps-cfamily` (its own module): `clang -E -w -ferror-limit=0 -x c -std=c17 -idirafter <stubs>`,
one process per file from the subject root, no `-I`. A "file not found" name gets an empty stub in a directory
outside the subject and the file runs again, so a missing header never stops the file (the `-MG` behaviour the
note asks for) and a stub, searched last, never shadows a file the compiler finds first. Line markers give each
include written in the file, its resume line and the file opened. The note's `-MM -MG -H` mode was not used: `-H`
carries no line, and K1 matches by line. Files 1,635, files stopped 0.

Clang: `Ubuntu clang version 18.1.3 (1ubuntu1)`, `Target: x86_64-pc-linux-gnu`. The pinned clang 21.0.0 vendor
build is not available on this Linux host, so every grade below is a clang 18.1.3 grade and the 21.0.0 grade is
owed. Probes before any grade, all passed on 18.1.3: P1 a missing header followed by a present one, both reported;
P2 one guarded header included twice, one distinct target; P3 `/* */ #include` and `%:include`, both directives;
P4 `#include` text inside a C++ raw string, no edge; P5 the guarded re-include is not written by the oracle.

### Bars (preregistered in issue #331; no bar, corpus or class changed after numbers)

| Bar | Instrument | Minimum | Result | Verdict |
| --- | --- | --- | --- | --- |
| K1 soundness (B2) | each core edge whose include line the oracle writes: same target | 200 edges | 1,738 graded, 0 wrong | PASS |
| K2 completeness (B1) | each complete file: oracle in-subject targets minus reader targets | 100 files | 197 files (113 with an edge, 84 without; addendum), 0 missing | PASS |
| K3 standard identity | L0 only | | not built (D2) | n/a |
| K4 floor | census, 100-site audit | 1,000 sites | 8,445 sites, 21.5%, audit 0 of 100 | PASS |
| K5 determinism (B3) | `ReadFiles` JSON across two runs and one relocated checkout | all subjects | byte-identical, 3 of 3 subjects | PASS |

K1 per subject: curl 1,204 graded of 1,275 edges, libuv 312 of 317, sqlite 222 of 222; 0 wrong in each. The 76
ungraded edges (curl 71, libuv 5) name a header clang had already opened through another header, so its
include guard skipped it and no line marker was written (risk R2); `clang -H` shows all 76 targets opened earlier
in the same translation unit. K2 per subject: curl 25 files, libuv 4, sqlite 84; 0 missing.
K2 as first graded compared only the 113 complete files that have an edge; the other 84 complete files, which
have no edge, were not compared until the 2026-12-02 addendum below. K2 cannot see a re-include clang skipped
because a guard was already set: the oracle writes no line marker for it, so such a target is neither graded
missing nor matched.

B4 (reported, not gated, D5): complete files 197 of 1,635 (12.0%) under `TrustUnmeasured("c")`; unknowns per
include site: `unsupported-construct` 41.1%, `missing-config` 37.4%, `computed-path` 0.02%; extra targets 7 of
215 reader targets in K2 files (3.3%), all among the 76 guarded re-includes above. B5: no B1 or B2 miss.

Closed admission property (rule 5 of the program): `TestCBesideAdmissionIsSubsetOfClang` builds 300 seeded
trees with names drawn from the admitted character set; the reader admitted 297 and clang 18.1.3 opened exactly
the reader's target in each; it refused 3 (a `.` or `..` element).

Commands (corpus, relocated copy and oracle output outside the repository):

    (cd calibration/oracles/deps-cfamily && go run . -subject <corpus>/<name> -files <list> -stubs <scratch>/stubs/<name>) > <oracle>/<name>.json
    LX16_C_READING=1 LX16_CORPUS=<corpus> LX16_RELOCATED=<copy> LX16_ORACLE=<oracle> go test ./pkg/lang/deps -run TestCIncludeReading -v
    LX16_CLANG_PROPERTY=1 go test ./pkg/lang/deps -run TestCBesideAdmissionIsSubsetOfClang -v

### Addendum 2026-12-02 (round 2, after review; instrument changes after numbers)

Two reader changes and one grading change, each after the first numbers, so this is an addendum and no bar moved.

- Reader: any NUL byte makes the file `unsupported-construct`, incomplete. Clang 18.1.3 and GCC 13.3 drop NUL with
  a warning (`null character ignored`) and still open `b.h` for both `NUL#include "b.h"` and `#NUL include "b.h"`;
  the first reader read both complete with no edge.
- Reader: a non-ASCII byte as the first non-blank byte of a line makes the file `unsupported-construct`,
  incomplete. Real runs: clang 18.1.3 warns `treating Unicode character as whitespace` for U+00A0, yet
  neither it nor GCC 13.3 reads `U+00A0 #include "b.h"` as a directive (no dependency on `b.h`); the same holds
  for U+2003. The rule is conservative across compiler versions rather than a correction for 18.1.3.
- K2 now grades every complete file. For a complete file with no edge the oracle must open no in-subject file.
- Re-run on the same pins, oracle regenerated with clang 18.1.3: every number in sections 1 and 2 is unchanged
  (no pool file has a NUL or a non-ASCII line start). K2: 197 complete files (curl 75, libuv 16, sqlite 106),
  113 with an edge and 84 without, 0 missing. K1 1,738 graded, 0 wrong. K5 byte-identical, 3 of 3.

## 3. What stays open

- Holdout: not run; a holdout reading is owed before `c` can be admitted.
- The clang 21.0.0 vendor-build grade of K1, K2 and the probes.
- C#: Roslyn `file_edges` per subject (no .NET SDK in this session). The census row's verdict line waits for it.
- C++: CEILING; L1 guards, L0 standard names and L2 compile databases decide the rest.
- D1's toolchain statement lives in the reader's doc comment (`pkg/lang/deps/c.go`), this reading and the change note.
  The result types carry no caveat field, and this lane may not add one.
