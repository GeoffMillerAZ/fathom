LX-54 Go holdout 1: B2 FAIL (14,419/14,419 comparable, one printer token change), B3 PASS (1,000/1,000), B5 PASS (1,139/1,139), B6 INCONCLUSIVE (286/300 after deadline). Raft and NATS Server are spent. Go fingerprints remain partial.

# LX-54 Go fingerprint holdout

The one T33 run began at `2026-12-03T05:18:37Z` against the pins committed at `3c453f18a057d72a16740f7cfda1658d245e8ac3`.
It used the Go fingerprint reader from LAND-81 and plain Go 1.27.3
`gofmt`. The 65 tracked Go files in Raft v1.8.0 and the 258 in NATS
Server v2.15.3 were the registered trees. The release refs and peeled
commits are recorded in the [holdout pins](../../../../calibration/bench/tools/lx54-b2/holdout-pins.json).

| Subject | B2 equal changed spans | B3 changed regional values | B5 equal symbols | B6 symbols equal at all boundaries |
|---|---:|---:|---:|---:|
| hashicorp/raft | 953/953 | 500/500 (0 equal streams) | 153/153 (5 files) | 150/150 (19,116 insertions) |
| nats-io/nats-server | 13,466/13,466 (1 ungraded file) | 500/500 (0 equal streams) | 986/986 (5 files) | 136/150 (29,283 insertions) |
| pooled | 14,419/14,419 (1 ungraded file) | 1,000/1,000 (0 equal streams) | 1,139/1,139 (10 files) | 286/300 (48,399 insertions) |

The B2 minimum was 300 changed spans. B3 required 300 mutations, a
changed value for every changed stream, and less than 1% equal streams.
B5 required 200 symbols across ten files and B6 required 300 symbols.
Equality was required for every B2, B5 and B6 pair. The minima apply
to the pooled row.

B2 failed the whole-cohort token guard because the printer changed the
scanner token sequence in one NATS Server file. The aggregate receipt
records the changed sequence guard. All 14,419 comparable fingerprint
pairs agreed.

The harness reached its 55-minute deadline during B6. The 286 complete symbols all
agreed at every graded boundary. Fourteen NATS Server symbols had
ungraded boundaries across eight functions, five methods, and one
type. The complete population fell below the 300-symbol minimum.

The completed comparisons showed zero wrong fingerprint values. The
fingerprint capability remains partial. B7 is still owed.
