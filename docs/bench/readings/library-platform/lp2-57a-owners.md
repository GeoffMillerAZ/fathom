LP2-57a verdict: PASS

# LP2-57a: CODEOWNERS answers against `hmarr/codeowners`

Bar: at least five pinned projects, 300 rules, 20,000 paths, 1,000 paths where a later rule overrides an earlier one
and 200 with no rule. The winning line is equal for every definite answer, and at most 0.05 are unknown.

Grade: `calibration/oracles/lang-library/lp2-57a/main.go`, a module of its own with `github.com/hmarr/codeowners`
v1.2.1. It runs the built `fathom-lang owners` over every tracked file of the projects in `subjects.json`. Besides the
winning line it compares the status, each handle and which owners are addresses. Only the CODEOWNERS file of each
project is read. A rerun gave the same `record.json`.

| Project | Rules | Paths | Overridden | No rule | Unknown |
|---|---|---|---|---|---|
| Azure/azure-sdk-for-python | 128 | 56,997 | 56,056 | 62 | 0 |
| DataDog/datadog-agent | 1,262 | 35,526 | 27,240 | 0 | 265 |
| apache/airflow | 124 | 16,276 | 600 | 6,417 | 0 |
| envoyproxy/envoy | 383 | 15,997 | 306 | 5,078 | 0 |
| home-assistant/core | 2,349 | 31,949 | 10 | 3,059 | 0 |
| open-telemetry/opentelemetry-collector-contrib | 762 | 14,671 | 14,295 | 0 | 0 |
| Total | 5,008 | 171,416 | 98,507 | 14,616 | 265 |

Disagreements: 0. Unknown share: 0.0015. All 265 are `directory-under-wildcard`. The reference refused no line.

The offline test `TestOwnersAgreeWithReferenceMatcher` checks the recorded totals against the bar and sums each
project's path, override, no-rule, unknown and disagreement counts. Only a new run of the grader against the pinned
projects can establish the full counts, including the 5,008 rules and zero disagreements.

The 2027-01-01 replay reconstructed 375 sampled rules across six projects with a placeholder for each owner.
Of 375 probe paths, 342 agreed on both the winning line and whether the rule had an owner or there was no rule.
The other 33 returned the pinned unknown reason. Separate fixtures check that a linked rule directory cannot
supply owners, hide an unreadable higher priority location or override an earlier choice.

## Where the reference and this matcher differ

- `hmarr/codeowners` lets a wildcard in the last segment, such as `src/x*`, own the files under a matched directory.
  The product matcher does not, and GitHub documents only `docs/*`. These paths read unknown.
- A bare `/`, `**/`, an empty segment, `***` and a `#` inside a pattern read as lines that are not evaluated.

## Limits

- The reference is another reading of GitHub's rules, not GitHub.
- The documentation examples in the fixtures were written from memory of the page, with owners and paths of our own.
  They were not compared with the page during this row.
- No project here has an owner written as an address or a line that is not evaluated. Only the fixtures cover those.
- Whether a handle exists or has write access is not checked. GitHub skips such owners.
- A handle is printed as written. A secret written as a handle would be printed.

## Closure

`pkg/lang/pathrules` links no package outside the standard library. `pkg/lang` does not import it and stays at 81.
