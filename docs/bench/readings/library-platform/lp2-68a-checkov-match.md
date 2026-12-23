# LP2-68a: the bar was missed, 58 of 401 checks read unknown (0.145) and the bar allows 0.10

The `checkov-resource` links are compared with Checkov 3.2.500's own calls. They ship as experimental.

## Result

| Measure | Bar | Reading |
|---|---|---|
| Checks with a native match | at least 40 | 304 |
| Python checks with a native match | at least 15 | 272 |
| YAML checks with a native match | at least 15 | 32 |
| Native pairs of check and block | at least 500 | 7943 |
| Links that are not native pairs | 0 | 0 |
| Native pairs absent without an unknown | 0 | 0 |
| Share of checks that read unknown | at most 0.10 | 0.145 (58 of 401), missed |

4226 pairs are linked. The other native pairs belong to checks that read unknown.

A check is its file and its id. One of the 401 is a Python check that reads as no check because its id is a constant.

Unknown links by reason: duplicate-id 32, connection-condition 10, or-condition 9, catalog-types 3, not-read 3. A
further 3 files read `no-check-read`, and one of them holds that Python check.

The conformance test fails on any extra or absent pair. It also fails when fewer than 343 of 401 checks are read.
That number is a regression floor. It is not the bar.

## How it was taken

- Corpus: the seven projects of `calibration/oracles/lang-library/lp2-68a/subjects.tsv`, all of their custom checks
  and Terraform files, at pinned commits. `build.py` there makes the tree and lists what it leaves out.
- Truth: `record.py` there. Python checks are recorded at `BaseCheck.run`, so a check that returns UNKNOWN is kept.
  Graph checks are recorded at `BaseGraphCheck.run`.
- `records.tsv` there holds one line per check: its pair count and the digest of its pairs.
- A `count = 0` block is a native pair and is linked. Checkov calls a Python check on it, which returns UNKNOWN and
  leaves no report line, and reports it for a graph check.
- A `not_exists` resource condition returns every block it does not name in a third list, and Checkov's solver says
  they are ignored. Those are not recorded.
- Rerun: `python3 -I build.py OUT`, then
  `FATHOM_CHECKOV_CORPUS=OUT go test ./pkg/lang/view -run TestCheckovLinksAgreeWithCheckovRuns`.
  Without the variable the test skips.

## Not proven

- The values of a resource type filter are not read. Links of a check with a filter are `candidate`, never `linked`.
  The conformance test finds no extra pair, so no check in this corpus has a filter narrower than its types.
- `unmatched` is a decided answer, but the dependency graph still counts such a link as an undecided stop on the
  check's file. That errs to the safe side.
- Blocks inside a remote module are out of scope. Every Terraform file of the tree is taken as scanned.
