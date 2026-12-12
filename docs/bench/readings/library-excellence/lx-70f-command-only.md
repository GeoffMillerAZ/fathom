LX-70f count: COUNTED

# LX-70f · What the kit commands alone keep

The LX-70a exposure report shows 165 of app-kit's 256 files and
967,980 of its 1,639,779 bytes (59.0 percent) under proof `entry`.
That class means the kit's command reached the file first, so it is an
upper bound on what the command alone keeps. This reading counts the
exact figure: the files whose only closure reason is (b), the
dependencies of the command the repository runs out of the mirror.
It recommends nothing.

## Method

For each kit, `bash scripts/kit-closure.sh --kit K --reasons`, then
every path whose every reason line is `b`. Bytes are `wc -c` of each
file. The mirrors are unchanged since the LX-70a baseline
`dbd7d443b5a54d73fc6da8be405d5a01c4beb2df` (`git diff` of
`third_party/` is empty), and `bash scripts/kit-needs-check.sh
--exposure` reproduces the LX-70a totals byte for byte: app-kit 249
proven, 7 declared, 165 `entry`; agentic-kit 171 proven, 21 declared,
2 `entry`.

## Counts

| Kit | Mirror files | Mirror bytes | Kept only for (b): files | Bytes | Share of bytes |
|---|---:|---:|---:|---:|---:|
| app-kit (`cmd/appkit`) | 256 | 1,639,779 | 162 | 816,976 | 49.82% |
| agentic-kit (`cmd/release-notes`) | 192 | 1,306,003 | 1 | 6,695 | 0.51% |

Reason lines in the closure output: app-kit 77 `a`, 204 `b`, 153 `c`,
12 `d`. agentic-kit 152 `a`, 2 `b`, 41 `c`, 16 `d`, 48 `e`, 7
`include`.

### app-kit by directory

Directories relative to `third_party/app-kit/`, by bytes. The six
directories under `appkit/ui/themes/` are one row.

| Directory | Files | Bytes |
|---|---:|---:|
| `internal/designadapt` | 63 | 293,658 |
| `cmd/appkit` | 18 | 93,184 |
| `internal/designconvert` | 6 | 62,467 |
| `appkit/ui/themes` (6 theme directories) | 14 | 48,350 |
| `internal/twplus/index` | 5 | 42,826 |
| `internal/designassets` | 6 | 40,542 |
| `internal/adoption` | 9 | 36,865 |
| `internal/designevidence` | 4 | 29,780 |
| `appkit/ui/motion` | 4 | 28,114 |
| `internal/designattempts` | 3 | 24,891 |
| `appkit/ui/chat` | 6 | 22,393 |
| `appkit/catalog` | 2 | 13,316 |
| `internal/designreceipts` | 2 | 12,916 |
| `internal/matdash` | 1 | 9,643 |
| `appkit/cli/command` | 4 | 8,297 |
| `appkit/cli/theme` | 2 | 8,238 |
| `appkit/ui/router` | 2 | 8,016 |
| `appkit/cli/output` | 3 | 7,091 |
| `internal/twplus/normalize` | 1 | 6,620 |
| `appkit/search` | 1 | 5,493 |
| `internal/twplus/embed` | 2 | 4,845 |
| `internal/twplus/schema` | 2 | 4,167 |
| `internal/twplus/parse` | 1 | 3,635 |
| `internal/tailwind` | 1 | 1,629 |
| Total | 162 | 816,976 |

### agentic-kit by directory

| Directory | Files | Bytes |
|---|---:|---:|
| `cmd/release-notes` | 1 | 6,695 |

The file is `cmd/release-notes/main.go`. Its sibling `fragments.go`
also carries reason (c), named by `.fathom/observations/O1384.md` and
`docs/plans/append-points.md`.

## Every use of each command here

Found with `git grep` for the command paths and names outside
`third_party/`.

app-kit `cmd/appkit`:

- `scripts/ui-css.sh:246` builds it. `scripts/ui-css.sh:253` runs
  `gen` (tokens to the theme stylesheet). `scripts/ui-css.sh:260` runs
  `css` (the input stylesheet to `cmd/fathom/ui/app.css`). The script
  runs from `task ui:css` (`Taskfile.yml:430`) and as `scripts/ui-css.sh
  --check` (`docs/app-kit.md:681`, `:689`). `--check-sources` exits at
  `scripts/ui-css.sh:223`, before the build.
- The adoption check: `go run ./cmd/appkit adoption check -root ../..`
  from the mirror (`docs/app-kit.md:693`, also cited at `:143`).
- No other use. `cmd/appkit-mcp` matches the search but is another
  command, outside the mirror.

agentic-kit `cmd/release-notes`:

- The changelog check: `release-notes -check` (`Taskfile.yml:517`,
  task `changelog-check`).
- Also found: the release roll, `release-notes -roll x.y.z -date D`
  and `release-notes Unreleased` (`docs/design/append-points.md:55`,
  `CHANGELOG.md:507`, and the mirror's own intent-release skill).
- Also found: instructions to run `-check` before handoff
  (`.claude/skills/add-language/SKILL.md:71`,
  `docs/design/language-breadth.md:2351`), and 21 files under
  `docs/assessments/` and `calibration/` that record a past `-check`
  run.

## What it does not claim

The count is of closure reasons on these two mirrors at this tree. It
says nothing about which `cmd/appkit` subcommands reach which files,
and nothing about another repository. Whether a kit should offer a
smaller command is the owner's decision.
