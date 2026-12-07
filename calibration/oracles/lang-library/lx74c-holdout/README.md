# LX-74c Markdown delta instrument

The independent operator owns the two registered sealed pins and raw
receipts. Use Python 3.13 and the LX-74a native Markdown instrument
with its checked Node and CommonMark runtime artifacts. Build the
adapter binary in scratch with GOWORK=off, using the candidate Go
checkout to resolve the module. The preflight never calls the adapter.

Prepare a private JSON object with a `subjects` array of exactly two
objects. Each supplies the operator's aggregate `label`, the local
Git clone `root` and the approved peeled commit `pin`. Use a
private directory outside any checkout, with umask 077. The commands
below use these arguments.

| Step | Command |
| --- | --- |
| Freeze the native history | `python3 operator-freeze.py pins.json selection.json` |
| Seed the short strata | `python3 t63_seed.py NODE LX74A selection.json seeds --mode holdout` |
| Freeze native outcomes | `python3 t63_native_witness.py NODE LX74A selection.json seeds witnesses.jsonl.gz` |
| Native preflight | `python3 preflight.py witnesses.jsonl.gz seeds/manifest.json --mode holdout > preflight.json` |
| Product adapter from the candidate | `GOWORK=off go build -o SCRATCH/reader CALIBRATION/_adapter/reader.go` |
| One holdout run | `python3 t63_replay.py witnesses.jsonl.gz SCRATCH/reader private-cases.jsonl --preflight preflight.json --once run.receipt > aggregate.json` |

`NODE` is the verified Node executable, `LX74A` the absolute
path to the verified native LX-74a artifact directory, and
`CALIBRATION` this instrument's absolute source directory.
The history is each approved pin's last 200 first-parent commits
touching Markdown, with each modified exact `.md` file taken against
its first parent. The pinned CommonMark rule and independent
generated-file rule supply the native witnesses.

The preflight requires 300 changes, 60 additions, 30 removals and
70 percent pooled admission. Natural attested level-only changes
and one-empty-body changes are collected first. The seeded inputs
top up each stratum to 30 with the fixed seed and the same native
oracle. A missed floor is inconclusive. The operator releases only
aggregate results and their custody digests. Each graded problem
has a private case keyed to its frozen witness. The duplicate run
marker is written before opening the product adapter.
