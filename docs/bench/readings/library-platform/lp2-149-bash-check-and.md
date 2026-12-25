LP2-149 verdict: PASS

# LP2-149: shell check, function lines and signatures on fresh projects

Judge: GNU bash 5.3.20. Program, pinned counts and hand-written cases: `calibration/oracles/lang-library/lp2-149/`.

## Method

- Corpus: three MIT projects that no earlier shell reading used, fetched at depth 1. No sampling.
- Sample: every tracked file that ends in `.sh` or `.bash`, or starts with a bash or sh `#!` line, and that reads as dialect bash.
- Bash only parses (`bash -n`, `bash --pretty-print`). No corpus script runs.
- Each valid file seeds one invalid script with the mutations of LP2-83.
- A function is every `name ()` head bash prints, at any depth.
- Bash gives the last line: the first line up to which it accepts the text from the definition. The listed first line must hold the header.

| project | commit |
|---|---|
| Bash-it/bash-it | `45c1e76bb259d74c30c0168bf29b8e8801b3e2b9` |
| dokku/dokku | `d584a49fda6f7ee61698c7309ce42ee5ffc58bf3` |
| ohmybash/oh-my-bash | `94c2977eda06f230aafa9628fcd869123f01896b` |

## Result

| mark | bar | measured |
|---|---|---|
| shell files | at least 300 | 1074 |
| functions bash prints | at least 1000 | 3590 |
| valid files read not clean | 0 | 0 of 1073 |
| seeded invalid files read not clean | at least 0.95 | 1073 of 1073 |
| files marked incomplete (unknown) | published | 0 of 1073 |
| functions listed, none missed or invented | 1.000 | 3590 of 3590 |
| same first and last line | 1.000 | 3590 of 3590 |
| signature is the name with `()` | all | 3590 of 3590 |

One file bash rejects. The reader does not read it clean.

## The judge was changed once

The first run left 5 ranges undecided and none wrong. Each definition shared a line with `&&`, `||` or `;;`, so the whole line did not parse. The judge now cuts the text at the definition's column and after its closer. The second run decided all 3590. The reader was not changed, so the corpus is still held out.

## Not proven

- A script the reader cannot decide (`extglob`, for one) is unknown. No such file is in this corpus.
- The seeded files hold 15 kinds of fault. Other faults are not measured.
- The first line is checked to hold the header. It is not compared with `declare -F`, because that needs the file to run.
