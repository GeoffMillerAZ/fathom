LP2-56b verdict: PASS

# LP2-56b: the Cargo.lock listing against cargo metadata

Bar: at least five pinned workspaces, 1,000 native packages, 20 names held in two versions, 50 workspace members and
5 git sources. The sets are equal on name, version and source class.

Grade: `calibration/oracles/lang-library/lp2-56b/grade.py`, with cargo 1.100.1. It runs
`cargo metadata --locked --all-features` once in an isolated `CARGO_HOME` and writes `record.json`: per project the
native count, the member count and a digest of the sorted name, version and source class. The grade step reads that
record and the pinned `Cargo.lock` files, offline.

| Project | Commit | Listed | Native | Unused | Two versions | Members | Git | Sets differ |
|---|---|---|---|---|---|---|---|---|
| BurntSushi/ripgrep | `4649aa970061` | 61 | 61 | 0 | 0 | 10 | 0 | 0 |
| clap-rs/clap | `ac5fda6a799e` | 463 | 463 | 0 | 35 | 8 | 0 | 0 |
| nushell/nushell | `9d9b5bd62f81` | 1044 | 1044 | 0 | 85 | 46 | 0 | 0 |
| astral-sh/uv | `5fa93ac02c84` | 739 | 739 | 0 | 36 | 91 | 0 | 0 |
| zellij-org/zellij | `af1cb35679f9` | 677 | 677 | 0 | 68 | 21 | 0 | 0 |
| lapce/lapce | `b012cef46674` | 752 | 752 | 0 | 60 | 5 | 24 | 0 |
| total | | 3736 | 3736 | 0 | 284 | 181 | 24 | 0 |

No failure. Each byte range parsed as TOML to the entry's name and version, at the listed line.

The first run had the first five projects and no git source, with no disagreement. lapce/lapce was added for that
shortage and every project was recorded again. itertools, the third subject of the rust pins, commits no lock.

## Limits of the comparison

- The digest says whether a project's sets differ and not which entry. Naming it needs a run of cargo.
- No graded workspace has an unused patch. That listing is held by a hand-written fixture only.
- The checksum flag and the unknown marks have no native check.
- ripgrep writes lock version 3 and the other five write version 4. A test also rewrites the fixture to version 3.
- `git sources` come from one project.
