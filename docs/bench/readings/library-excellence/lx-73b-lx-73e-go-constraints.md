# LX-73b and LX-73e · Go build-constraint ceilings

LX-73b verdict: CEILING

LX-73e verdict: CEILING

Go selected all 13 predicted LX-73b completions, below the 100-file floor.
The LX-73e projection changed zero of 8,078 forward closure completion
states. The 830 direct boundary gains inform LX-73g, which uses the
existing `complete_kinds` field. F111 and F112 close both standalone rows.

Baseline `1bf88866eb95b057181aafc51c8f4aa864b4ef93`. The nine registered development pins supplied
8,078 files. Go 1.27.4 listed each explicit directory in the nearest
tracked module, with `GOWORK=off` and readonly modules. The ten arms
were Darwin arm64 and amd64, Linux arm64 and amd64, and Windows amd64,
each with cgo off and on. A diagnostic root-only pass exposed nested
module omissions. The module-aware replay supplies the counts here.

| Population | Files | S3 completions | S3 completions selected by Go | C3(a) wrong | C3(b) wrong |
|---|---:|---:|---:|---:|---:|
| F96 two | 1,293 | 0 | 0 | 0 | 0 |
| GOD-8 seven | 6,785 | 13 | 13 | 0 | 0 |
| Pooled | 8,078 | 13 | 13 | 0 | 0 |

## C1 Sibling stoppers

The test-only observer matched the public SDK result. It attributed
stoppers by their full tuple. If another emission produced the same
tuple, the projection retained it.

| Cause | Unknowns | Files | Files stopped only by this cause |
|---|---:|---:|---:|
| same-clause-constraint-comment | 51,299 | 2,763 | 287 |
| same-clause-target-name+constraint-comment | 3,553 | 1,190 | 22 |
| same-clause-target-name | 3,050 | 961 | 28 |
| other-clause-conditional | 581 | 379 | 13 |
| native-companion | 82 | 31 | 4 |
| other-clause-unconditional | 102 | 22 | 0 |
| read-or-parse | 92 | 13 | 0 |
| same-clause-constraint-comment+import-C | 8 | 8 | 0 |

## C2 Stoppers in the reading file

| Combined or sole cause | Files |
|---|---:|
| own-constraint-comment_files | 1,532 |
| own-constraint-comment_sole | 54 |
| own-target-name_files | 382 |
| own-target-name_sole | 10 |
| sibling_and_own-constraint-comment+own-target-name_only | 127 |
| sibling_and_own-constraint-comment_only | 891 |
| sibling_and_own-target-name_only | 165 |

| Other directive | Unknowns | Files | Files stopped only by this directive |
|---|---:|---:|---:|
| `embed` | 43 | 18 | 10 |
| `fix` | 8 | 3 | 2 |
| `generate` | 82 | 65 | 24 |
| `noinline` | 5 | 2 | 1 |

## C3 Native comparison

C3(a) checked 130 selected reading pairs
and required 250 sibling instances. C3(b) checked
572,691 emitted sibling instances across
68,573 selected reading pairs.

Package errors accounted for 317
directory-arm entries. Go reported 0
`InvalidGoFiles` entries. 0
file-arm pairs had no native directory entry, and
643 file-arm pairs had an errored
native package. These pairs supplied no pass evidence.

Files selected in no usable arm.

| Class | Files |
|---|---:|
| external-test | 400 |
| ignored-in-every-error-free-arm | 381 |
| no-error-free-native-entry | 19 |

Sibling targets ignored in all ten arms by source-test combination.

| Class | Files |
|---|---:|
| constraint-comment | 312 |
| target-name | 29 |
| target-name+constraint-comment | 35 |

Sibling targets ignored in every usable arm by source-test combination.

| Class | Files |
|---|---:|
| constraint-comment | 313 |
| target-name | 29 |
| target-name+constraint-comment | 35 |

## C4 File-name target names

The pinned Go source lists 18 operating-system names and
24 architecture names.

| Reader list | Names | Missing Go names | Extra names |
|---|---:|---|---|
| `goTargets` | 42 | None | None |
| `rollupTargets` | 42 | None | None |

## C5 Same-clause sizing

The direct boundary comparison evaluated one scope-only completeness
control per registered file. It moved 830
verdicts from unverified to clean after clearing the same-clause
conditional stoppers. The receipt identifies affected files by digest.

The dependency closure followed the graph's default import, embed and
build-input kinds. The projected graph followed hypothetical same-clause
sibling arcs. Of 8,078 starts, it moved
0 to complete and
0 to stopped. The exact closure walk checked
the fast reachability count on both graphs.

C3 found zero wrong sibling instances. The standalone LX-73b build
required at least 100 newly complete files selected in a native arm.
F112 closes the marked-edge approach after the closure projection found
zero completion gains.
