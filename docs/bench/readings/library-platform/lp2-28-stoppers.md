# LP2-28 | Ranking closure stoppers across targets

Measured 2027-01-01 on darwin/arm64, Go 1.27.3, GOMAXPROCS=3.
The batch walks each distinct target over one graph index. It reuses the
traversal arrays and omits the node and arc lists. Each visit owns its
stopper list. A missing target cannot become an inward stop for another.

## Cost

`BenchmarkRankStoppersBatch` builds 1,024 files. File i imports files
i/2 and i/3 (integer division) for i > 0. Every 31st file starting at zero
has a dynamic import. The last 256 files are the targets. The baseline
ran the same benchmark with one full closure per target. Medians of three
one-iteration runs, without the race detector, follow. Times vary with
machine load. Allocated bytes are cumulative, not peak memory.

| Walk | Before ms | Batch ms | Before bytes | Batch bytes | Before allocations | Batch allocations |
|---|---:|---:|---:|---:|---:|---:|
| Forward | 248.09 | 0.95 | 217,897,920 | 1,065,536 | 1,008,554 | 10,224 |
| Reverse | 152.36 | 3.47 | 216,381,008 | 3,765,376 | 1,018,153 | 24,702 |

```sh
go test -count=3 -run '^$' -bench '^BenchmarkRankStoppersBatch$' -benchtime=1x -benchmem ./pkg/depgraph/compose
```

## Verdict checks

For each clean checkout below, use the named directory as the root.
Pass every tracked path under that root ending in the given suffix, relative
to the directory, in lexical order. Run `fathom-lang stoppers -kinds deps`
with and without `-reverse`. Run again in reverse argument order and
repeat the first four targets. No subject code runs.

| Project and revision | Directory | Suffix | Targets | Complete forward | Complete reverse |
|---|---|---|---:|---:|---:|
| axios/axios b2cb45d5a533a5465c99559b16987e4d5fc08cbc | lib | .js | 61 | 21 | 0 |
| nestjs/nest 985066a0118ab5c31a3a23161d8e61c8afc5d249 | packages/common | .ts | 297 | 0 | 0 |
| cli/cli 2f28d66fec4786d7e0fe6e549407932b73435b81 | pkg/cmdutil | .go | 17 | 0 | 0 |

All six reports matched the previous CLI after removing the new `class`
and `reasons` fields. Reordering and duplicating arguments changed no
report. These are subtree readings over 750 verdicts. They measure
preservation of the ranking, not the native accuracy of the resolvers.
Each subtree had only `may` rows. A Go symbol fixture exercises `cannot`,
and two stitched roots test mixed classes and identical file names.

`TestWalkStoppersSeparateClosures` compares stops with individual closures
across both directions, five depth settings and three kind filters. It
includes missing seeds, an unread arc endpoint and file-copy semantics.
`TestRankStoppersMatchesBruteForceRecount` independently recounts 300
seeded graphs in both directions. In the four-target TypeScript fixture,
reading the top stopper raises the complete count from one to three.
