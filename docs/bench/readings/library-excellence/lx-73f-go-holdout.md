# LX-73f Go closure holdout under F162 and F164

**PASS on three subjects.** The first two supplied 122 native seeds
against the required 146, and the cohort widened under the written
F162 supply rule before any product process ran. Earlier preparation
stopped once on an instrument classification under F159. One subject
supplied three complete closures in the best product configuration.
For both cgo settings, the complete shares were 119 of 176 (67.6%) on
Darwin amd64, 119 of 178 (66.9%) on Darwin arm64, 127 of 172 (73.8%) on
Linux amd64 and Linux arm64, and 128 of 173 (74.0%) on Windows amd64.

The widened preflight cleared on `darwin/arm64/cgo0` with 178 native
seeds, in descending counts of 108, 56 and 14. The fixed native floor was
146 pooled and at least 25 in each of two subjects. The preflight found
5,522 unambiguous file verdict pairs against the required 2,000 and
retained the first two subjects' measured native results by digest.

The independent operator ran one product observer process and graded it
once offline on `c94a481722bdb7b1df800faf0f269fd13e042867`. The best
native configuration yielded 119 graded complete closure pairs, with
descending counts of 62, 54 and 3. The best product configuration,
`windows/amd64/cgo0`, yielded 128 pairs, with descending counts of 71,
54 and 3. Both clear the product floors of 30 pooled and at least five
in each of two subjects. Across all ten configurations the grader
compared 1,240 complete closure pairs and 5,522 file verdicts. It
recorded zero verdict disagreements, zero missing or extra closure files
and zero definite product verdicts on native-invalid files.

The recorded development yield was 41.4%. The best product
configuration in this holdout yielded 74.0%. Later projections use the
lowest recorded yield, currently 41.4%.

## Results by configuration

The count triples are sorted in descending order for each measurement.

| Configuration | Native seeds pooled | Native seed counts | Graded complete closure counts | Candidate file verdict pairs | Graded file verdict pairs | Complete share |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| `darwin/amd64/cgo0` | 176 | 106, 56, 14 | 62, 54, 3 | 587 | 558 | 67.6% |
| `darwin/amd64/cgo1` | 176 | 106, 56, 14 | 62, 54, 3 | 587 | 558 | 67.6% |
| `darwin/arm64/cgo0` | 178 | 108, 56, 14 | 62, 54, 3 | 587 | 562 | 66.9% |
| `darwin/arm64/cgo1` | 178 | 108, 56, 14 | 62, 54, 3 | 587 | 562 | 66.9% |
| `linux/amd64/cgo0` | 172 | 102, 56, 14 | 70, 54, 3 | 587 | 546 | 73.8% |
| `linux/amd64/cgo1` | 172 | 102, 56, 14 | 70, 54, 3 | 587 | 546 | 73.8% |
| `linux/arm64/cgo0` | 172 | 102, 56, 14 | 70, 54, 3 | 587 | 546 | 73.8% |
| `linux/arm64/cgo1` | 172 | 102, 56, 14 | 70, 54, 3 | 587 | 546 | 73.8% |
| `windows/amd64/cgo0` | 173 | 103, 56, 14 | 71, 54, 3 | 587 | 549 | 74.0% |
| `windows/amd64/cgo1` | 173 | 103, 56, 14 | 71, 54, 3 | 587 | 549 | 74.0% |

The verified operator aggregate `READING-LX-73f-F162-HOLDOUT.md` has
SHA-256 `c81da2f61cb5ae83e4dba6e0cc37364fc34ea7233df467a48419b78bc43adcf9`.
