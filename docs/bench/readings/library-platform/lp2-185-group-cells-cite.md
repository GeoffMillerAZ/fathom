LP2-185 verdict: PASS

# Two capability cells cite committed readings

No new measurement was taken. `TestGroupCellsCiteReadings` reads the numbers
from both readings, compares them with the generated table and fails on a copy
of either reading with one digit changed.

| Cell | Before | After | Reading | Number |
|---|---|---|---|---|
| Java `occurrences` view | unmeasured | proven | `lp2-47d-java-occurrences.md` | 1,176 of 1,176 read files |
| GitLab CI `links` | unmeasured | partial | `../library-uplift/gitlab-ci-links.md` | 558 of 5,596 sites, 0 disagreed |

The Java grade covers three projects and no held-out repository.

The GitLab CI `closure`, `cycles` and `paths` views stay unmeasured. They are
capped, because no reading covers them. This replaces the closing section of
`gitlab-ci-links.md`, which kept `links` unmeasured for lack of that cap.

`lx-2-debt.json` loses the Java `occurrences` row and gains three GitLab CI view
rows on LX-40, which the parity gate requires for a capped view.
