LX-40b verdict: PASS

# Unconditional Go packages in forward closure

206 of 1,202 unconditional package seeds read complete (17 percent), and seven
of the 19 development subjects supply none. The reading clears F125 by six
seeds and exactly four subjects with at least 20 graded seeds. It covers
forward dependency-only closure with `import`, optionally with `embed`.

The independent A6 campaign graded 18 distinct complete seeds against the
floor of 20, with zero missing or extra files across 180 comparisons.
[A6 holdout INCONCLUSIVE](lx-40b-a6-holdout.md)
The separate A6b cohort passed with 28 against 20 and zero missing or extra
files in 280 comparisons. [A6b holdout PASS](lx-40b-a6b-holdout.md)

The product matched the 206 complete-seed file sets frozen before the build at
SHA-256 `da2c62b48161437aa96295f2151341c269e7928914d97a14534637b8c1c9fbf7`. It matched 3,657 `package-member` arcs across 1,433
expanded directories. C4 previously found the same complete seeds and file
sets under default kinds. Default graph output still follows the incumbent
load-arc policy. The separate F125 count recorded 296 conditional seed
directories and 44 gains from the four later projections applied together.
Each of the isolated projections gained zero.

| Development pin | Unconditional seeds | Complete | Graded | Native pairs |
| --- | ---: | ---: | ---: | ---: |
| caddy | 37 | 0 | 0 | 0 |
| cli | 232 | 8 | 8 | 80 |
| cobra | 0 | 0 | 0 | 0 |
| cockroachdb/pebble | 56 | 4 | 4 | 40 |
| coredns | 73 | 15 | 15 | 150 |
| ebpf | 11 | 0 | 0 | 0 |
| etcd | 2 | 0 | 0 | 0 |
| etcd-io/raft | 3 | 0 | 0 | 0 |
| gogs | 41 | 8 | 8 | 80 |
| hashicorp/raft | 1 | 0 | 0 | 0 |
| helm/helm | 45 | 27 | 27 | 270 |
| kubernetes-sigs/kind | 60 | 17 | 17 | 170 |
| minikube | 99 | 36 | 36 | 360 |
| nats-io/nats-server | 3 | 1 | 1 | 10 |
| pocketbase | 32 | 3 | 3 | 30 |
| prometheus | 70 | 29 | 29 | 290 |
| rclone | 196 | 3 | 3 | 30 |
| tailscale | 228 | 55 | 55 | 550 |
| tcell | 13 | 0 | 0 | 0 |
| Pooled | 1,202 | 206 | 206 | 2,060 |

The native grade found zero missing and zero extra file instances. Every
complete seed was graded across all ten Go configurations. The oracle used
`go list -e -deps -json` over the named seed packages with tests excluded,
workspace mode off and module data cached outside the checkout. It followed
written imports within the seed's module and counted `GoFiles`, `CgoFiles` and
`EmbedFiles`. None of these complete seeds followed an arc out of an embed
target. A file seed follows from the per-file import and embed evidence in
F96, F107 and LX-73g B3, together with the graded directory expansions. Go
reports native memberships for packages.

The two builds matched JSON, diagnostics and exit status on 304 B3 replays.
The graph and rollup replays used identical frozen dependency reads. The needs
and boundary commands read the pin on disk. The graph replays used default,
import-only, import-and-embed and all-kind selections where applicable. The
native fixtures measured 18 public cases in two configurations. All five
grader mutations were rejected. The public API snapshot adds `GoDirectoryMembers`
and its result type.

The independent A6b grade cleared the pooled floor of 20 complete seeds and
supplied at least one in each of two subjects. The Go closure capability is
partial for the forward import and optional embed scope that was graded.
