LP2-169 verdict: PASS

# Scripts that workflow steps run

Date: 2026-12-25. Oracle: `mvdan.cc/sh` v3.15.0 over each `run` string, and `git ls-files`.
Sample rule: every workflow and action file at the pinned commit of five projects.
Script: `calibration/oracles/lang-library/lp2-169/oracle.py`.

| Project | Commit | Literal calls | Listed once by line count | Calls in skipped files | Linked calls renamed | Of those, read missing |
|---|---|---|---|---|---|---|
| pytorch/pytorch | b729f95795a40ba80165fb412a0498f1d51234b3 | 92 | 91 | 29 | 64 | 2 |
| apache/arrow | d636e11ec504f03fd25cafaae11fbb883b9956ac | 74 | 74 | 5 | 70 | 8 |
| duckdb/duckdb | 0a7e8df597f639b8e9d582962b9ae329a76e38e9 | 165 | 165 | 0 | 104 | 18 |
| ggml-org/llama.cpp | 5090ef2882aa8c665218b633b840ef48afd186c0 | 120 | 120 | 0 | 26 | 3 |
| cilium/cilium | 7fd225f729ef079cc26a3eaf95c0da867edb0ab3 | 41 | 41 | 0 | 5 | 1 |

- Literal calls: 492, over the bar of 200. A further 34 sit in files that the tree reader skips. They are listed under `skipped` and get no link.
- Listed once: 491 lines hold as many links as calls. The other line holds one call and two links. The second is inline `python3 -c` code, which reads `unknown`.
- Linked targets that are not tracked: 0.
- Missing on the clean trees: 0, so no false missing.
- Linked calls that the parser did not list: 9. All were read by hand and are real calls.
- Rename check: every linked script was renamed at once. 32 of 269 linked calls then read `missing`. The rest read `unknown`.

## Not proven

- The five projects took more than 20 minutes together on a busy machine. The run was stopped and resumed, and each project was saved as it finished.
- A renamed script often reads `unknown`. An earlier command that is not known to write no file takes `missing` away. So does an earlier script call, a here-document, a command substitution, or an action other than checkout and setup. So does a workflow that other workflows may call. A composite action states `missing` only under `github.action_path`. The share of each cause was not measured.
- 62 `run` strings did not parse with the oracle. Their calls are not graded.
- The oracle reads calls with its own word rules. It does not read calls through `sudo`, `xargs` and other wrappers.
- `cmd` and PowerShell steps are not graded.
