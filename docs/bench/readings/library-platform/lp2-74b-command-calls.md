LP2-74b verdict: FAIL. 0.24 of the calls read unknown, over the 0.10 bar, and `task` has 30 calls, under 40.

# LP2-74b: command calls against GitHub's workflow parser, mvdan/sh and the native lists

No definite status was wrong, no call was missed and none was extra. The verb stays experimental.

Grade: `calibration/oracles/lang-library/lp2-74b/oracle.py grade`. `pins.json` holds the pins. Steps come from
`@actions/workflow-parser` 0.3.61, calls from `mvdan.cc/sh` 3.15.0 and command lists from the LP2-74a native listing.
A rerun of each project gave the same bytes. SHA-256 over the per-project output digests, one per line in pin order:
`7b117ab5ef15d8bc8a2fd693139353b48a23bf9b8d86f81682e2e7d886fdf4ad`.

| Measure | Bar | Result |
|---|---|---|
| Native calls with literal words | 200 | 389 |
| make, task, npm family | 40 each | 112, 30, 247 |
| Calls in a step with its own directory | 30 | 104 |
| Calls missed, extra, wrong directory, wrong status | 0 | 0, 0, 0, 0 |
| Native calls read linked | 120 | 291 |
| Linked by make, task, npm family | 25 each | 47, 25, 219 |
| Share read unknown | at most 0.10 | 0.24 (93 calls) |
| Seeded wrong names that read missing | 20 | 40 of 139 |

No seeded name read linked. The 99 that did not read missing read unknown, mostly in partial Make lists.

## Why calls read unknown

| Reason | Calls |
|---|---|
| The name is not in a Make list that is partial | 31 |
| The step runs under PowerShell, or on a Windows runner by default | 21 |
| The job checks the tree out under another path | 14 |
| A workspace is selected | 11 |
| A computed word | 7 |
| `pnpm` or `yarn` with a name that may be a binary | 6 |
| Other | 3 |

Mapping a checkout path back to the tree would remove at most 14 of the 93. It would not reach the bar.

## Projects

The first 15 are the LP2-74a pins. The last four were added after the first run, to reach the `task` count. Every
project that was run is listed.

| Project | Calls | make | task | npm | unknown |
|---|---|---|---|---|---|
| anchore/grype | 13 | 13 | 0 | 0 | 12 |
| anchore/syft | 36 | 22 | 0 | 14 | 21 |
| arduino/arduino-cli | 4 | 0 | 4 | 0 | 1 |
| cli/cli | 2 | 1 | 0 | 1 | 0 |
| containerd/containerd | 46 | 46 | 0 | 0 | 25 |
| derailed/k9s | 1 | 1 | 0 | 0 | 0 |
| go-task/task | 9 | 0 | 3 | 6 | 1 |
| goreleaser/goreleaser | 11 | 0 | 11 | 0 | 3 |
| helm/helm | 13 | 13 | 0 | 0 | 0 |
| junegunn/fzf | 5 | 5 | 0 | 0 | 0 |
| prometheus/alertmanager | 14 | 11 | 0 | 3 | 2 |
| redpanda-data/console | 2 | 0 | 2 | 0 | 0 |
| sveltejs/svelte | 19 | 0 | 0 | 19 | 8 |
| vitejs/vite | 39 | 0 | 0 | 39 | 14 |
| vuejs/core | 15 | 0 | 0 | 15 | 2 |
| arduino/arduino-lint | 0 | 0 | 0 | 0 | 0 |
| arduino/tooling-project-assets | 0 | 0 | 0 | 0 | 0 |
| hatchet-dev/hatchet | 160 | 0 | 10 | 150 | 4 |
| Azure/azure-service-operator | 0 | 0 | 0 | 0 | 0 |

## Limits of the comparison

- `call_gaps` is not graded. A computed command word reads `computed-command` and a command that may run a tool from its
  arguments reads `wrapped-call`. Both readers leave these out of the calls.
- 5 definite statuses are not graded: `make` stops while it reads that Makefile, so there is no native list.
- `mvdan/sh` did not parse 3 scripts. Their calls are not in the native list.
- The arduino projects run `task` through `go tool`. That is not a call of `task` with literal words.
- Line numbers are found in both readers by matching the words of the parsed text in the file.
- The oracle reads tool options with its own code, written from the same rules as the reader. It shares their gaps.
- Projects were picked by hand. They are not a random sample.
