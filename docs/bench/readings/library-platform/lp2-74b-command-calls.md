LP2-74b verdict: PASS on the second reading. 418 native calls, none missed, extra or wrong, and 0.08 read unknown against 0.10.

# LP2-74b: command calls against GitHub's workflow parser, mvdan/sh and the native lists

Grade: `calibration/oracles/lang-library/lp2-74b/oracle.py grade`, run 2026-12-25 on macOS 27.0.1. `pins.json` holds
the pins. Steps come from `@actions/workflow-parser` 0.3.61, calls from `mvdan.cc/sh` 3.15.0 and command lists from
the LP2-74a native listing. A rerun of each project gave the same bytes. SHA-256 over the per-project output digests,
one per line in pin order: `b4d5ecf65f0a36a4f43e0ee6b3e87be664b954fd419d663f24c94739b4d530e7`.

| Measure | Bar | First reading | Second reading |
|---|---|---|---|
| Native calls with literal words | 200 | 389 | 418 |
| make, task, npm family | 40 each | 112, 30, 247 | 112, 59, 247 |
| Calls in a step with its own directory | 30 | 104 | 104 |
| Calls missed, extra, wrong directory, wrong status | 0 | 0, 0, 0, 0 | 0, 0, 0, 0 |
| Native calls read linked | 120 | 291 | 317 |
| Linked by make, task, npm family | 25 each | 47, 25, 219 | 56, 42, 219 |
| Share read unknown | at most 0.10 | 0.24 | 0.08 (27 of 349) |
| Seeded wrong names that read missing | 20 | 40 of 139 | 65 of 165 |

No seeded name read linked.

## What changed since the first reading

The first reading missed: 0.24 of the calls read unknown and `task` had 30 calls. The row was then ruled on 2026-12-24.

- A call no reader could resolve is counted apart and left out of the share: 33 under a shell that is not sh or bash,
  29 that only a catch-all `%:` rule accepts and 7 with a computed word.
- A literal `actions/checkout` path of this repository is mapped back to the tree.
- `goreleaser/nfpm` was added. It is the one project the first reading did not have.
- Only calls of workflow steps and `package.json` scripts are graded. The reader found these other calls:
  866 in Taskfiles, 195 in Markdown code spans, 135 in Markdown fences, 27 in shell files and 20 in Dockerfiles.

`catch-all` allows one gap beside the `%:` rule: a glob in `.PHONY`, when no file has the name. A glob names only
files that exist. All 29 `catch-all` calls are in two projects whose Makefiles also hold `.PHONY: *`.

## Why calls read unknown

| Reason | Calls | In the share |
|---|---|---|
| A shell that is not sh or bash | 33 | no |
| Only a catch-all rule accepts the name | 29 | no |
| A computed word | 7 | no |
| A workspace is selected | 11 | yes |
| `pnpm` or `yarn` with a name that may be a binary | 6 | yes |
| The job checks out another repository too | 5 | yes |
| A Make list that is partial for another cause | 2 | yes |
| No command file | 2 | yes |
| A directory set by an expression | 1 | yes |

The share is 0.23 (96 of 418) when the calls counted apart stay in.

## Projects

The first 15 are the LP2-74a pins. The next four were added in the first reading to reach the `task` count. Every
project that was run is listed.

| Project | Calls | make | task | npm | unknown | apart |
|---|---|---|---|---|---|---|
| anchore/grype | 13 | 13 | 0 | 0 | 12 | 12 |
| anchore/syft | 36 | 22 | 0 | 14 | 21 | 19 |
| arduino/arduino-cli | 4 | 0 | 4 | 0 | 1 | 1 |
| cli/cli | 2 | 1 | 0 | 1 | 0 | 0 |
| containerd/containerd | 46 | 46 | 0 | 0 | 16 | 10 |
| derailed/k9s | 1 | 1 | 0 | 0 | 0 | 0 |
| go-task/task | 9 | 0 | 3 | 6 | 1 | 1 |
| goreleaser/goreleaser | 11 | 0 | 11 | 0 | 3 | 3 |
| helm/helm | 13 | 13 | 0 | 0 | 0 | 0 |
| junegunn/fzf | 5 | 5 | 0 | 0 | 0 | 0 |
| prometheus/alertmanager | 14 | 11 | 0 | 3 | 2 | 0 |
| redpanda-data/console | 2 | 0 | 2 | 0 | 0 | 0 |
| sveltejs/svelte | 19 | 0 | 0 | 19 | 8 | 2 |
| vitejs/vite | 39 | 0 | 0 | 39 | 14 | 7 |
| vuejs/core | 15 | 0 | 0 | 15 | 2 | 2 |
| arduino/arduino-lint | 0 | 0 | 0 | 0 | 0 | 0 |
| arduino/tooling-project-assets | 0 | 0 | 0 | 0 | 0 | 0 |
| hatchet-dev/hatchet | 160 | 0 | 10 | 150 | 4 | 0 |
| Azure/azure-service-operator | 0 | 0 | 0 | 0 | 0 | 0 |
| goreleaser/nfpm | 29 | 0 | 29 | 0 | 12 | 12 |

## Limits of the comparison

- Calls from Dockerfiles, Markdown, shell files and Taskfiles are counted and not graded.
- `call_gaps` is not graded. A computed command word reads `computed-command` and a command that may run a tool from its
  arguments reads `wrapped-call`. Both readers leave these out of the calls.
- 5 definite statuses are not graded: `make` stops while it reads that Makefile, so there is no native list.
- `mvdan/sh` did not parse 6 scripts. Their calls are not in the native list.
- The arduino projects run `task` through `go tool`. That is not a call of `task` with literal words.
- Line numbers are found in both readers by matching the words of the parsed text in the file.
- The oracle reads tool options with its own code, written from the same rules as the reader. It shares their gaps.
- Projects were picked by hand. They are not a random sample.
