# LX-43d Go review B7 preregistration

F83 permits one reading on an expanded pool after the census
projects at least 30 attested yes pairs for both Go properties.
The [LX-43c reading](lx-43c-review-context.md) observed 7 of 86
for symbol set and 10 of 86 for signature text, with zero false yes.

The census uses the same three registered Go development cohorts.
At each pinned commit, enumerate non-merge first-parent pairs for
which Git reports a change under `*.go`. Subtract pairs already
read by LX-43c. Root commits have no pair. This uses Git history
and path changes. The review reader is not run during the census.

| Cohort | Peeled pin | Go-touching pairs | Already read | Further pairs |
| --- | --- | ---: | ---: | ---: |
| Cobra | `40b5bc1437a564fc795d388b23835e84f54cd1d1` | 522 | 25 | 497 |
| CLI | `45ffa3c668f7105e92089220d42aa64c9acbd11c` | 532 | 34 | 498 |
| Prometheus | `9ec59baffb547e24f1468a53eb82901e58feabd8` | 2,588 | 25 | 2,563 |
| **Total** | | **3,642** | **84** | **3,558** |

Two of the 86 LX-43c pairs did not satisfy the Go-path filter.
Both remain in the original panel. The additional supply is
sufficient to project 30 yes pairs for both properties.

The [frozen pool](../../../../calibration/oracles/lang-library/lx43d-review/pool.tsv)
keeps those 86 pairs in original order. It appends the 100 newest
remaining Go-touching pairs per cohort in first-parent order, with
Cobra followed by CLI and Prometheus. That gives 386 pairs and
projected yes counts of 31.42 for symbol set and 44.88 for signature
text at the observed rates. The projections choose the reading size
and are not evidence of affirmative verdicts.

Read the 386 pairs once with the disposable LX-43c contextual
comparison for the two affected Go E9 properties. Keep the B9
source-view check and grade each yes against native Go identities
and signature-token lists on the complete Go file revisions.
A missing native observation or residual cannot count as yes.
Contradictions count as false yes. Pass requires 30 native-attested
yes pairs per property and zero false yes, with the ten unchanged
prospective controls reported separately. The original 50-fixture
baseline remains in LX-43c. Preserve shipped E9 and record the first
result with every refusal and shortfall.
