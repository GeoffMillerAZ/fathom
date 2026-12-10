# LX-70b · Initial native preflight

LX-70b initial native preflight verdict: INCONCLUSIVE

The F113 native-only preflight supplied 69 gradeable file/provider-package
importing pairs against the fixed floor of 300. Ten serialized native arms
completed successfully. The preflight ended before any product build or read.

| Subject | Gradeable pairs | Completed arms | Failed arms | Erroneous loaded roots |
| --- | ---: | ---: | ---: | ---: |
| gopass | 65 | 5 | 0 | 0 |
| sqlc | 4 | 5 | 0 | 0 |
| **Pooled** | **69** | **10** | **0** | **0** |

The native oracle used the F111 serialized test overlay under race, exact
subject toolchains, and five fixed configurations with tests loaded, cgo off
and workspace mode off. Three capacity pauses occurred between arms. The
operator retained the completed arms and did not repeat them. These ten arms
predate the F121-R5 cache guard.

F118 widened the cohort while keeping the original floor. The
[widened preflight](lx-70b-go-exposure-a3-preflight.md) records the added
native supply. The
[original public source manifest](../../../../calibration/oracles/lang-library/lx70b-holdout/_reference/testdata/lx70b-holdout-public/PUBLIC-SOURCES.sha256)
binds the published instrument.
