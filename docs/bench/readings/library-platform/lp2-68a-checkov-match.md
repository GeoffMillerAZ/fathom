# LP2-68a: closed below its bar, the second reading missed with 42 of 412 checks unknown (0.102) against 0.10

The table shows a third reading at 41 of 415 (0.099). It was taken after the reader learned the lists that the second
one missed. The plan allows one more reading after a miss, so the second one decides and the family stays experimental.

The `checkov-resource` links are compared with Checkov 3.2.500's own calls. They stay experimental.
No check disagrees with Checkov. The rules came from the misses of earlier readings.

## Result

| Measure | Bar | Third reading | Without the last project | First reading |
|---|---|---|---|---|
| Checks with a native match | at least 40 | 318 | 315 | 304 |
| Python checks with a native match | at least 15 | 283 | 283 | 272 |
| YAML checks with a native match | at least 15 | 35 | 32 | 32 |
| Native pairs of check and block | at least 500 | 8765 | 8398 | 7943 |
| Links that are not native pairs | 0 | 0 | 0 | 0 |
| Native pairs absent without an unknown | 0 | 0 | 0 | 0 |
| Share of checks that read unknown | at most 0.10 | 0.099 (41 of 415) | 0.097 (40 of 412) | 0.145 (58 of 401), missed |

4878 pairs are linked. The other native pairs belong to checks that read unknown.

On the seven projects of the first reading, 40 of 401 checks read unknown. The projects read before this
reading are development data for the repair, so their share is not proof on unseen code.

## The added projects

`jalcalaroot/johan-cloud-policies` (MIT) was added for the second reading, which missed. Two of its checks name their
types by a list bound at module level of the same file. The view now reads such a list, so it is development data too.

`bizidwassim-design/policy-as-code-starter` (MIT) was chosen for this reading before anything was run on it. It is the
first result of a repository search for `checkov custom policies`, in search order, with a permitted licence, a
Terraform file and at least five files named as policies or checks that was not already a subject. It adds 3 YAML
checks and no Python check, and 1 of them reads `connection-condition`. So it says nothing new about Python checks.

A check is its file and its id. One of the 415 is a Python check that reads as no check because its id is a constant.

Unknown links by reason: duplicate-id 32, catalog-types 5, connection-condition 2, or-condition 1. A further file
reads `no-check-read` for the constant-id check.

## The rules added since the first reading

- A top-level `and` with a direct `resource_type` `within` filter, where every connection operator is `exists`, takes
  its types from the filter list and is `linked`.
- An `or` whose leaves are all attribute conditions with their own types takes the union. A leaf without types keeps
  the check `or-condition`.
- A Python provider check, or a graph check whose every type starts `provider.`, reads `provider` and names the
  provider. It adds no pair.
- A Python type list bound once at module level of the same file is read. Any use of the name or of the list that is
  not a plain read keeps the check `computed-types`.

The conformance test fails on any extra or absent pair. Its floor is 361 of 401 checks read.

## How it was taken

- Corpus: the nine projects of `calibration/oracles/lang-library/lp2-68a/subjects.tsv`, all of their custom checks
  and Terraform files, at pinned commits. `build.py` there makes the tree and lists what it leaves out. The added
  projects' Terraform files also add pairs to checks of the other projects, so every record was taken again.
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

- The values of a resource type filter are not read outside the first rule above. Links of such a check are
  `candidate`, never `linked`.
- A graph check with two direct type filters in one `and` would take the union of both lists. No check here has two.
- A graph leaf with no `cond_type` outside an `or` list is not seen by the second rule.
- `unmatched` is a decided answer, but the dependency graph still counts such a link as an undecided stop on the
  check's file. That errs to the safe side.
- Blocks inside a remote module are out of scope. Every Terraform file of the tree is taken as scanned.
