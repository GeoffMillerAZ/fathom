# LH-1. Language and tool inventory

Measured at `f915d8db7988e9438bf103b0107ac500d1fa10af` from this checkout's direct scratch
index and three clean binaries stamped with that revision. Support, dialects,
capabilities and 26 plans agree with the frozen inputs. The replay checked
316 tracked evidence paths and reproduced the matrix, job list and dispositions.
Evidence references identify what to replay. They do not certify a fresh test.

## Counts

Each row has one disposition. The 5,573 rows include missing joins, plan
items and view dependencies. They have different units and overlap. Do not
divide the total number of proven rows by 5,573 to obtain a support rate.

| Axis | Total | Proven | Partial | Unknown | Blocked | Inapplicable | Ceiling |
|---|---:|---:|---:|---:|---:|---:|---:|
| client | 168 | 0 | 0 | 168 | 0 | 0 | 0 |
| cohort | 163 | 38 | 0 | 125 | 0 | 0 | 0 |
| contract | 55 | 0 | 0 | 55 | 0 | 0 | 0 |
| coverage | 21 | 0 | 0 | 21 | 0 | 0 | 0 |
| ecosystem | 36 | 0 | 0 | 36 | 0 | 0 | 0 |
| fact | 1666 | 208 | 67 | 1245 | 28 | 111 | 7 |
| join | 84 | 0 | 0 | 84 | 0 | 0 | 0 |
| level | 559 | 307 | 0 | 225 | 27 | 0 | 0 |
| plan | 380 | 0 | 0 | 208 | 172 | 0 | 0 |
| rules | 18 | 0 | 0 | 18 | 0 | 0 | 0 |
| surface | 43 | 0 | 0 | 43 | 0 | 0 | 0 |
| view | 2380 | 286 | 68 | 1726 | 274 | 12 | 14 |

- Support lists 97 languages and 101 tools, 46 and 77 registered respectively.
  Keep target levels separate from observed grades and applicable exclusions.
- The matrix covers 119 dialects. The registry reads 117. Swift and Justfile
  block 28 facts. The raw file has 53 explicit rows. Reading it alone loses
  66 readable dialects. Keep public projections and raw evidence distinct.
- Eight tables list 54 cohorts. Of those, 38 have construct evidence and
  16 remain unmeasured. The other 109 readable dialects have no table.
- Twenty views include two planned views. Another 43 verbs lack a view.
  The inventory records each separately without inferring new fact support.
- Across 1,836 plan rows, 1,169 were proven, 191 deferred with a trigger,
  96 skipped for other reasons and 380 open. No claimed row failed. The
  open rows include 208 eligible and 172 held. The plan retains ownership.

## Identifier gaps

The sources join only by exact identifier. The following 75 targets appear
only in support. Group identifiers can refer to several readers. A missing
join alone does not establish missing behavior.

`abap`, `android-manifest`, `angular`, `apex`, `app-migrations`, `arduino`,
`assembly`, `asyncapi`, `avro`, `blade`, `buf`, `cedar`, `clojure`, `cobol`,
`codeowners`, `conftest`, `crystal`, `d`, `dbt`, `dependency-bots`,
`devcontainer`, `dhall`, `dotenv`, `earthfile`, `ejs`, `elm`, `erb`, `erlang`,
`fortran`, `fsharp`, `gdscript`, `gemfile-podfile`, `gleam`, `groovy`,
`haml-slim`, `handlebars`, `haskell`, `json-yaml-toml`, `jsonnet`, `julia`,
`kcl`, `latex`, `less`, `liquid`, `mojo`, `nim`, `nunjucks`, `nushell`,
`ocaml`, `odin`, `pascal`, `pkl`, `prolog`, `pug`, `purescript`,
`python-manifests`, `razor`, `react`, `sass`, `scheme-racket`, `sentinel`,
`skaffold`, `sql-dialects`, `sql-migrations`, `systemd`, `tailwind`, `tekton`,
`twig`, `typst`, `vba`, `vbnet`, `verilog`, `xaml`, `xcode-project`, `zig`.

Six more targets also have a band but lack a matching matrix identifier.
They are `fathom-concerns`, `fathom-config`, `fathom-layer-packs`,
`fathom-plan-rows`, `tcl` and `vimscript`. Two readers with a band lack
a matching support target, `generic-json` and `generic-toml`. Support
classifies `templ` as a tool and its reader calls it a language. This
accounts for all 84 unresolved joins.

## Actionable work

The registered cell grader offered 1,312 candidates across six bands.
The classes were 763 replay, 329 reader and 220 resolver. Keep 44 excluded
requests visible alongside those candidates. The six missing matrix identifiers
above and two blocked readers account for eight. Each band also requests
infrastructure values, occurrences, reverse completeness, roles, version
cohorts and waivers. Those 36 requests require other evidence paths.

Prioritize partial facts and facts that would resolve the last prerequisite
of a shipped view within each band. Prefer reusable work, then measured
cost and stable identifiers. Only a separate replay can raise a view grade.

## Replay

From a clean checkout with a complete gate ingest at the same commit and
external `TMPDIR` and `GOTMPDIR`, run these commands with Python 3.12+.

```sh
python3 -B -m unittest discover -s calibration/oracles/lang-library/harness
python3 -B calibration/oracles/lang-library/harness/capture.py my-first-run
```

Use a fresh label each time. Private output under
`workspace/logs/language-harness/my-first-run/` includes the original
projections, matrix and backlog in JSON Lines, cell candidates and exclusions,
and a manifest published only after replay. The historical matrix SHA-256
is `879ee75b9a157065b05bc60cf9e34dcc92eb7f2f9781b0bc8a912931b4529c8c`. Use the measured revision
and the same plan inputs for an exact comparison. Later revisions or active
assignments can change the frontier.

LH-1 inventory reconciled
