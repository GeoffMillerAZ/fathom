LP2-153 verdict: PASS

# LP2-153: shell doc spans, judged with bash 5

Every function in a file read whole reported exactly its seeded comment block:
5462 of 5462. The same block with a blank line under it bound nothing: 5462 of
5462. No function got a wrong binding.

## Method

`calibration/oracles/lang-library/lp2-153/measure.py` holds the grader and
`measured.json` the counts. The judge is GNU bash 5.3.20, which only parses.
A file is judged when the lines that open a definition name the same functions,
the same number of times, as `bash --pretty-print` prints for it. Each judged
file is copied twice. The seeded copy has a blank line and then a marker block
of 1 to 3 lines above every function. The cut copy has the block and then a
blank line. Every file of each project that the rule selects is read.

## Result

| Project | License | Commit | Files read whole | Functions | Exact | Blank line binds nothing | Wrong |
|---|---|---|---:|---:|---:|---:|---:|
| ohmybash/oh-my-bash | MIT | `94c2977ed` | 180 | 1208 | 1208 | 1208 | 0 |
| Bash-it/bash-it | MIT | `45c1e76bb` | 195 | 984 | 984 | 984 | 0 |
| akinomyoga/ble.sh | BSD-3-Clause | `152942758` | 113 | 3270 | 3270 | 3270 | 0 |

## What is left out

- One ble.sh file is not read whole, in both copies.
- One oh-my-bash file is rejected by bash.
- Two ble.sh files have definition lines the grader cannot match to bash's list.
- A function with code before it on its line binds nothing by rule. The grader
  does not seed one. `TestShellDocSpans` covers it.

## Why the command reader and not the grammar

A first run took comment positions from the grammar's tree. The grammar lost
comment lines, mostly in ble.sh, and 15 functions there got a wrong or short
span. The rule now takes the comments from the command reader, and a script
that reader does not prove binds nothing.
