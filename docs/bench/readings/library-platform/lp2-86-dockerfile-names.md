# LP2-86: Dockerfile stage, ARG and ENV names against BuildKit

Judge: `github.com/moby/buildkit` v0.35.2, packages `parser` and `instructions`
(`calibration/oracles/lang-library/lp2-86/judge.go`).

Corpus: every file named `Dockerfile*`, `*.dockerfile` or `*.Dockerfile` in the projects below, with no sampling.
Each file is copied to a file named `Dockerfile` and read by `fathom-lang extract`. A file agrees when the stage
aliases in order, the number of stage symbols, the sorted `ARG` names and the sorted `ENV` names all match.

| Project | Commit | Files | BuildKit accepts | Read complete | Wrong before | Wrong after |
|---|---|---|---|---|---|---|
| moby/buildkit | `6cb726f20eda` | 61 | 48 | 47 | 10 | 0 |
| moby/moby | `4a555486e7a7` | 29 | 29 | 29 | 2 | 0 |
| docker-library/postgres | `5f4fd2610c1a` | 22 | 20 | 20 | 10 | 0 |
| prometheus/prometheus | `3633f9285bfd` | 2 | 2 | 2 | 0 | 0 |
| docker/awesome-compose | `2fee7d3e736c` | 35 | 35 | 35 | 0 | 0 |
| docker-library/python | `89e9db243d3a` | 42 | 40 | 40 | 2 | 0 |
| docker-library/golang | `a7395c6849d5` | 31 | 28 | 28 | 12 | 0 |
| nodejs/docker-node | `bfa129e664ab` | 27 | 24 | 24 | 0 | 0 |
| Total | | 249 | 226 | 225 | 36 | 0 |

"Before" is the same comparison with the reader as it was before this change.

## Bar

- Same names in every file that reads complete: met, 0 wrong of 225.
- At least 0.95 of the files read complete: met, 225 of 226 accepted files (0.996). Over all 249 files, 230 read
  complete (0.924). The 230 include 5 of the 23 files BuildKit rejects.

## Limits

- The one accepted file that reads incomplete is BuildKit's own `env` parser fixture. It has an `ENV` value with
  an unbalanced quote, which the parser stage of BuildKit accepts.
- Files BuildKit rejects are not compared. The reader does not promise to reject them.
- A name outside letters, digits, `_`, `.` and `-` is not written, and the file reads incomplete.
- Line numbers of the names are not judged here.
- Audit finding D1 was already fixed before this change. The `repeated-base` fixture holds it.
