LP2-151 verdict: PASS

# LP2-151: shell function fingerprints on edited scripts

Judge: GNU bash 5.3.20, `declare -f`. Program: `calibration/oracles/lang-library/lp2-151/`. Counts: `internal/extractor/testdata/lp2-151/counts.tsv`. The program also writes one line of hashes and verdicts per pair, which is too large to keep here. The test fingerprints one hand-written pair per edit kind in `testdata/lp2-151/pairs.json`, not the corpus pairs.

## Method

- Corpus: the tracked `.sh` and `.bash` files and bash or sh `#!` scripts of three projects, fetched at depth 1.
- Sample: the top level functions of each project, distinct by text, sorted by a hash of the text. The first 200 that bash accepts alone are taken.
- Edits: nine kinds meant to change layout or comments and ten meant to change the function. A hash of the text picks the place. Bash, not the kind, says whether a pair is the same.
- A function is loaded, never called. Bash parses the text alone first and it is skipped unless it is one definition with nothing outside its braces. Bash runs with `PATH=/usr/bin:/bin`, `LC_ALL=C`, and no writes, network or fork.
- An edit that bash rejects is dropped.

| project | license | commit | functions | sampled | skipped | edits rejected |
|---|---|---|---|---|---|---|
| nvm-sh/nvm | MIT | `c8b5c2ece5bd683d94467b208a48e4462e4ba5b3` | 1148 | 200 | 3 | 306 |
| bats-core/bats-core | MIT | `76427d91811320feb57b36edb6107ef6791af692` | 287 | 200 | 0 | 376 |
| pyenv/pyenv | MIT | `d6a923f58d9485b3302df1a9dafa1364cca30d41` | 292 | 200 | 4 | 401 |

## Result

| mark | bar | measured |
|---|---|---|
| edited function pairs | at least 2000 | 7645 |
| equal fingerprints where bash prints different functions | 0 | 0 of 2930 |
| layout and comment edits that keep the fingerprint | at least 0.99 | 3941 of 3974 (0.9917) |

- The 3974 are the layout and comment pairs that bash prints the same and whose original has a fingerprint. 31 changed it and 2 lost it.
- 61 of the 600 sampled functions have no fingerprint (unread). Their pairs are not in the 3974. Counting their 92 bash-equal layout pairs as not kept gives 3941 of 4066, 0.969.
- The changed cases seen are blanks and line breaks inside `$(...)` or on one line of a `case`. The reader keeps those bytes, so it reports a change where there is none. It never reports the reverse here.
- No reader bug was found, so no further project was drawn.

## Not proven

- Functions only. A change outside a function is not compared.
- Other edits than the nineteen kinds, and nested functions, are not measured.
- Bash 5.3 is the only judge.
