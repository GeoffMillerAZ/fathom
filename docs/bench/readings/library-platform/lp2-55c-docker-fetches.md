# LP2-55c verdict: PASS

# What a Dockerfile downloads

`fathom-lang extract` was compared with BuildKit's parser for `ADD` and with
`mvdan.cc/sh` for `RUN`, on 32 public projects at pinned commits. It read 1,330
files selected by Dockerfile name.

| Measure | Result | Bar |
|---|---:|---:|
| Native remote `ADD` sources | 212 | at least 40 |
| With a checksum or a commit | 81 | at least 10 |
| `ADD` integrity classes that agree | 212 (1.000) | all |
| Reported `ADD` sources that BuildKit does not show | 0 | 0 |
| Native download commands | 1,116 | at least 200 |
| Piped to a shell | 33 | at least 20 |
| Native commands found | 1,081 (0.969) | at least 0.95 |
| Reported commands that are not native | 0 | 0 |
| Misses outside an instruction that reads unknown | 0 | 0 |

## Where fathom says less

- 6 `ADD` sources read kind unknown. Their integrity class agrees. The oracle
  compares these on the class alone.
- 3 commands read `piped_to_shell` unknown where the oracle reads no.
- 8 commands read `verification` unknown where the oracle reads absent.
- 35 commands are missed. Each lies in an instruction that reads unknown. The
  three projects with misses read unknown mostly for `RUN` after `SHELL`.

## Left out of the table

- 52 files that `extract` does not classify as a Dockerfile. The oracle reads 5
  remote `ADD` sources and 12 download commands in them. Counting those 12 as
  missed gives 0.958 found, and they have no unknown instruction.
- 16 files that BuildKit's parser refuses.
- 1 `RUN` instruction that `mvdan.cc/sh` cannot read.

## Limits

- `verification` says that a check command is in the same instruction. It never
  says that the check covers the file.
- The oracle and the reader share the lists of shells, wrappers and check
  commands. Agreement does not show that the lists are complete.
- The corpus has no case for some wrapper options. Unit tests cover those.

## Oracle

`calibration/oracles/lang-library/lp2-55c` holds the program and `subjects.json`
with each project and commit. Check each one out under its subject name in one
folder, then run it from the oracle folder:

    go run . -bin FATHOM_LANG -corpus DIR -v

Two runs gave byte-equal output, SHA-256
`43aa1af2839d10acc8128e43dc8efbf6e18cabf2b58676baf7f5052e2a64a983`.
