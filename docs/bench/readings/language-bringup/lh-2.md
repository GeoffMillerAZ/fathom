# LH-2. Go, Python and Compose version evidence

Base d435237ef. The reader and oracle trials cover all 22 enrolled fixtures
in these three tables. The bar in [LH-2](../../../plans/language-harness.md)
is conjunctive, applied separately to each range. Only the first version of a
range is exercised. These small construct tests make no whole-language,
runtime, dependency or language-level claim.

| Table | Ranges meeting the construct bar | Remain unmeasured |
|---|---|---|
| Go | 1.0–1.8, 1.9–1.12, 1.13–1.17, 1.18–1.21, 1.22, 1.23, 1.26 | 1.24–1.25 |
| Python | 3.8–3.9, 3.10, 3.11, 3.12–3.13, 3.14 | 3.0–3.4, 3.5, 3.6–3.7 |
| Docker Compose | None | 1, 2.0–2.4, 3.0–3.9 |

## Oracles and exceptions

- Go 1.27.3, go/types with Config.GoVersion. All eight examples pass
  at their named release. There is no preceding Go 1 release for 1.0.
  Six of the seven other examples fail at the preceding release. The generic
  type alias also passes in 1.23 mode, so it cannot establish a 1.24 boundary.
- CPython 3.14.7, ast.parse with feature_version. All eleven examples parse
  in current mode. The seven examples starting at 3.8 or later pass in
  their named mode and fail one minor earlier. Earlier ranges lack both
  controls within the selected 3.7+ emulation window. Grammar emulation
  does not run historical interpreters.
- Docker Compose 5.1.4, config with interpolation disabled. Two examples
  resolve the expected web service. The deploy example retains two replicas.
  The top-level v1 service is refused and the reader exposes only a file root.
  Current validation cannot establish a historical Compose version boundary.

The reader check requires complete extraction, a known clean syntax result,
and exact symbol kinds, names and order including file and module roots.
The initial test expected only source declarations. After accounting for
the roots, the unchanged tables failed at twelve ranges. Independent examples
held out from the enrolled comparison exercise an integer range, guarded
mapping pattern and a service with three replicas. Negative controls use an
invalid Go assignment, broken Python syntax and a list in place of services.
The deployment control runs no images.

## Integration challenge

The initial projection moved from 15 to 27 proven ranges out of 54, with
no increase to the number of fully measured tables. This exposed a false
positive for a Python lower bound and for a numeric TOML field. Reproduction
also found that selecting one cohort tripped the global fixture count.
The regression controls require the following.

- A finite table cannot attest an open upper tail. A bound such as
  `>=3.14` stays version-unmeasured. An unresolved packaging operator gives
  unknown when its minimum is measured. A non-string field gives a gap.
  Quoted keys containing literal dots, arrays of tables and headers under
  those arrays give no declaration. Ordinary dotted paths retain their
  source position.
- A selected replay checks its own fixture and validates inventory outside
  the subtest. The reading binds fixture bytes, oracle and both range ends.
- The CLI reports Go 1.22 and Python 3.12 as proven. Go 1.25, Python 3.15
  and Compose 3.0 stay version-unmeasured.

## Reproduce

From the repository root with the recorded tools, compare the output of
`python3 -I calibration/oracles/lang-library/lh-2/judge.py` with
`pkg/lang/testdata/lh-2/native.json`. The gate replays these answers bound to
fixture digests, and checks Go releases directly. Run
`go test -race -count=1 -run 'Test(Pilot|FactsDeclaredVersions|FactsPilotBoundaries|DialectsPrintsCohorts)' ./pkg/lang ./pkg/lang/view ./cmd/fathom-lang`.

LH-2 pilot measured
