**The Go reader reaches 638 of 1,391 complete files with archive
pins and the exact internal-test lever. Both native contexts pass B1–B3.**

# GOD-3 · Go dependency blocker census

The public pins select 1,391 written Go files. Go 1.27.4 supplies
native truth for 1,339 in each context. GOD-3a measured the runtime and
ordinary-build reader at 175 complete files. The archive pin candidate
raises that total to 438. The internal-test lever adds a further 200
files, a gain of 14.38 percentage points with zero losses.

| Subject | Selected | GOD-3a | Archive pins | Internal tests | Internal-test gain |
|---|---:|---:|---:|---:|---:|
| cli | 737 | 104 | 245 | 336 | 91 |
| cobra | 36 | 0 | 0 | 0 | 0 |
| prometheus | 618 | 71 | 193 | 302 | 109 |
| **Total** | **1,391** | **175** | **438** | **638** | **200** |

An ordinary Go file in the same package establishes the internal-test
context. The reader includes ordinary and same-package test companions
with admitted build conditions. Go can treat a package clause ending
in `_test` as external and ignores files in package `documentation`.
Those clauses keep an unknown and contribute no internal build inputs.
Unsupported conditional variants remain disclosed. Ordinary builds skip test
companions, and a directory containing only tests is unavailable as a
local import target.

| Unknown code | Archive baseline files | After internal-test lever |
|---|---:|---:|
| unsupported-construct | 937 | 729 |
| external-unpinned | 50 | 50 |
| unresolved-alias | 40 | 40 |
| unbounded-glob | 1 | 1 |

A file can contribute to several rows. Of the 953 incomplete archive
baseline files, 867 contain only `unsupported-construct`. The remaining
753 incomplete files include 684 with conditional or unsupported Go
companions and 482 with platform companion names. These overlapping
counts identify constraints carrying toolchain and configuration
evidence. The first bundle carries the exact internal-test lever.

Both native contexts report zero missing, wrong, inconclusive or
external-as-local bindings among complete files. All complete files
have truth and no complete file has a context disagreement. B4 reports
zero extras over 12,580 comparable edges at the archive baseline and
over 14,151 after the lever in each context. Complete-file share is
45.87%. Repeated reads and the relocated checkout match byte for byte.

The pinned public development replay pairs the published GOD-2b
reader with the internal-test reader. Go admission still depends on the
separate GOD-M1 reading.

Read an internal test with `fathom-lang deps -trust-unmeasured go path/to/package_test.go`.
The build-input edges name its ordinary and same-package test companions.
