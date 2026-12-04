LX-54 Go holdout 2 B2 PASS, B3 PASS, B5 PASS, B6 PASS. Pebble and etcd Raft are spent. See [Go holdout 1](lx-54-go-holdout.md).

# LX-54 second Go fingerprint holdout

The one T35 run began at `2026-12-03T07:12:37Z` after the pin commit `50a2a7ec52969b44b7e7dc913c49d5f8b3f4c985`.
It used the unchanged Go fingerprint reader and Go 1.27.3. File counts
were fixed before opening the held cohorts, with 647 tracked Go files
in Pebble v2.1.7 and 89 in etcd Raft v3.7.0. [Holdout pins](../../../../calibration/bench/tools/lx54-b2/holdout2-pins.json).

| Subject | B2 equal comparable spans | B3 changed regional values | B5 equal symbols | B6 equal graded symbols |
|---|---:|---:|---:|---:|
| cockroachdb/pebble | 9,970/9,970 (0 of 9,970 excluded) | 500/500 (0 equal streams) | 197/197 (5 files) | 150/150 (15,112 insertions, 0 over 2,000 tokens skipped) |
| etcd-io/raft | 1,148/1,148 (0 of 1,148 excluded) | 500/500 (0 equal streams) | 419/419 (5 files) | 150/150 (14,766 insertions, 0 over 2,000 tokens skipped) |
| pooled | 11,118/11,118 (0 of 11,118 excluded) | 1,000/1,000 (0 equal streams) | 616/616 (10 files) | 300/300 (29,878 insertions, 0 over 2,000 tokens skipped) |

B2 applies its native token guard per declaration. The exclusion share
is measured before exclusions and above 2 percent is inconclusive.
B3 retains scanner-equal mutants in the denominator. B5 uses ten files
and 20 line directives per file. B6 has no wall-clock deadline and its
token-size skips are counted outside the 300 graded-symbol floor.
The development minima of 300, 300, 200 and 300 apply to the pooled row.
