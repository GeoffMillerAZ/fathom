# Vera, Probe and the code-search peers, and what fathom takes from them

Created: 2026-12-20.
Status: a reading of public repositories on 2026-12-20, with one small caller check run on two public projects. Peer claims
are the vendors' own unless a line says measured.
Decisions it drove: rows BEN-12, FCT-12, FCT-13, UND-M4 and UND-8, one more arm on LAB-M2d, and notes on futures F87 and F95.
The order is in `docs/plans/realignment.md`, "Peer features, placed".

## Verdict

Vera and Probe find code. Fathom resolves relations and checks claims. The overlap is small, and neither replaces the other.
Fathom's plainest gap is ranked search over code, which it can test without embeddings. The stronger competitors are the graph
builders, first codebase-memory, which claims type resolution for 11 language families with no outside indexer.

## Depth, tool by tool

| Tool (version read) | Computed by rule | From a model |
|---|---|---|
| Vera 2.5.0 (e687a9b) | Parsed symbols, keyword ranking, calls matched by name only with case ignored | An embedding model in the default ranking. A language model only for optional query expansion |
| Probe 0.6.0-rc351 (25ece27) | Keyword ranking over parsed blocks with no index. Typed references only through the user's language server | An optional agent. No embeddings by default |
| fathom 0.26.0 | Typed edges native for Go and CUE, through SCIP elsewhere, governing rules, proof | None by default |
| `fathom-lang` (main at de82d632c) | Facts per file with a measured level per dialect, file links. No ranked search and no cross-file callers | None |

## What was measured

Callers of every function, as (file, enclosing function) pairs.

| Subject | Tool | Found | Precision | Precision, names defined more than once |
|---|---|---|---|---|
| chi v5.2.1, 170 Go functions | grep | 452 of 452 | 0.571 | 0.401 |
| chi v5.2.1, 170 Go functions | Vera | 452 of 452 | 0.490 | 0.329 |
| chi v5.2.1, 170 Go functions | fathom, direct edges | 452 of 452 | 1.000 | 1.000 |
| chi v5.2.1, 170 Go functions | fathom, with interface dispatch | 452 of 452 | 0.911 | 0.732 |
| requests v2.32.5, 104 Python functions with unique names, no SCIP | Vera | 312 of 312 | 1.000 | not tested |
| requests v2.32.5, 104 Python functions with unique names, no SCIP | fathom | 307 of 312 | 0.981 | not tested |

Limits:

- The Go key is `go/types`, which fathom also uses, so that row is a consistency check and not an independent grade.
- The Python set holds unique names only, which is the easy case for a name match.
- Nothing here measures search quality, speed or agent outcomes.
- The scoring scripts were scratch and are not committed. This table closes no plan row.

## What fathom takes, and what the records changed

The first draft of this reading ranked seven ideas by appeal. Checking them against the records changed the order of most of
them. Codes B1 to B7 are that draft's. Ratings are value / effort / risk, 1 to 5.

| Code | Idea, source | Rating | Where it went | Why there |
|---|---|---|---|---|
| B7 | Report the context a tool leaves behind, CodeGraph | 3 / 1 / 1 | BEN-12, before BEN-M7 | Cells run without it cannot be compared later. CodeGraph reports fewer tokens processed and about 80% more left resident |
| B4 | Compare with built-in type inference, codebase-memory | 4 / 2 / 1 | FCT-12, after PU-M11 | Free, and it tests whether the SCIP setup step is needed |
| B1 | Ranked code search with no model, Probe and Vera | 4 / 2 / 1 to read, 3 / 3 / 3 to build | UND-M4 now, UND-8 deferred | The build needs an index, which the table freeze blocks. Lookups already read level with grep (V-N1), so a better rank is not yet a better outcome |
| B2 | Say when not to use the tool, Vera | 3 / 1 / 2 | One more arm on LAB-M2d | That row already tests stanza wording, and it waits on spend |
| B3 | Name a search partner, Semble | 3 / 1 / 1 | F95 and PU-M3 | The arm already exists and lacked a candidate |
| B6 | Show the receiver on a guessed caller, Vera | 2 / 2 / 1 | FCT-13, deferred behind PU-C1 | PU-C1 sets common names apart first and may be enough |
| B5 | Do not send the same code twice, Probe | 1 / 3 / 3 | Not scheduled, note on F87 | RO-M19 read repeats at 0.40% of Bash and Read bytes against a 1% bar |

Refused again: embeddings in the store (ADR-041, ADR-049 decision 8), a first-party agent or chat (non-goals), dead-code
verdicts from name matches (LX-R8), and a pattern verb (LX-R5, use ast-grep).

## Sources

- Vera: <https://github.com/VeraTools/vera>. Its routing check raised correct tool choice to 75%, from 50% with its older skill
  and 38% with none, on 8 probes with 3 repeats.
- Probe: <https://github.com/probelabs/probe>.
- Semble and its public retrieval suite, 1,251 tasks as Vera counts them: <https://github.com/MinishLab/semble>.
- codebase-memory: <https://github.com/DeusData/codebase-memory-mcp>.
- CodeGraph: <https://github.com/colbymchenry/codegraph>.
