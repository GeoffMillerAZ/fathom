**The runtime and ordinary-build reader completes 175 of 1,391 development files. B1–B3 pass in both native contexts.**

# GOD-3a · Go runtime blocker census

The three public GOD-0 development pins select 1,391 Go files. Native
Go 1.27.4 supplies truth for 1,339 in each cgo context. The runtime-only
baseline starts at 23 complete files. Ordinary builds and imported
packages exclude test companions by construction.

| Subject | Selected | Runtime baseline | Ordinary builds |
|---|---:|---:|---:|
| cli | 737 | 13 | 104 |
| cobra | 36 | 0 | 0 |
| prometheus | 618 | 10 | 71 |
| **Total** | **1,391** | **23** | **175** |

The ordinary-build lever gains 152 complete files (10.93 percentage
points), with zero lost. The pin and both native contexts agree. The
reader repeated in place and in a physically distinct checkout for B3.
B1 and B2 have zero missing, wrong, inconclusive or external-as-local
bindings among graded complete files. B4 counts 0 extras across 12,580
comparable edges. The complete-file share is 12.58%. No complete file
lacks native truth or has a different complete result between contexts.

The baseline showed test companion filenames on 1,275 incomplete
files and unpinned imports on 1,032. The test-companion blocker was the
sole remaining construct on 152 ordinary files. External archive
identity needs its own proof and remains unpinned here.

Go remains unmeasured. This reading uses only the development pins.
GOD-M1 owns both-pool admission.
