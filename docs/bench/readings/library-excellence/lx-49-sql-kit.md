LX-49 verdict: OPEN (count taken, build in progress)

# LX-49 relationship rows and the SQL kit

## 1. Count before build (C1 to C6)

Taken before any product code, on main at 3796c709, with `fathom-lang extract -in-process` and
`fathom-lang deps` (default flags, no `-trust-unmeasured`) over every tracked `.go`, `.py`/`.pyi` and
`.ts`/`.tsx`/`.mts`/`.cts` file of each pinned Go, Python and TypeScript subject in
`calibration/corpus.yaml` and `calibration/corpus.d/{go,python,typescript}.yaml`, cloned at its pinned
SHA in a scratch directory outside the tree. Every listed file was read: no file without a result, no skip.
C1 and C2 are JSON proxies (B7 checks them against the built positions).

- C1 binding: references (no `strategy`, not `docker.base_image`) whose `to` equals one or more same-file
  symbols' `key` or `name`; numerator: exactly one symbol. The numerator equals the count with a
  non-empty `to_key` in every subject.
- C2 caller: references with a non-empty `from`. Go, Python and TypeScript are code dialects (no
  `DocResult`), so the caller is its node and all bind (E2b). The key-unique share is the share a
  join on `from` = `key` would get right: R1's size.
- C3 span: symbols with `end_line >= line > 0`.
- C4: files with a repeated `(path, key)`, over files read.
- C5: files with `incomplete` false and no skip. A reader report, not completeness.
- C6: deps files with `complete`. Five TypeScript paths (`[...slug]`, `(doc)`) are refused by `deps`
  as input and count as not complete.

| subject | files read | C1 binding | C2 caller | C3 span | C4 dup-key files | C5 no failure, no skip | C6 deps complete |
|---|---|---|---|---|---|---|---|
| go/cli | 737 | 1791/1791 = 100.0% | 33202/33202 = 100.0% (key-unique 33202/33202 = 100.0%) | 9158/9158 = 100.0% | 0/737 = 0.0% | 737/737 = 100.0% | 0/737 = 0.0% |
| go/cobra | 36 | 455/455 = 100.0% | 3165/3165 = 100.0% (key-unique 3165/3165 = 100.0%) | 775/775 = 100.0% | 0/36 = 0.0% | 36/36 = 100.0% | 0/36 = 0.0% |
| go/prometheus | 618 | 3000/3000 = 100.0% | 58724/58724 = 100.0% (key-unique 58712/58724 = 100.0%) | 15833/15833 = 100.0% | 4/618 = 0.6% | 618/618 = 100.0% | 0/618 = 0.0% |
| python/django | 2820 | 3179/3869 = 82.2% | 126655/126655 = 100.0% (key-unique 124386/126655 = 98.2%) | 61735/61735 = 100.0% | 290/2820 = 10.3% | 2820/2820 = 100.0% | 795/2820 = 28.2% |
| python/fastapi | 1175 | 595/611 = 97.4% | 10910/10910 = 100.0% (key-unique 10726/10910 = 98.3%) | 9705/9705 = 100.0% | 44/1175 = 3.7% | 1175/1175 = 100.0% | 216/1175 = 18.4% |
| python/flask | 83 | 102/113 = 90.3% | 3290/3290 = 100.0% (key-unique 2884/3290 = 87.7%) | 2009/2009 = 100.0% | 25/83 = 30.1% | 83/83 = 100.0% | 3/83 = 3.6% |
| typescript/blueprint | 979 | 2654/2842 = 93.4% | 30836/30836 = 100.0% (key-unique 30610/30836 = 99.3%) | 12523/12523 = 100.0% | 38/979 = 3.9% | 979/979 = 100.0% | 3/979 = 0.3% |
| typescript/fp-ts | 271 | 1426/1694 = 84.2% | 16202/16202 = 100.0% (key-unique 15048/16202 = 92.9%) | 9676/9676 = 100.0% | 91/271 = 33.6% | 271/271 = 100.0% | 0/271 = 0.0% |
| typescript/headlessui | 364 | 1168/1327 = 88.0% | 17316/17316 = 100.0% (key-unique 16175/17316 = 93.4%) | 4303/4303 = 100.0% | 27/364 = 7.4% | 364/364 = 100.0% | 3/364 = 0.8% |
| typescript/nest | 1673 | 456/490 = 93.1% | 31668/31668 = 100.0% (key-unique 31148/31668 = 98.4%) | 15695/15695 = 100.0% | 63/1673 = 3.8% | 1673/1673 = 100.0% | 501/1673 = 29.9% |
| typescript/react-bootstrap | 266 | 101/103 = 98.1% | 6509/6509 = 100.0% (key-unique 6479/6509 = 99.5%) | 2078/2078 = 100.0% | 2/266 = 0.8% | 266/266 = 100.0% | 0/266 = 0.0% |
| typescript/rxjs | 759 | 555/592 = 93.8% | 40019/40019 = 100.0% (key-unique 38914/40019 = 97.2%) | 8824/8824 = 100.0% | 126/759 = 16.6% | 759/759 = 100.0% | 265/759 = 34.9% |
| typescript/typeorm | 3316 | 336/345 = 97.4% | 54457/54457 = 100.0% (key-unique 53729/54457 = 98.7%) | 23890/23890 = 100.0% | 61/3316 = 1.8% | 3316/3316 = 100.0% | 1/3316 = 0.0% |
| typescript/zod | 404 | 678/761 = 89.1% | 20363/20363 = 100.0% (key-unique 18704/20363 = 91.9%) | 7767/7767 = 100.0% | 67/404 = 16.6% | 404/404 = 100.0% | 0/404 = 0.0% |
| **go** | 1391 | 5246/5246 = 100.0% | 95091/95091 = 100.0% (key-unique 95079/95091 = 100.0%) | 25766/25766 = 100.0% | 4/1391 = 0.3% | 1391/1391 = 100.0% | 0/1391 = 0.0% |
| **python** | 4078 | 3876/4593 = 84.4% | 140855/140855 = 100.0% (key-unique 137996/140855 = 98.0%) | 73449/73449 = 100.0% | 359/4078 = 8.8% | 4078/4078 = 100.0% | 1014/4078 = 24.9% |
| **typescript** | 8032 | 7374/8154 = 90.4% | 217370/217370 = 100.0% (key-unique 210807/217370 = 97.0%) | 84756/84756 = 100.0% | 475/8032 = 5.9% | 8032/8032 = 100.0% | 773/8032 = 9.6% |

Totals: Go 1,391 files, 95,091 references, 8 symbols in 4 files share a key; Python 4,078 files,
140,855 references, 6,672 same-key symbols; TypeScript 8,032 files, 217,370 references, 5,144 same-key
symbols. Go's deps reader is unmeasured (`unmeasured-reader` on all 1,391 files), so no Go file is
complete without the opt-in. Leading unknowns: Go `unsupported-construct` 20,525; Python
`missing-config` 7,419, `dynamic-import` 6,129; TypeScript `unresolved-alias` 8,296,
`unsupported-construct` 7,287.

C6 over the three languages: 1,787 / 13,501 = 13.2 %.

### Decision at the floor (T18-R6: under 20 percent goes to the architect)

- Q9 (C1 84.4 % to 100 %), Q10 (C2 100 %), Q11 (C3 100 %): above the floor. Built in this lane.
- Q8, Q12, Q13 read rows only, have no gating count, and C5 sets their baseline (100 % on every
  subject). Built in this lane.
- Q1 to Q7 are gated by C6: 13.2 % over the three languages, Go 0 %, TypeScript 9.6 %, Python 24.9 %.
  Under the floor: not built. They go to the architect for a ruling (ceiling or a per-language
  claim on Python alone). E6 rules b to e serve only Q1 to Q7 and wait with them.
- C7 and C8 (fileclass, fingerprints) are not countable: LX-44 and LX-54 are not on main.
