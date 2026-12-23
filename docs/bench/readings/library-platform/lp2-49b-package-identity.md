LP2-49b verdict: PASS

# LP2-49b: package identity against the native tools

Go and npm met the bar. `cargo` is `ecosystem-unmeasured` from this landing:
it had one disagreement.

## Method

`calibration/oracles/lang-library/lp2-49b` reads the subjects in its
`subjects.json` at their pinned revisions and compares every URL with the native
tool at the importing package. Its README gives the commands and the rules. The
native record is `record.json.gz`. Go 1.27.4, npm 11.19.0 and Cargo 1.100.1 were
used. All subjects were pinned before the native comparison ran. Cargo pins
newer than the reader handles gave few or no URLs, so more subjects were added
while only the reader's URL counts had been seen.

## Result

A pair is one name and version. The bar is zero disagreements, at least 100
agreed pairs and at least three subjects. The second table is the share of
external edges that carried a URL when the record was made.

| Ecosystem | Sites | Agree | Disagree | Unread | Agreed pairs | Subjects | Bar |
|---|---|---|---|---|---|---|---|
| go | 2775 | 2737 | 0 | 38 | 253 | 4 | met |
| npm | 448 | 421 | 0 | 27 | 134 | 6 | met |
| cargo | 270 | 269 | 1 | 0 | 114 | 5 | not met |

| Ecosystem | External edges | With a URL | Share |
|---|---|---|---|
| go | 4656 | 4567 | 98.1% |
| npm | 1065 | 900 | 84.5% |
| cargo | 1086 | 1063 | 97.9% |

The reader now gives no Cargo URL, so its current Cargo share is zero.

## The Cargo disagreement

In `ripgrep`, `crates/globset/src/serde_impl.rs` imports `serde` and the reader
gave version 1.0.210. `cargo metadata --locked` lists no `serde` dependency for
`globset`, because the dependency is optional and its feature is off. No other
name or version was offered. The rule fixed before the run counts a missing
dependency as a disagreement, so it was not changed after the grade. A later
reading could run the tool with all features, on new subjects.

## Unread sites

- Go: the file is in no build for darwin, linux or windows.
- npm: 25 sites in `nest`, where `npm ci` refused the lockfile's peer
  dependencies. 2 sites in `hugo` with no lockfile.

## Limits

The reading compares names and versions at the pinned revisions. It does not
prove that a registry holds the package or that a build fetches it.
