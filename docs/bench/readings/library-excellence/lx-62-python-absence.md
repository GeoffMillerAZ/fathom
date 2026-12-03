LX-62 count: C2 decides 2,317 of 3,081 `missing-config` records (floor 617, met); C3 decides 55 of 550 from-list records (floor 110, missed). Build E1 to E6; E7 is a CEILING at 55 of 550.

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
nested `.git` entry, non-ASCII stem, invalid tree path, unreadable directory or read limit. The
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

Records blocked by exactly one form: directory stem 237, `.py` stem 44. No record was blocked by a
case variant, symlink, `.pth`, Git link, non-ASCII stem, skipped path or read limit, because none
exists on these views. Over-blocking proper, a blocked record whose name CPython 3.13.18 (local, not the 3.13.17 pin)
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

## Commands

    FATHOM_DEP_PYTHON_ABSENCE=<scratch>/subjects \
    FATHOM_DEP_PYTHON_ABSENCE_PYTHON=<cpython 3.13 interpreter> \
      go test ./pkg/lang/deps -run TestPythonAbsenceCensus -v -count=1

Subjects are cloned at their pins into a scratch directory outside the repository tree.
