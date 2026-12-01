Verdict: READY. Both pools collected native truth and the rehearsal proved publication and stage isolation.

# GOD-0 · Go dependency admission preregistration

LX-13 measures Go against the COV-M3 native oracle and ADR-114's bars. ADR-117
records the proposed reading's toolchain-supplied package identity. This row
preregisters and rehearses the instrument before the dependency reader changes.

## Pools and pins

- Development uses all 1,391 files selected by
  [COV-M3](cov-m3.md#reading-and-denominators). The exact commits and selection
  digests are in `calibration/oracles/dep-coverage/cov_go_pins.json`.
- Holdout follows COV-D2 and the [G1 custody record](god-0-holdout-pins.md).
  Take the first two unused public Go repositories in
  corpus order with at least 100 selected files each and a runnable pinned
  oracle. Require at least 300 files together. The Go entries in the root
  manifest and Go shard repeat the three development identities, so the pool
  uses the ordered G1 extension. An independent custodian pins the first
  eligible subjects before any reader change. Publish only the pool aggregate
  after pins are fixed. The frozen holdout corpus is
  `calibration/oracles/dep-coverage/god_holdout_pins.json`.
- Select tracked regular files with the case-sensitive suffix `.go`.
  Byte-sort paths and hash them with a NUL after each. The oracle and reader
  see the full pinned tracked tree. A rejected input stays in the denominator.

## Test-only native instrument

Reuse the COV-M3 pinned Go executable, both darwin/arm64 cgo contexts,
module-root and named-file `go list` passes, clean checkout proof and
truth/gap partition. Record each resolved import's native package identity,
standard bit and, for modules, the module path and selected version. Refuse
files whose native import identity is unavailable. Resolve imports against
the listing of their own module root.

The fetch-only preparation stage puts exactly the subject's tracked
`go.sum` inventory into an isolated module cache. A `/go.mod`-only entry
authorizes only its matching metadata. Payload entries are verified by Go
against the recorded module hash. Metadata for a payload without a
`/go.mod` checksum is removed before measurement. The preparation uses a
scratch module outside subject trees and runs no subject code. Native
collection uses the local pinned toolchain and cache with network and
workspace resolution disabled and module loading read-only.
[Go module authentication](https://go.dev/ref/mod#authenticating-modules)

Journal freeze, prefill, native capture, observation, aggregation and
publication by stage and pool class. A stage failure stops that pool's
publication. The journal reports the pool, stage and state. Raw failure
diagnostics stay with private source paths, native output and reader
observations. Truth-only publishes only `collected` and the primary
context's count of files with native truth. Rehearse the complete path on
non-held inputs and inject a failure at each stage. Audit disagreement
against the unchanged COV-M3 projection wherever both have truth.

## Fixed bars

Both pools must pass B1, B2 and B3, and each must have at least 100 complete
files with unique native truth. Every complete file needs native truth for
B1/B2 to pass. B2 checks every emitted runtime package and every external
pin on complete files against native package, module and version. A runtime
target is `go:<package>`. A pinned target is `go:<module>+<package>` with
its selected version in the edge's version field. The first `+` separates
the identities because Go module paths cannot contain it. Use the
primary context for the verdict and explain every supplementary disagreement
on a complete file. B3 compares repeated and physically relocated reader
output, including rejections. B4's coverage label threshold is 0.80. B5
applies after two failed correction rounds. Use one final holdout run and
at most one conservative-only correction. Go remains unmeasured until
GOD-M1 passes.

The inventory check for B1 tests package ownership within the importing
file's module. A sibling module remains in its own scope with workspace
resolution disabled. The native listing can prove an external release of
that sibling. B2 grades the external package identity and version.

After the initial directive, runtime and module pin levers, count blockers
per development file and rank greedy marginal unlocks. Allow at most three
further sound levers, each unlocking at least 2% of development files. If
native truth refutes a module pin on any complete development file after
one conservative correction, stop for a ruling.

## Instrument evidence

| Truth-only pool | Status | Files with native truth |
|---|---|---:|
| Development | collected | 1,339 |
| Holdout | collected | 885 |

The non-held rehearsal published its aggregate after all six journaled stages
completed. Of 36 selected files, 35 have native truth and zero read complete
on the baseline reader. B3 passes. B1 and B2 are inconclusive because there
are no complete files. The unchanged and extended COV-M3 projections agree
on all 35 overlapping files in each context. The aggregate matches
`calibration/oracles/dep-coverage/testdata/god-0-rehearsal.json`.

The COV-D9 compatibility audit replayed the COV-M3 projection from the
development native transcripts, with all native commands matched. Each cgo
context had the same 1,339 overlapping files and the same results.

| Development subject | Overlap per context | Agree | Differ |
|---|---:|---:|---:|
| Cobra | 35 | 35 | 0 |
| CLI | 727 | 727 | 0 |
| Prometheus | 577 | 325 | 252 |

The 252 files differ on 746 import edges per context. Of those, 740 change
from external to local-directory and six change from local-directory to
external. With both sources cached, several tracked module roots' native
listings contain the same import path with different package directories.
COV-M3 kept a single repository-wide table and used the last listing. The
extended oracle takes the target from the importing file's own module
listing. A two-module native fixture demonstrates the difference. The audit
keeps the file-level disagreement records private for independent review.

The stage control injects six failures, one per stage. For every failure it
asserts the failed pool exposes no aggregate, the journal names the failed
stage, and the independent pool still reaches publication. The truth-only
control asserts the two-field schema and absence of reader/aggregate stages.
The scorer's wrong-version mutation made
`TestGODNativeImportScoring/wrong-version` fail. Restoring native version
comparison returned that control to green.

Round 2 added three controls after cold review. A synthetic path-bearing
failure publishes class-only journal data and retains its diagnostic under
the private pool directory. Git and toolchain subprocess diagnostics use
the same private path. Rehearsal verifies the custody receipt, pinned
inputs and checkout's canonical repository identity. It succeeds with the
holdout pins absent and rejects an unattested subject or different revision
before collection. An offline two-module control fetches a synthetic
release through a file proxy, then lists the cached package while a tracked
sibling at the same package path is present. The released package passes
B1 and B2.

Round 3 checks the CLI's preflight on both rehearsal and custody manifests.
Missing and unreadable manifests, invalid JSON and malformed pins all produce
the same public error and create no output directory. The rehearsal requires
one configured `origin` URL. Both its configured value and the effective fetch
URL must match the attested origin before cloning. Synthetic multiple-URL and
URL rewrite controls stop at freeze and expose only the class-level journal.

| Receipt | SHA-256 |
|---|---|
| Development truth-only journal | `b3e6574e1e2ba78798568e0bf21463f8684d2018b5b6e611a2044743aa39a65d` |
| Holdout truth-only journal | `0e66942f0a8112be80cb7a501070191e63f599ab31e89b4ef5a925a309693b0a` |
| Rehearsal journal | `9a2595cd495d5f2b0b99b70391f8dcc001b4a25521bdd247dd35d1522c384594` |
| Rehearsal aggregate | `f800274b2ce5f06e0d4fb18c34b29d3881500920d3564218e313a14deccfcf4b` |

## Reproduce

Use clean Git sources at the pinned commits under `$go_dev` and
`$go_holdout`, grouped by each manifest's subject keys. Use fresh private
output directories outside the source trees and Go temporary directories
outside Git and module roots. Run one Go build or test at a time.

```sh
oracle=calibration/oracles/dep-coverage
CGO_ENABLED=1 FATHOM_COV_GO_CONTROL=1 go test -race -count=1 ./pkg/lang/deps ./pkg/lang/deps/internal/depbench
python3 -B -m unittest discover -s "$oracle" -p '*go*_test.py'
python3 -B "$oracle/god_run.py" development "$go_dev" "$dev_run" --truth-only --compare-legacy
python3 -B "$oracle/god_run.py" holdout "$go_holdout" "$holdout_run" --truth-only
CGO_ENABLED=1 go test -race -c -o workspace/tmp/god-worker.test ./pkg/lang/deps
python3 -B "$oracle/god_run.py" rehearsal "$rehearsal_sources" "$rehearsal_run" \
  --pins "$rehearsal_pins" --worker workspace/tmp/god-worker.test --compare-legacy
cmp "$rehearsal_run/rehearsal.json" "$oracle/testdata/god-0-rehearsal.json"
```

The rehearsal pins select from the COV-M3 development entries in
`cov_go_pins.json`. A one-subject manifest containing its first development
entry reproduces the rehearsal. Use its pinned checkout with the corresponding
HTTPS remote origin. The derived receipt `god_rehearsal_custody.json` binds
those public origins to the G1 custody record, which attests repository
identity disjointness from the development corpus. The rehearsal command uses
that receipt and leaves holdout pins unopened. The separate `custody` pool
accepts candidate pins for truth-only availability checks during independent
selection.

In truth-only runs the published pool file is
the only reading. Keep the raw evidence and the class-only journal in the run
directory for the independent review.
