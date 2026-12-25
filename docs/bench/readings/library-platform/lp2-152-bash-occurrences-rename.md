LP2-152 verdict: PASS

# Bash name ranges a rename can use

The oracle is `shfmt` v3.15.0 (`--to-json`, `-ln=bash`), read by
`calibration/oracles/lang-library/lp2-152/native.py`. The files are the tracked
`.sh` and `.bash` files of three MIT projects. A file is accepted when `shfmt`
parses it.

| Project | Commit | Files | Accepted |
|---|---|---:|---:|
| ohmybash/oh-my-bash | `94c2977eda06f230aafa9628fcd869123f01896b` | 235 | 233 |
| Bash-it/bash-it | `45c1e76bb259d74c30c0168bf29b8e8801b3e2b9` | 342 | 342 |
| bats-core/bats-core | `76427d91811320feb57b36edb6107ef6791af692` | 52 | 52 |

| Measure | Result | Bar |
|---|---:|---:|
| Accepted files | 627 | |
| Files read whole | 611 | at least 300 |
| `syntax-error` skips | 16 | |
| Files read with exactly the native ranges | 611 | all |
| Native name ranges in those files | 43,947 | |
| Missing | 0 | 0 |
| Extra | 0 | 0 |

The comparison covers every name range of a file at once. Extra ranges are
counted only for words that spell a name as written. The staged input has
SHA-256 `369b72def8850d7205add6591c03de4d6ee8ac80c2d5496b925400a77dc34e3d`.

## What the verb claims

These are claimed: a function name, a command name written as one literal word,
the name of an assignment or declaration, the parameter of an expansion, a
variable in an arithmetic place (also `[[ -eq ]]` operands and subscripts of an
array the file does not declare with `-A`), a `for` or `select` name, a
`local -n` target, the name arguments of `read`, `unset`, `getopts`,
`mapfile`, `readarray`, `printf -v`, `complete -F`, `compgen -F`, `wait -p`
and `test -v`, and a bare `trap` handler. Every other argument is text.

The reader also claims `declare -i` values and the names in quoted `let`
operands. The oracle script claims neither, and no file read differs on them.

These read unknown with a position: `eval` and quoted `trap` text,
`${!x}` and `${!prefix*}`, computed command names, name arguments and `-n` targets, the arguments of
`type`, `hash`, `command` and `builtin`, and `alias` text.

## Oracle corrections

The oracle script was corrected while the reader was written, where its own
rules disagreed with what bash does. It now reads names inside `extglob`
patterns, which `shfmt` keeps as text. It reads `unset w[$i]`, which `shfmt`
splits into several literals. It no longer claims a computed `printf -v` name,
a `declare +f` flag or the `]` after `[ -v`.

## Rename proof

`TestBashOccurrencesRenameAgreesWithBash` renames exactly the reported ranges of
five seeded scripts. `bash --pretty-print` and the printed output of each then
equal the originals after the same whole word replacement. bash 5.3.20 ran it.

## Limits

The rules were fitted on the three projects above. Two held-out MIT projects,
asdf-vm/asdf at `a391bbe6efbc607885e93b51f576bced7aff48b8` and pyenv/pyenv at
`d6a923f58d9485b3302df1a9dafa1364cca30d41`, gave 19 files read of 20 accepted
and 1,449 ranges with 0 missing and 0 extra. Their first run showed one extra,
which was the `unset w[$i]` oracle error. The held-out set is small.

A skipped file gives no ranges, so a rename across scripts must check the
skips. Names another file or the environment reads are not listed. Comment and
string counts have no native grade.

## Reproduce

Install `mvdan.cc/sh/v3/cmd/shfmt@v3.15.0` into a temporary folder. Check out
each project at its commit into one folder per project, outside this
repository.

```sh
python3 -I calibration/oracles/lang-library/lp2-152/native.py "$SHFMT" "$CORPUS" > bash.jsonl
FATHOM_LP2152_INPUT="$PWD/bash.jsonl" \
  go test -count=1 -v ./pkg/lang/view -run '^TestBashOccurrencesAgreeWithShfmt$'
```
