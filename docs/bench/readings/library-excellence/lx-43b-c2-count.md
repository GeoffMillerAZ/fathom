LX-43b C2: Go 0/84, TypeScript 0/69, JavaScript 0/56, Python 0/22 (official: load arcs, per seed, no trust); CEILING in every language.

C3 (C2-A at least 20 percent of eligible pairs) and C4 (C2-A at least 30 pairs) fail in all four oracle languages. Count B (config-ref added), the joint closure and both counterfactuals also read 0 everywhere. F85 closes LX-43b at the census. E5 and E6 stay unbuilt.

# LX-43b C2 census: reverse tree completeness on the review pool

The S0 census of LX-43b (ruling F54, kickoff Q1 to Q6). It counts, before any E5/E6 code, how many review-pool
pairs would get a complete reverse closure, which is the test selection E6 would print. No product code changes. The
counter is the opt-in test `TestLX43bReverseCensus` in `cmd/fathom-lang/reverse_census_oracle_test.go`. Its fixture
controls run by default in `cmd/fathom-lang/reverse_census_test.go`.

## Inputs

- Manifest: `calibration/oracles/lang-library/lx43-review/pool.tsv`, the committed LX-43a pool, 484 pairs from 24
  repositories. SHA-256 `76ac10a343dc459312617aa8e47a1fbea02072873f95c6b4095a894c410e22f6`. The test refuses any
  other digest.
- Commits: one bare repository per pool repository. Each holds every pair's OLD and NEW commit, fetched at depth 1 with
  full trees. No history is read. The preflight refuses a repository that lacks either commit, the OLD tree or any
  blob of the NEW tree. All 484 pairs passed it. The counter's git calls ran on git 2.54.0.
- Code: main `1783fceec` (LAND-131, which includes LX-72), go1.27.4. The stopper table is `graphStopCodes`
  (`cmd/fathom-lang/graph_codes.go`), unchanged.
- Counter source at this reading: `reverse_census_oracle_test.go` SHA-256
  `adc3456a73e5df536839f752f1f72f0e8ba12edabd810373d6fd4ef144894336`, `reverse_census_test.go` SHA-256
  `fdbce1d5ce4b4efe3c59ff62cc779b13e3ed27fae0ee5c27f599c52d83ae803e`.

## Method

- Each pair's NEW tree is materialized from `git ls-tree` and `git cat-file`. It is read once with the graph verbs'
  tree limits (`defaultTreeLimits`), untrusted and with no deadline. One graph is built per kinds selection.
- Seeds. The seeds of a language are the pair's added, modified and type-changed files (`git diff --no-renames`) that
  NEW reads with that dependency dialect. Removed files are not seeds. A changed row routes to a language by its
  dialect on NEW, or by extension when NEW has no read of it.
- Every pair is classified once per language: eligible (at least one seed), or excluded with a typed reason. The
  reasons are `no-changed-file`, `removed-only`, `seed-unread:<skip reason>` and `tree-read-error`.
- Each seed gets an unbounded reverse closure (`depgraph.Closure`, `Reverse: true`), and all seeds get one joint
  closure. `tree_complete` and each stopper's class come from `graphBuild` (`treeComplete`, `stopperClass`).
- Official C2-A (ruling Q2): the eligible pairs where every seed reads `tree_complete` under the load arcs
  (`build-input,embed,import`). A pair that also changes a file of the language that the read skipped fails closed.
  None did.
- C3 denominator: the eligible pairs, because the ruling counts "pairs with at least one eligible seed". The share of
  pairs touching the language is shown beside it.
- Count B adds `config-ref` and runs separately. Neither count bounds the other (K535). Count B reaches at least A's
  set, but it also adds stops. `addDeps` (`graph.go`) computes the unmeasured-reader stop and the tree refusal
  against the followed kinds, and a followed config-ref arc to a directory declares a node that carries
  `directory-dependency`. What holds is that an A may stopper outside B's reached set is a B may stopper. The
  counter asserts this on every closure, and `TestLX43bCountBAgainstA` pins it.
- Counterfactuals carry no bar:
  - trust-go re-reads the tree with `-trust-unmeasured go`;
  - non-code drops every may stopper on a file whose dialect has no dependency reader (README, YAML, images). This is
    computed in the counter only, and the stopper table is unchanged.

## Pairs per language

| Language | Touching | Eligible | Seeds | Excluded (typed) | Unread seeds | Tree read errors | Pairs with skips |
|---|---:|---:|---:|---|---:|---:|---|
| go | 84 | 84 | 374 | no-changed-file 400 | 0 | 0 | 0 |
| typescript | 69 | 69 | 180 | no-changed-file 415 | 0 | 0 | 26 (`not-regular`, all zod) |
| javascript | 58 | 56 | 1,195 | no-changed-file 426, removed-only 2 (lodash `dfa407db0bf5`, `aa816b36d402`) | 0 | 0 | 0 |
| python | 22 | 22 | 88 | no-changed-file 462 | 0 | 0 | 0 |

- The touching counts equal the LX-43a per-language pair counts (84, 69, 58, 22).
- One Python pair comes from curl (`b2696ac37ac7`, one seed). Python's other eligible pairs are fastapi 11 and flask 10.
- Empty, unread and skipped cases:
  - No language read an empty seed set on an eligible pair.
  - No seed went unread.
  - No tree read failed.
  - zod's 26 pairs skip symlinks (`not-regular`). They read as 78 `not-read` stoppers.
  - Byte-limit refusals show as `read-limit`: JSON in 25 Go pairs, non-code files in 4.

## Counts (share of eligible pairs)

| Language | Eligible | **C2-A (official)** | A joint | C2-B | B joint | B>A | B<A | cf trust-go | cf non-code | C3 | C4 | Call |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|---|---|
| go | 84 | **0 (0.0%)** | 0 | 0 | 0 | 0 | 0 | 0 | 0 | no | no | CEILING |
| typescript | 69 | **0 (0.0%)** | 0 | 0 | 0 | 0 | 0 | 0 | 0 | no | no | CEILING |
| javascript | 56 | **0 (0.0%)** | 0 | 0 | 0 | 0 | 0 | 0 | 0 | no | no | CEILING |
| python | 22 | **0 (0.0%)** | 0 | 0 | 0 | 0 | 0 | 0 | 0 | no | no | CEILING |

The shares are also 0 of the touching pairs. The predicted Go zero (`unmeasured-reader` on every Go file) holds on
LAND-131. It is not the only Go stopper: trusting Go leaves `go:unresolved-alias` and `go:unsupported-construct` in
all 84 pairs.

## Stoppers, ranked

Per-seed A gate (official): pairs out of eligible that each blocking entry stops. Code and non-code are separate. A
code entry is `dialect:code` on a file that has a dependency reader.

| Language | Code stoppers (pairs) | Non-code (pairs) | Other |
|---|---|---|---|
| go (84) | go:unmeasured-reader 84, go:unresolved-alias 84, go:unsupported-construct 84, json:tree-refused 59, json:unmeasured-reader 59, go:external-unpinned 50; dockerfile, typescript, javascript, json:parse-error and json:read-limit 25 each (prometheus) | unmeasured-reader 84, unsupported-construct 84, read-limit 4 | directory-dependency 59 |
| typescript (69) | typescript:unresolved-alias 69, typescript:external-unpinned 69, javascript:unresolved-alias 69, json:tree-refused 69, json:unmeasured-reader 69, json:parse-error 69, typescript:unsupported-construct 64, javascript:unsupported-construct 61, javascript:external-unpinned 41, typescript:dynamic-import 36, typescript:parse-error 33 | unmeasured-reader 69, unsupported-construct 69 | not-read 26 (zod symlinks), directory-dependency 2 |
| javascript (56) | javascript:dynamic-import 56, javascript:external-unpinned 56, json:tree-refused 56, json:unmeasured-reader 56, javascript:unresolved-alias 45, javascript:unsupported-construct 45, json:parse-error 21, typescript:unresolved-alias 21, typescript:external-unpinned 21 | unmeasured-reader 56, unsupported-construct 56 | none |
| python (22) | python:dynamic-import 22, python:missing-config 22, json:tree-refused 11, json:unmeasured-reader 11, javascript:external-unpinned 11 | unmeasured-reader 22, unsupported-construct 22 | none |

- Joint A closures, stopper nodes:
  - Non-code files stop every eligible pair. Mostly `.md` and `.yml`; Python has 12,716 `.md` stoppers from
    fastapi's translated docs.
  - Code stopper volume is led by typescript:unsupported-construct (53,128 nodes) and go:unmeasured-reader (37,927).
  - The full per-group and per-extension ranking, for A and B, is in the log.
- Joint B ranks identically.

## Counterfactuals (labelled, no bar)

- trust-go: 0 in every language. It removes only `go:unmeasured-reader` on Go files.
- Non-code classed cannot: 0 in every language. Dropping the non-code stoppers leaves no eligible pair with fewer
  than 3 distinct blocking entries (Python), 4 (Go, JavaScript) or 9 (TypeScript).

## Reader leverage, ranked

No pair is held by a single blocking entry, before or after the non-code counterfactual. Leverage is therefore the
smallest set of reader fixes that would complete some pairs. It is ranked by entries needed, with the pairs each set
would free on top of non-code files reclassed cannot.

1. Python, 3 to 4 entries:
   - `python:dynamic-import` and `python:missing-config`;
   - plus `javascript:external-unpinned` (fastapi, 11 pairs) or JSON `complete_kinds` (`json:tree-refused`/`json:unmeasured-reader`, flask, 10 pairs).
   - The pool holds only 22 Python pairs, so C4 is out of reach here whatever the readers do.
2. JavaScript, 4 entries: `javascript:dynamic-import`, `javascript:external-unpinned` and the two JSON entries
   (express, 11 pairs). lodash (24) also needs `javascript:unresolved-alias` and `javascript:unsupported-construct`.
3. Go, 4 entries: `go:unmeasured-reader`, `go:unresolved-alias`, `go:unsupported-construct` and
   `go:external-unpinned` (cobra, 25 pairs). cli (34) needs the JSON entries and directory-dependency instead of
   external-unpinned. prometheus (25) needs 22 entries.
4. TypeScript, 9 or more entries in every pair.

Across languages, JSON `complete_kinds` (`json:tree-refused` with `json:unmeasured-reader`) stops 195 of the 231
eligible pairs. It is the largest single code lever, but it frees no pair alone.

## Q5 recommendation

Official load-arc C2 is 0 percent in every oracle language, under the 20 percent floor.

- Recommendation: close LX-43b at the census as a CEILING, the LX-45 pattern. E5 and E6 stay unbuilt, and the reader
  leverage above is the ranked work that would have to land first.
- No language clears the floor, so the B4-B6 draw question (at least 30 qualifying pairs) does not arise. A draw could
  not supply them for any language on this reader: every eligible pair reads incomplete.
- F85 records LX-43b as deferred at its census ceiling. A new census must clear both floors for an oracle language before the draw reopens.

## Reproduction

1. For each pool row, fetch its two commits into a bare repository per repository:

   ```
   git init --bare <dir>/<repo>.git
   git -C <dir>/<repo>.git fetch --depth 1 <url> <OLD>
   git -C <dir>/<repo>.git fetch --depth 1 <url> <NEW>
   ```

2. Run the census. It reads every pair, so a full run takes hours: 2.8 and 3.3 hours for the two runs here.

   ```
   FATHOM_LX43B_REPOS=<dir> FATHOM_LX43B_OUT=<file.json> \
     go test -count=1 -timeout 0 -run '^TestLX43bReverseCensus$' -v ./cmd/fathom-lang/
   ```

   - `FATHOM_LX43B_ONLY=<repo,...>` restricts a run, and that report reads PARTIAL with no verdict.
   - The census runs without `-race`: a four-repository probe (86 pairs) took 621 seconds under `-race`, which projects
     to more than an hour per full run.
   - The fixture controls carry the race coverage in the default suite.
   - Default fixtures also pin the official numerator (per-seed A, never the joint count), the C3 eligible-pair
     denominator and the CEILING/GO call, and that the non-code counterfactual drops non-code stoppers only.
   - Two full runs wrote byte-identical JSON (SHA-256
     `98cd60fa64f864beb67a751d765df5a5bf6c74c4aab3d96ecc901527d27d3d18`). Their logs differ only in the two timing
     lines.
