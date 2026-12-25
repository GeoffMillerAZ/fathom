# LP2-84: shell functions and calls against bash

Judge: GNU bash 5.3.20. Program and counts: `calibration/oracles/lang-library/lp2-84/`.

## Method

- Corpus: the nine listed projects of the Actions and shell audit, at its commits, fetched at depth 1. The audit's tenth project is reserved and left out, so these counts do not match the audit's.
- Sample: every tracked file that ends in `.sh` or `.bash`, or starts with a bash or sh `#!` line. 1081 files.
- Bash only parses (`bash -n`, `bash --pretty-print`). No script runs.
- A top-level function is one bash prints at the left margin.
- A range is right when bash reads the listed lines as that one function, and not the lines without the last one. The listed line is not compared with `declare -F` on the corpus, because that needs the file to run.
- Before is the parent commit. After is this change.

## Result

| count | before | after |
|---|---|---|
| top-level functions bash prints | 4280 | 4280 |
| of those, not listed | 21 | 0 |
| listed functions bash does not print | 0 | 0 |
| ranges right | 4261 | 4284 |
| ranges ending on the wrong line | 1 | 0 |
| ranges not judged | 2 | 1 |
| calls to a reserved word | 44 | 0 |
| files bash rejects, not compared | 1 | 1 |

- The range rows also count a nested function that shares a name with a top-level one, so they add to more than 4280.
- 110 listed functions are only nested. Their names match bash and their ranges are not judged.
- The one range not judged is a definition written inside `$(...)` on one line. It is not a top-level function.

## Hand-written cases

`cases.py` holds scripts that only define functions, so bash may load them. Names and start lines come from `declare -F` under `extdebug`. `TestBashFunctionsAgreeWithBash` compares names, lines, end lines and the reserved words of `compgen -k`.

## Not proven

- A file the command reader rejects or cannot decide (`extglob`, for one) keeps the grammar's functions. There a function can still be missed or run into the next one. The file is marked incomplete with `shell-functions-unknown` and the reason, and its functions have no fingerprint.
- A function written inside backquotes or a heredoc body is not listed when the command reader reads the file.
- Calls are still the grammar's, less the reserved words. A call the grammar misreads can still be missing, such as `:` in `for a do :; done`.
