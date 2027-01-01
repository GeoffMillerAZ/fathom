# LP2-57b: the `ignored` verb against git check-ignore

Both runs compare the status, file and line with `git check-ignore -v -n --no-index`, git 2.54.0 on macOS. Global and system configuration, `core.excludesFile`, `info/exclude`, `core.ignorecase` and `core.precomposeunicode` are off.

## Pinned projects

| Project | Revision | Paths | Probe paths | Deciding patterns | Nested ignore files | Unknown | Disagree |
|---|---|---:|---:|---:|---:|---:|---:|
| git/git | dec13ab65fd1 | 6048 | 1167 | 358 | 36 | 0 | 0 |
| godotengine/godot | 1d0a6fe97e8e | 15785 | 1285 | 327 | 14 | 0 | 0 |
| grpc/grpc | 90197fab3733 | 11913 | 1049 | 245 | 39 | 0 | 0 |
| microsoft/vscode | c9bc07416343 | 22344 | 589 | 132 | 32 | 0 | 0 |
| nodejs/node | 9f404b4d96e6 | 59979 | 1764 | 534 | 57 | 0 | 0 |
| vercel/next.js | d03fbbe612da | 52056 | 14264 | 4254 | 337 | 0 | 0 |
| Total | | 168125 | 20118 | 5850 | 515 | 0 | 0 |

No sample: every tracked name is a path, except a name that differs from another only in case. Each project is rebuilt as empty files with its real `.gitignore` files. Probe paths are made from each pattern line in four shapes. A deciding pattern is one file and line that git named. Rerun from `calibration/oracles/lang-library/lp2-57b` with `go run . -bin <fathom-lang> -work <temporary directory>`. The counts are in `record.json` there.

## Generated pairs

`TestIgnoredAgreesWithGitCheckIgnore` makes 10,000 pairs from a fixed seed and runs git on them each time. There are 2,000 each with a negation, a class, `**`, a trailing slash and an escape. No definite answer differs. 11 are unknown (0.0011), all from `**` right after a literal.

On 2027-01-01 the generated pairs reproduced the same 11 unknowns and zero disagreements on Git 2.54.0 after
isolating the Git environment. A separate test set `GIT_DIR` and `GIT_WORK_TREE` to another temporary directory
and verified it remained uninitialized. Unit tests also covered a parent that disappears or refuses a listing.
The pinned projects were not rerun.

## What the measurement changed

The first run disagreed on 8 pairs. git 2.54 does not let `**` cross directories in `a**/x` or `!/a**`. The matcher first did, because it read the glob from the end of the literal prefix. Where the two readings differ the answer is now unknown.

## Not proven

- Only git 2.54.0 was run. From memory, and not checked, other git versions may read `**` after a literal the other way.
- Case folding (`core.ignorecase`) is not evaluated. A checkout that folds case can ignore more.
- Paths under a link, inside a nested repository and missing paths are covered by unit tests only.
