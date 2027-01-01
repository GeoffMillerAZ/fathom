LX-62 remains open. B2, B3 and B4 pass, with all eight Linux and Darwin suffix lists measured.
B1, the holdout half of B6 and B7 still need independent grading. E7 remains below its build threshold.

In the original census C2 decides 2,317 of 3,081 `missing-config` records (floor 617, met); C3 decides 55 of 550 from-list records (floor 110, missed). Built E1 to E6 only.

## Count (C2, C3, C4, R3, R9, R10)

Subjects: the three pinned subjects of `calibration/oracles/deps-python/pins.json` (FastAPI
`864b569cf8453654fc3bc2c64108c0f644e2918c`, Flask `22d924701a6ae2e4cd01e9a15bbaf3946094af65`,
attrs `c8bb9bfaa2843e7844b5bb13bed4370b51feec4f`), each a clean checkout at its pin in a scratch
directory outside the repository. Selection: every tracked regular `.py` file (1,314 files). The
shipped reader (main at the lane's base) reads them over the product view, `os.OpenRoot(dir).FS()`,
the view `fathom-lang deps` builds, so untracked and ignored entries count. The census then applies
a reference form of E1 to E4 written in the test, independent of the reader's absence code, and a
reference E7 site classifier built on the reader's existing binding helpers.

The rerun reproduces the note's totals: 3,081 `missing-config` records and 550 from-list records.
One set of totals applies; both floors stay at 20 percent rounded up.

### C2: E1 to E4 on the product view

| Subject | Files | `missing-config` records | Pass E1 | Decided (no E2 to E4 blocker) |
|---|---:|---:|---:|---:|
| FastAPI | 1,175 | 2,132 | 1,989 | 1,848 |
| Flask | 83 | 681 | 497 | 319 |
| attrs | 56 | 268 | 236 | 150 |
| Total | 1,314 | 3,081 | 2,722 | **2,317** (75.2%) |

Floor: 617 of 3,081. Met. The 359 records that fail E1 are relative operands or redacted raws.

Global blockers (E3, E4, E2c) found on the three product views: none. No `.pth` file, symlink,
nested `.git` entry, archive file (`.zip`, `.egg`, `.whl`, `.pyz`, `.pyzw`), root `__init__` with a
suffix in L, non-ASCII stem, invalid tree path, unreadable directory or read limit. The
view root's own `.git` directory is VCS metadata and is not walked (see Decisions applied).

Closures unlocked (forward closure over resolved file edges from each selected file; a closure is
tree-complete when every reached file is selected and carries no unknown other than a decided record):

| Population | Tree-complete closures of 1,314 |
|---|---:|
| Baseline (`complete`) | 116 |
| With C2 decided records as `outside-tree` | 176 (+60) |
| With E7 decided records alone | 116 (+0) |
| With both | 176 (+60) |

The +60 reaches the C1 upper bound: on these pins E2 to E4 block nothing the F30-R3 predicate passes.

### C3: E7 from-list sites

550 records are from-list `dynamic-import` records (the reader's from-list gap, raw redacted), out of
988 `dynamic-import` records. A record is decided when every from-list site on its line is decided
by E7 and the line holds no star import.

| Subject | From-list records | E7-decided records |
|---|---:|---:|
| FastAPI | 447 | 55 |
| Flask | 84 | 0 |
| attrs | 19 | 0 |
| Total | 550 | **55** (10.0%) |

Floor: 110 of 550. **Missed.** E7 is a ceiling at 55 and is not built in this lane.

Sites (one `from P import N` operand each) by E7 outcome, all three subjects:

| Class | Sites |
|---|---:|
| Decided by E7 | 95 |
| Declared site (proof path already owns it; its record is an attribution gap) | 581 |
| Multiple roots (a `src` or file-directory candidate also binds P) | 106 |
| `__path__` token in P's `__init__.py` | 110 |
| Relative operand (outside E1 and E7's root binding) | 79 |
| Child of P blocked by E2 (N is a tree child) | 51 |
| Namespace package (no regular `__init__.py`) | 4 |
| Other binding gap on a regular package | 2 |
| Star or unmatched line | 1 |

Flask and attrs use a `src` layout, so every absolute from-list site there has two roots. FastAPI's
95 decided sites sit on 55 record lines. Closures unlocked by E7 alone: 0.

### C4 (estimate)

118 distinct names are decided. 60 of them are in `sys.stdlib_module_names` of CPython 3.13.18 on
linux (one interpreter; an estimate, not S). L1 is not in this lane.

### R3: cost of each over-blocking form

Records blocked by exactly one form, all three pins (Round 2 rerun, unchanged):

| Form | Entries on the three views | Records blocked by this form alone |
|---|---:|---:|
| Directory stem | n/a | 237 |
| `.py` stem | n/a | 44 |
| `.zip` archive (any stem, refuses every name) | 0 | 0 |
| `.egg` archive file | 0 | 0 |
| `.whl` archive | 0 | 0 |
| `.pyz` archive | 0 | 0 |
| `.pyzw` archive | 0 | 0 |
| Root `__init__` with a suffix in L (refuses every name) | 0 | 0 |
| `__main__`, `__mp_main__` (never proven) | n/a | 0 |

No record was blocked by a case variant, symlink, `.pth`, Git link, non-ASCII stem, skipped path or
read limit, because none exists on these views. A global form present on a view would block every
E1 record of that subject (FastAPI 1,989, Flask 497, attrs 236). Over-blocking proper, a blocked record whose name CPython 3.13.18 (local, not the 3.13.17 pin)
`PathFinder.find_spec(N, [d])` finds for no directory `d` of the view: **0** records. Every blocked
name is a real view candidate (a regular or namespace package, or a module).

### R9: `vars` and `__dict__`

Of the 55 E7-decided records, 0 sit under an `__init__.py` that holds `vars` or `__dict__`. Adding
both tokens would refuse 0 of them. Not added.

### R10: dynamic-import units

The census counts 988 `dynamic-import` records (distinct file, line, code and raw after the
reader's own compaction). `dep-m2.md` reports 1,490 over 10,905 evidence units, a different unit
(sites before compaction across its evidence classes). The 550 from-list records are a subset of the 988.

### Decision at the floor

C2 at its floor and C3 under its floor: build E1 to E6. E7 is a ceiling at 55 of 550 decided records
(floor 110).

## Build (E1 to E6)

`pkg/lang/deps/python_absence.go` holds the predicate; `python_paths.go` calls it for an absolute
operand before any lookup. One inventory per `ReadFile` or `ReadFiles` call (beside the existing
TypeScript package inventory on the same per-call view, in memory, never retained) walks the whole
view once with the existing bounds: 4,096 entries per directory, 131,072 in all.

- E1: the first segment of an absolute operand, `pythonIdentifier`, not `pythonReservedDeclaration`.
- E1 also never proves `__main__` or `__mp_main__`: they name the script the interpreter runs, which
  may be a tree file (Round 2).
- E2: a directory, or an entry whose last suffix (ASCII-folded) is in L, blocks its folded stem.
  L = `.py`, `.pyc`, `.so` (the last suffix of every measured Linux and Darwin
  `all_suffixes()` entry) plus `.pyd`, `.pyw` (Windows, from source) and
  `.fwork`. An `.egg` directory is walked like any directory.
- E2c, E3, E4: any non-ASCII stem, symlink, `.git` entry below the root, `.pth` entry, archive file
  whose last suffix is `.zip`, `.egg`, `.whl`, `.pyz` or `.pyzw` (whatever its stem: zipimport serves
  any name from it), root `__init__` with a suffix in L (the tree is then a package importable under
  its own directory's name, which the view does not carry), path the view cannot carry, unlisted
  directory, entry whose info fails, cancellation or limit refuses every name.
- E6: `Unknown{Code: outside-tree, Raw: N, Line, DecidableBy: [lockfile, toolchain]}`, no edge,
  `complete` stays false. A blocked name keeps `missing-config` and its unresolved edge.

After the build the census reads 2,317 `outside-tree` and 764 `missing-config` records on the three
pins. Every `outside-tree` record is decided by the census's independent reference predicate
(asserted). `complete` is unchanged at 116 closures; the +60 tree-complete closures arrive only when
LX-40d classes `outside-tree` as unable to name a tree file. Census wall time is unchanged within
noise (12.3 s before, 11.8 s after, all three subjects).

## Bars

| Bar | Minimum | Measured | Result |
|---|---|---|---|
| B1 holdout | 2 subjects, 300 records each | not run | OWED |
| B2 blockers | 3 fixtures per form | 90 fixtures over 30 forms (directory, 12 suffix forms including `.pyw`, symlink, Git link, `.pth`, `.zip`, `.egg`, `.whl`, `.pyz` and `.pyzw` archives whose stem differs from the name, root `__init__`, case variant, non-ASCII stem, unreadable directory, unreadable entry, skipped path, read limit, archive link, root initializer link), 90 blocked | PASS |
| B3 property | 10,000 views, 1,000 claims | 10,000 views (seed PCG 62/396, depth up to 4, case variants, real archives holding a name their stem does not carry), 2,941 claim `Outside(N)`, 0 contradicted by `PathFinder.find_spec(N, [entry])` over every view directory and archive file, on linux 3.11.18, 3.12.13, 3.13.18 and 3.14.6 (original Linux run). The Darwin replay below found 3,076 claims and zero contradictions per interpreter | PASS |
| B4 suffix superset | 8 lists (2 platforms x 4 versions) | Linux and Darwin each covered 3.11.18, 3.12.13, 3.13.18 and 3.14.6. Every suffix ends in a member of L | PASS (8 of 8) |
| B5 stdlib S | L1 only | not in this lane | n/a |
| B6 E7 | 100 holdout sites; 3 fixtures per refusal | E7 not built. Fixture half: 25 refusal fixtures (namespace, `__path__` token, case variant, incomplete directory, multiple roots, 3 each; child of each of 10 forms) keep their gap, including `__path__.append("vendor")` with `vendor/name.py`. Holdout half not run | fixture half PASS (vacuous while E7 is unbuilt); holdout OWED |
| B7 closure | 30 holdout closures | not run | OWED |

A mutation that stops directories blocking their stem made B3 report 359 contradicted claims on
3.13.18 (Round 1 generator). A mutation that stops archive files refusing every name makes the Round 2
generator report 21 contradicted claims on 3.13.18 (archives found by zipimport). The property grades
the reader.

The original Linux run used these local builds. The 3.13.17 pin remains separate.

| Version | Source | sha256 |
|---|---|---|
| 3.11.18 | distribution package | `ca969be9adfbddc0a593745da84da0348a4c2baf849daae18806a344708934c4` |
| 3.12.13 | python-build-standalone via uv, scratch | `7d43f6e86a6c6dd12005ec77eb2055f1be3f1bb3adedf8afe0a87973fa7371ce` |
| 3.13.18 | distribution package | `dc9c6efba6e3583b8a2570140928b5278d8d39858dfcfe3792ca39daba7e045f` |
| 3.14.6 | python-build-standalone via uv, scratch | `f14781fc2d1dc0906fde82448c806981a6d978aa71591ed70fca0880225b174c` |

## Darwin arm64 replay on 2027-01-01

The replay used [python-build-standalone releases](https://github.com/astral-sh/python-build-standalone/releases)
with asset names `cpython-<version>+<build>-aarch64-apple-darwin-install_only.tar.gz`.

| Version | Build | Archive SHA-256 | Executable SHA-256 |
|---|---|---|---|
| 3.11.18 | 20261215 | `d9fcb9ccd4e3bc66bc775bdf595789bc5bd1a12716d2742a0f071e7f8502446f` | `4b7131b7f8f122b7a046573216a986caccc0062510bcc64852a51a04d00cc936` |
| 3.12.13 | 20260804 | `30f8ac8fc03967ff58d4a32e4882b1f3732e703db404bc1d9c52e22faa7a5dd3` | `e1d1f0806c2e8c6eb736fe79cdff4f78879785543fd155667b7f68ccd513365d` |
| 3.13.18 | 20261215 | `181427362c2020b901e316118aecf7f1c8960a5cba34981c597e2dde35b01793` | `694226b79b8875ec1be0a4ad184a959865bfea6cb74cf6b46c3fac4ffc7fe3dc` |
| 3.14.6 | 20260804 | `a39d12dc9b2ce468e368f8a868e4eec0f8723e37935c1fadad7c4b8e07d3f74a` | `b80a370afd7cd96523dadd59703279303566dd4e8f7c5d5f8a617b7f540fa54d` |

Each interpreter returned five suffixes. Each graded 10,000 generated views at seed PCG 62/396.
Of those views, 3,076 claimed absence with zero contradictions and 5,560 made no claim despite
having no native spec. The offline test requires all eight measured lists. The native test
also compares each matching interpreter's ordered list with its recorded list.

The same three public pins still contain 1,314 tracked Python files. On the reader at `0a2693317`,
548 records read `missing-config` and 2,319 read `outside-tree`. C2 independently accounts for
2,317 of 2,867 records (floor 574). LP2-90 accounts for the other two outside-tree records.
For `fastapi/encoders.py:16` and `fastapi/types.py:1`, all four interpreters found the standard
`types` module with the project root first on the isolated search path. With only the sibling
directory, `PathFinder` found `fastapi/types.py`. The census still counts both as blocked for C2.

C3 decides 74 of 551 records (171 sites, floor 111 records). Tree-complete closures in the
census model read 110 at baseline, 148 with C2, 110 with C3 and 148 with both. C4 estimates
60 standard names among 118 distinct decided names on CPython 3.13.18. R3 and R9 each found
zero cases. These results describe the development subjects only.

## Trust boundary

Claimed: for a search rooted at a view directory or at an archive file of the view, no file,
directory, symlink, archive or `.pth` entry in the view supplies N to the path finder. Not covered:
an archive placed on `sys.path` (or `PYTHONPATH`, or run as `python app.<suffix>`) under a suffix
other than `.zip`, `.egg`, `.whl`, `.pyz` or `.pyzw`; a search rooted at the view's parent directory
other than through a root `__init__` with a suffix in L (a root namespace package is not refused);
runtime mutation of `sys.modules`, `sys.meta_path`, `sys.path_hooks` or `sys.path` outside the view;
providers outside the view; which interpreter or platform runs the code.

## Round 2

| Item | Commit | Test |
|---|---|---|
| 1 Archive files refuse every name | `fix(deps): refuse every Python name when the view holds an archive file` | `TestPythonAbsenceArchiveRefusesEveryName`, B2 archive forms, B3 archives |
| 2 `__main__`, `__mp_main__` never proven | `fix(deps): never prove __main__ or __mp_main__ outside the tree` | `TestPythonAbsenceMainModule` |
| 3 `.pyw` in L | `fix(deps): add .pyw to the Python absence suffix list` | B2 `suffix .pyw` (3 fixtures) |
| 4 Root `__init__` refuses every name | `fix(deps): refuse every Python name when the view root is a package` | `TestPythonAbsenceRootInitRefusesEveryName`, B2 `root __init__` |
| 5 Suffix comment names what was measured | `docs(deps): say which Python suffix lists LX-62 measured` | `TestPythonAbsenceSuffixSuperset` |

The census, B2 and B3 were rerun after the five items. Census totals are unchanged (2,317 decided,
55 E7-decided, closures 116 to 176); B2 grew to 84 fixtures; B3 claims fell from 4,412 to 2,941
because generated archives now refuse their views. The first line is unchanged.

## Decisions applied

- D1: `outside-tree` (already a closed code since LX-64); no code added. Its place in the stopper
  class table is LX-40d's.
- D2: the whole view. The view root's own `.git` directory (or worktree `.git` file) is VCS metadata:
  not walked and not covered as a search root. Any other `.git` entry is a Git link and refuses
  every name.
- D3: met (LX-61 and LX-63 on main); counted first, then built.
- D4: moot; E7 is not built.
- D5: no holdout named or fetched. B1, B6's holdout half and B7 are owed.
- Raw is N, the top-level name, as E6 states, not the whole operand.

## Owed and not done

- B1, B6 holdout half, B7: need two holdout subjects pinned before grading (D5).
- Windows is not pinned. `.pyw` and `.pyd` are in L from source. Formal `pins.json` entries with source digests for
  3.11, 3.12 and 3.14 are not written; this reading records the executables used.
- E7 remains below the floor in both readings. 581 sites are declared-site attribution gaps and 106
  have two roots (`src` layouts); those, not E7, hold the from-list population.
- L1 (stdlib `runtime`) and L2: not in this lane. C4 estimate above.
- `hasImportCandidate` stays; its retirement needs the property test the note names.

## Commands

    FATHOM_DEP_PYTHON_ABSENCE=<scratch>/subjects \
    FATHOM_DEP_PYTHON_ABSENCE_PYTHON=<cpython 3.13 interpreter> \
      go test -race ./pkg/lang/deps -run TestPythonAbsenceCensus -v -count=1
    FATHOM_DEP_PYTHON_ABSENCE_ORACLES=<py3.11>:<py3.12>:<py3.13>:<py3.14> \
      go test -race ./pkg/lang/deps -run 'TestPythonAbsence' -v -count=1

Subjects are cloned at their pins into a scratch directory outside the repository tree.
