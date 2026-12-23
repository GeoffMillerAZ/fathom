# LP2-50c: hazard classes against native parsers

Date: 2026-12-23. Result: the bar is met on the recorded scope.

## What was compared

`change.ReadHazards` against two native parsers run on both sides of each recorded change.

- Workflow jobs, permissions blocks, action references and workflow images: `@actions/workflow-parser` 0.3.61.
- Base images: BuildKit 0.33.1 parser and instruction parser, with global ARG defaults applied.

The order is restated in `record.py` from GitHub's documentation. It spells out every permission scope and what `read-all` and `write-all` grant it. Only a full commit SHA is a fixed pin. An image ranks untagged, tag, digest.

The pairs are modified files from the history of public repositories. `calibration/oracles/lang-library/lp2-50c/records.jsonl` holds project, commit, path, the two blob ids and the native verdicts. No file text is committed.
The grade fetches the blobs from github.com into a temporary directory, so it needs the network.
A file over 40000 bytes is left out. To stay small the record counts the changes that are no hazard and keeps only what the grade reads. Forward readings are taken first and projects take turns.

## Numbers

13 projects, 244 files, 20 of them with no change of either class.

| Count | Total | Read in reverse | Bar |
|---|---|---|---|
| Widened jobs | 81 | 0 | 60 |
| Through the workflow block | 23 | 0 | 15 |
| Changed jobs not widened | 89 | 0 | 60 |
| Weakened pins | 84 | 42 | 60 |
| Changed pins not weakened | 114 | 6 | 60 |

| Class | Native | Found | Rows | Right |
|---|---|---|---|---|
| `permission-widened` | 81 | 81 | 81 | 81 |
| `pin-weakened` | 84 | 84 | 84 | 84 |

## Not proven

- This is a development record and not a sealed holdout.
- Half of the weakened pins are commits read in reverse, which is the most the bar allows.
- A permission verdict is graded per job and not by line. A pin verdict is graded by job and both lines.
- The recorder pairs the sites of one job and name in line order, as the reader does. Where another pairing could answer differently, the reader reads unknown and the recorder grades nothing.
- Where only one side holds unlike pins, the answer is fixed but the other line of a finding follows line order.
- The recorder does not pair sites across a renamed job.
- A changed image repository or action name is not a pin move and is not reported.
- Composite action files are not in the record. A workflow that is renamed and edited reads as new jobs, and its pins are not compared.
