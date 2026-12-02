LX-16 reading in progress: count committed, gate C PASS (21.5 percent), C++ CEILING (9.9 percent), C# count only; development pool only, a holdout reading is owed.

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
