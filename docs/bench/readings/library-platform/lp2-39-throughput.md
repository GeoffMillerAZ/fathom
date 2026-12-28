LP2-39 verdict: BASELINED

# LP2-39 baseline throughput of `serve` and of batch `extract`

These are baselines and no promise. No other document quotes them. They were frozen here before either figure is
advertised. Measured on 2026-12-25.

## Result

| Measure | Median of three runs |
| --- | --- |
| `serve`, one client, six-question mix | 0.430 queries per second |
| `serve`, four clients, same mix | 0.335 queries per second |
| batch, 1 child, tree | 7195 files per minute |
| batch, default children, tree | 9297 files per minute |
| batch, 1 child, tree and 15 bombs | 6371 files per minute |
| batch, default children, tree and 15 bombs | 8425 files per minute |

## Setup

- Reader: commit `2328b5badf1352279f003dcdcb174da13ff234fa`, built with go1.27.4 darwin/arm64.
- CPU class Apple M4, 10 cores. Memory 16 GiB. macOS 27.0.1.
- Tree: prometheus/prometheus at `9ec59baffb547e24f1468a53eb82901e58feabd8`, 1542 tracked files, no symlinks,
  read only. `.git` is not in the tarballs.
- Files by dialect, as batch reads them: go 618, none 256, typescript 237, prometheus 215, markdown 67,
  generic-json 51, css 23, javascript 17, bash 15, github-actions 13, scss 6, package-json 5, go-mod 4, makefile 4,
  protobuf 4, html 3, kubernetes 3, dockerfile 1.
- Cache state: the operating system file cache was warm. No `-cache`, no `-result-cache` and no `-pack`, so every
  child compiles its parser anew.
- Load: each run started with a one-minute load under 3. The load before and after each run is printed as
  `load=before/after`. One run ended at 3.06 from its own work. Nothing else was run during a measurement.

## Serve

The mix is `outline`, `find`, `at`, `closure`, `deps` and `extract`, on `promql/engine.go` (line 400 for `at`) and
the name `NewEngine`. `serve` has no method for links or facts. Each run starts a new server, asks each question
once, then asks the mix in turn for 30 seconds. Requests in flight at 30 seconds are finished and counted.

One `serve` process reads one stream and answers one request at a time. So four clients means four requests in
flight on that one stream, each client starting at a different question. It is not four servers.

No answer came from a cache. `serve` keeps no answer: each request runs its command again. It also digests the whole
tree before and after each request (`pkg/lang/supervise/serve.go`). "Warm" therefore means only the operating
system file cache. All answers in a run were byte-equal to the warm answer to the same question (`changed=0`).
`find` exits 1 on this tree because its read is incomplete, and it still prints its matches.

Read the figures with these limits:

- `find` and `closure` read the whole tree at each request and take about 6 seconds, so they set the total.
- A question has only 1 to 4 samples in a run, so its 95th percentile is its slowest sample.
- The four-client figure is not a slowdown of the server alone. The 30 seconds hold a different share of the slow
  questions. The times with four clients include the wait behind other requests.

Times are in seconds. The lines under "median qps" are the median over the three runs of each run's median and 95th
percentile.

```text
serve clients=1 run=1 queries=14 seconds=32.6 qps=0.430 changed=0 load=1.59/2.24
  outline n=3 median=0.199 p95=0.200 exit=0 bytes=19997
  find n=3 median=6.087 p95=6.361 exit=1 bytes=22906
  at n=2 median=0.194 p95=0.194 exit=0 bytes=2299
  closure n=2 median=6.338 p95=6.338 exit=0 bytes=324830
  deps n=2 median=0.177 p95=0.181 exit=0 bytes=15889
  extract n=2 median=0.199 p95=0.199 exit=0 bytes=466417
serve clients=1 run=2 queries=14 seconds=32.3 qps=0.433 changed=0 load=2.24/2.67
  outline n=3 median=0.196 p95=0.200 exit=0 bytes=19997
  find n=3 median=6.072 p95=6.084 exit=1 bytes=22906
  at n=2 median=0.195 p95=0.196 exit=0 bytes=2299
  closure n=2 median=6.341 p95=6.348 exit=0 bytes=324830
  deps n=2 median=0.174 p95=0.176 exit=0 bytes=15889
  extract n=2 median=0.199 p95=0.201 exit=0 bytes=466417
serve clients=1 run=3 queries=14 seconds=32.9 qps=0.425 changed=0 load=2.67/2.96
  outline n=3 median=0.197 p95=0.198 exit=0 bytes=19997
  find n=3 median=6.171 p95=6.258 exit=1 bytes=22906
  at n=2 median=0.197 p95=0.197 exit=0 bytes=2299
  closure n=2 median=6.329 p95=6.340 exit=0 bytes=324830
  deps n=2 median=0.172 p95=0.173 exit=0 bytes=15889
  extract n=2 median=0.198 p95=0.199 exit=0 bytes=466417
serve clients=1 median qps=0.430
  outline median=0.197 p95=0.200
  find median=6.087 p95=6.258
  at median=0.195 p95=0.196
  closure median=6.338 p95=6.340
  deps median=0.174 p95=0.176
  extract median=0.199 p95=0.199
serve clients=4 run=1 queries=13 seconds=38.6 qps=0.337 changed=0 load=2.96/2.65
  outline n=1 median=0.197 p95=0.197 exit=0 bytes=19997
  find n=2 median=12.365 p95=18.412 exit=1 bytes=22906
  at n=3 median=6.908 p95=12.490 exit=0 bytes=2299
  closure n=4 median=13.059 p95=18.634 exit=0 bytes=324830
  deps n=2 median=9.674 p95=12.464 exit=0 bytes=15889
  extract n=1 median=6.907 p95=6.907 exit=0 bytes=466417
serve clients=4 run=2 queries=13 seconds=39.0 qps=0.333 changed=0 load=2.65/2.81
  outline n=1 median=0.197 p95=0.197 exit=0 bytes=19997
  find n=2 median=12.632 p95=18.804 exit=1 bytes=22906
  at n=3 median=6.972 p95=12.736 exit=0 bytes=2299
  closure n=4 median=13.061 p95=18.948 exit=0 bytes=324830
  deps n=2 median=9.822 p95=12.774 exit=0 bytes=15889
  extract n=1 median=6.900 p95=6.900 exit=0 bytes=466417
serve clients=4 run=3 queries=13 seconds=38.8 qps=0.335 changed=0 load=2.81/3.06
  outline n=1 median=0.197 p95=0.197 exit=0 bytes=19997
  find n=2 median=12.460 p95=18.650 exit=1 bytes=22906
  at n=3 median=6.894 p95=12.773 exit=0 bytes=2299
  closure n=4 median=13.028 p95=18.905 exit=0 bytes=324830
  deps n=2 median=9.818 p95=12.754 exit=0 bytes=15889
  extract n=1 median=6.907 p95=6.907 exit=0 bytes=466417
serve clients=4 median qps=0.335
  outline median=0.197 p95=0.197
  find median=12.460 p95=18.650
  at median=6.908 p95=12.736
  closure median=13.059 p95=18.905
  deps median=9.818 p95=12.754
  extract median=6.907 p95=6.907
```

## Batch

Batch is `extract -archive` on a tarball, because `extract PATH...` has one child and no option for more. One child
is `-shards 1`. The default is 4. Deadline and memory limit are the defaults, 30 seconds and 4 GiB.

The bomb mix is the tree and 15 files of `parserBombs` (`cmd/fathom-lang/parserbomb_test.go`), one per 100 tree
files. The rule takes 15 of the 22 names at even steps in sorted order. The test `TestWriteParserBombs` writes them.
The tree has its own `Dockerfile`, so the bomb of that name is under `lp2-39-bomb/`.

The seven bombs left out are not measured here. One of them is `balanced.js`, which ends on the read deadline. So
these figures do not say what a file that runs to the 30 second deadline costs.

`differ` counts the tree files whose output line is not byte-equal to the first run without bombs. It is 0 of 1542
in every run, with and without bombs and at both child counts.

```text
batch clean shards=1 run=1 files=1542 seconds=12.9 files/min=7169 exit=0 differ=0/1542 load=2.67/2.52
batch clean shards=1 run=2 files=1542 seconds=12.9 files/min=7195 exit=0 differ=0/1542 load=2.52/2.52
batch clean shards=1 run=3 files=1542 seconds=12.8 files/min=7233 exit=0 differ=0/1542 load=2.52/2.32
batch clean shards=1 median files/min=7195
batch clean shards=default run=1 files=1542 seconds=8.4 files/min=10973 exit=0 differ=0/1542 load=2.32/2.43
batch clean shards=default run=2 files=1542 seconds=10.0 files/min=9297 exit=0 differ=0/1542 load=2.43/2.43
batch clean shards=default run=3 files=1542 seconds=10.1 files/min=9162 exit=0 differ=0/1542 load=2.43/2.36
batch clean shards=default median files/min=9297
batch bombs shards=1 run=1 files=1557 seconds=14.6 files/min=6377 exit=0 differ=0/1542 load=2.36/2.28
batch bombs shards=1 run=2 files=1557 seconds=14.7 files/min=6365 exit=0 differ=0/1542 load=2.28/2.14
batch bombs shards=1 run=3 files=1557 seconds=14.7 files/min=6371 exit=0 differ=0/1542 load=2.14/2.04
batch bombs shards=1 median files/min=6371
batch bombs shards=default run=1 files=1557 seconds=10.3 files/min=9072 exit=0 differ=0/1542 load=2.04/1.95
batch bombs shards=default run=2 files=1557 seconds=11.3 files/min=8286 exit=0 differ=0/1542 load=1.95/2.11
batch bombs shards=default run=3 files=1557 seconds=11.1 files/min=8425 exit=0 differ=0/1542 load=2.11/2.09
batch bombs shards=default median files/min=8425
```

### What each bomb file reads as

The same in all six runs with bombs. `notes` shows only the code of a note. 10 of the 15 read incomplete.

| File | Bytes | Incomplete | Skipped | Notes |
| --- | --- | --- | --- | --- |
| `.github/workflows/alias.yml` | 2071 | true | - | incomplete |
| `lp2-39-bomb/Dockerfile` | 1831450 | true | - | extractor error |
| `alias.yaml` | 2051 | false | unclassified | - |
| `deep.c` | 2093017 | true | - | extractor error |
| `deep.cpp` | 2093017 | true | - | extractor error |
| `deep.go` | 2093027 | true | - | extractor error |
| `deep.java` | 2093027 | true | - | extractor error |
| `deep.json` | 2093056 | true | - | incomplete |
| `deep.py` | 2093054 | true | - | extractor error |
| `deep.tf` | 2093000 | true | - | incomplete |
| `deep.ts` | 2093047 | true | - | extractor error |
| `fanout.yaml` | 52172 | false | - | - |
| `line.go` | 20971541 | false | oversize | - |
| `manifest.yaml` | 2113 | false | - | - |
| `nested.md` | 630250 | false | generated | - |

## Run it again

Write the bombs, build the binary, then give both and the tree to the harness. `STATE` keeps each finished case.

```sh
FATHOM_BOMB_DIR=BOMBS go test ./cmd/fathom-lang -run TestWriteParserBombs -count=1
python3 -I calibration/oracles/lang-library/lp2-39/measure.py BINARY TREE BOMBS STATE
```
