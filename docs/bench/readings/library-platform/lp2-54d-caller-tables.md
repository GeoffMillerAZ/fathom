# LP2-54d: a caller's call table against three native records

LP2-54d verdict: PASS

This is the second reading. The first one missed the bar on the Go sample only, with 1 site that is not literal where the bar asks for 20. As the row allows, a fourth Go subject was added after that grade: pingcap/tidb at v6.5.0. It was picked because the engine reports its flag names as computed. All ten subjects were fetched and graded again.

## Bar

Set by the plan row. For a caller table with no built-in callee, each language has at least 100 native sites from at least three pinned subjects, 20 of them not literal: precision 1.000, recall 0.95, zero other sites classed literal. The counts are read as totals over the subjects of a language.

## Method

The table is `calibration/oracles/lang-library/lp2-54d/tables.json`: `flag.String` (key argument 0), `flag.StringVar` (1), `logging.getLogger` (0 or `name=`) and `join` from `path` (1). The programs beside it take native sites from `go/types`, from scip-python with CPython `ast`, and from the TypeScript compiler's checker. `grade.py` matches a site when the path, row and byte span are equal. A call without the key argument is left out on both sides. Subjects are pinned in `subjects.json`. They were fetched into a temporary folder. No subject was sampled. Of pingcap/tidb only the `tidb-server` folder is `SUBJECT_DIR`, for the engine and for the oracle.

go1.27.4, scip-python 0.6.8, CPython 3.15.2, TypeScript 5.9.3, `@types/node` 24.19.5 and node 24.21.0 on darwin/arm64.

```sh
CGO_ENABLED=0 go run calibration/oracles/lang-library/lp2-54d/oracle.go calibration/oracles/lang-library/lp2-54d/tables.json SUBJECT_DIR > NATIVE.json
scip-python index --cwd SUBJECT_DIR --project-name NAME --project-version 1 --output INDEX.scip
python3 -I calibration/oracles/lang-library/lp2-54d/oracle.py calibration/oracles/lang-library/lp2-54d/tables.json SUBJECT_DIR INDEX.scip > NATIVE.json
NODE_PATH=TOOLS/node_modules node calibration/oracles/lang-library/lp2-54d/oracle.js calibration/oracles/lang-library/lp2-54d/tables.json SUBJECT_DIR > NATIVE.json
fathom-lang callkeys -tables calibration/oracles/lang-library/lp2-54d/tables.json -root SUBJECT_DIR > ENGINE.json
python3 -I calibration/oracles/lang-library/lp2-54d/grade.py DIALECT ENGINE.json NATIVE.json
```

`SUBJECT_DIR` is a path with no symbolic link. Through a link scip-python wrote an empty index.

## Result

| Subject | Native | Not literal | Engine | Matched | False literal |
|---|---:|---:|---:|---:|---:|
| golang/tools | 81 | 0 | 81 | 81 | 0 |
| google/syzkaller | 232 | 1 | 232 | 232 | 0 |
| tailscale/tailscale | 165 | 0 | 161 | 161 | 0 |
| pingcap/tidb, `tidb-server` | 21 | 21 | 21 | 21 | 0 |
| Go total | 499 | 22 | 495 | 495 | 0 |
| pypa/pip | 95 | 89 | 95 | 95 | 0 |
| celery/celery | 7 | 6 | 7 | 7 | 0 |
| huggingface/huggingface_hub | 13 | 13 | 13 | 13 | 0 |
| Python total | 115 | 108 | 115 | 115 | 0 |
| vitejs/vite | 280 | 54 | 280 | 280 | 0 |
| vitest-dev/vitest | 148 | 16 | 148 | 148 | 0 |
| netlify/cli | 660 | 154 | 659 | 659 | 0 |
| TypeScript and JavaScript total | 1088 | 224 | 1087 | 1087 | 0 |

Precision is 1.000 in each language. Recall is 0.992 for Go, 1.000 for Python and 0.999 for TypeScript and JavaScript. No matched literal has a wrong key. The missed TypeScript site is in a netlify/cli file that the engine reports as `syntax-error`.

The 4 missed Go sites are in `gokrazy/gafpush/gafpush.go` of tailscale/tailscale. Git tracks the file, but a `.gitignore` pattern matches its folder. The engine reports the folder as `skipped-folder`. The engine of the first reading read the file and found all 165 sites. A later engine change leaves ignored folders out of a tree read, also when git tracks a file in them.

## The short Go sample of the first reading

A flag name is almost always a string literal. Before the grade, a text search looked for `flag.String` and `flag.StringVar` calls with a name that is not a literal in these projects: golang/tools, golang/perf, golang/build, google/syzkaller, google/gvisor, tailscale/tailscale, etcd-io/etcd, kubevirt/kubevirt, kubernetes/kubernetes, kubernetes/test-infra, kubernetes/perf-tests, istio/istio, knative/pkg and GoogleCloudPlatform/k8s-config-connector. It found 2, both in k8s-config-connector. That tree is over the default inventory limit, so the command read no file of it, said so and exited 1. It was dropped from the grade. The search missed pingcap/tidb, which was not among these projects. The search does not see an import under another name.

## Not judged

- All 21 sites of pingcap/tidb are computed, from one program. They add to the count of sites that are not literal and say little about their variety.

- Engine sites in Go files that `go/packages` did not type have no verdict: 29 in golang/tools, 5 in google/syzkaller and 5 in tailscale/tailscale.
- Python has few literal sites, so the literal class of `getLogger` rests on a small count.
- The grammar reports a syntax error in some files that the compiler parses.
- `flag.FlagSet` methods are not the flag package's functions and are not looked for.
