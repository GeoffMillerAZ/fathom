LP2-249 verdict: PASS

# Kept file readings, 2026-12-28

Clean standalone build `85cb2ce750a6`, Go 1.27.3, Darwin arm64, Apple M4,
32 GiB. The two programs under `calibration/oracles/lang-library/lp2-249/`
check equality and elapsed time. The cache stores completed extractions only.
Directory walks, graph resolution, specialized readers and separate validation
reads still run. The measurements concern the modes exercised below.

## Output equality

| Public repository | Pinned commit | Commands | Exit 1 before / after edit | Different answers |
| --- | --- | ---: | ---: | ---: |
| prometheus/prometheus | `9ec59baffb547e24f1468a53eb82901e58feabd8` | 34 | 17 / 17 | 0 |
| prometheus/client_golang | `8179a560819f2c64ef6ade70e6ae4c73aecaca3c` | 34 | 3 / 3 | 0 |
| prometheus-operator/kube-prometheus | `54a465834112664de359c82a1c5d117a580dc97e` | 34 | 8 / 8 | 0 |

All 102 comparisons passed. For each command and tree, compare stdout
byte for byte and the exit status with no cache, an empty cache and a
filled cache. Append a function to a Go file, then compare a fresh read,
a new empty cache and the original cache again. This is 612 calls.
A legitimate exit 1 remains a finding or an incomplete answer. Neither
an empty response nor a usage failure qualifies. The script also compares
the deps companion, checks actual cache writes on the extraction paths and
requires changed outputs from extract, find and a served find request.

The script starts from a git archive of each pin. Its VERBS and args_for
give the exact inputs. A first comparison of identical old and new trees
left review with no files to parse and failed the write check. The measured
run uses a distinct unchanged baseline with a second function. The syntax
check in dossier now inherits the cache for first reads only. The verification
ran three disjoint command groups concurrently with GOMAXPROCS=4 per group.
To replay sequentially, put each bare checkout at TREES/NAME.git, put the
corresponding archives at TREES/NAME and use separate scratch directories.

```sh
python3 calibration/oracles/lang-library/lp2-249/parity.py --binary "$BIN" --trees "$TREES" --scratch "$SCRATCH"
python3 calibration/oracles/lang-library/lp2-249/speed.py --binary "$BIN" --tree "$TREES/prometheus" --scratch "$SCRATCH"
```

## Find latency

Prometheus, 1,542 files. Run `find New` in alternating pairs on the same
tree. Discard one pair to populate the cache and warm the machine. Load
is the one-minute host load average before and after each invocation.

| Pair | No cache, seconds | Load | Filled, seconds | Load |
| --- | ---: | --- | ---: | --- |
| 1 | 11.2954 | 32.22 to 30.64 | 1.4947 | 30.64 to 28.67 |
| 2 | 10.3241 | 28.67 to 28.34 | 0.6613 | 28.34 to 28.34 |
| 3 | 10.0797 | 28.34 to 26.81 | 0.6350 | 26.81 to 26.81 |

Ratio of medians 0.0641 against a maximum of 0.25. All eight responses
had exit 1 and the same 270,557 stdout bytes, SHA-256
`bc8f38fbd881978593a73b674f5b25b238f6e2ca8b26633065763a6d59e32875`.
The filled directory contained 1,523 entries. Other tests and corpus
comparisons were running. These timings describe local reuse under load.
