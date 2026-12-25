# LP2-62c: masked coding tasks

## Verdict

MET on the fourth draw, under the rule ruled on 2026-12-24. The first reading, on the third draw, was a MISS by one function on the restore bar: 299 of 300 named tests passed after restore. `google/uuid` `NewV6` has a test that fails by chance on the unchanged module (459 of 1,000 fresh processes for `TestVersion6`).

## Rule

- Corpus: `calibration/oracles/lang-library/lp2-62c/pins.json`, each module at a version with its module sum.
- A module is admitted when `go test -count=1 ./...` passes offline on the unchanged module.
- Draw: order the listed functions by the SHA-256 of `lp2-62c`, module, path and name. Take the first 300, at most 120 from one module.
- For each: run the named tests, mask the body and drop the listed imports, run `go test -exec true` (compile and vet, no test run), run the named tests, restore, run them again.
- A named test that fails before the change counts as a miss. The third draw and earlier ran it once before.

Graded by `oracle.py` in the same folder, at most 3 modules at once. Every build and test ran with `GOPROXY=off`, natively.

## Result, fourth draw

The ruling: each named test run before the change is 10 separate runs, and any failure is a miss. A restored test has to pass only where it passed before. The corpus has three modules the first reading did not have: `tidwall/gjson`, `sirupsen/logrus` and `mitchellh/mapstructure`.

Twelve of 15 modules admitted. `golang.org/x/mod`, `spf13/pflag` and `tidwall/gjson` failed admission and were not replaced. `gjson` failed `TestJSONString` in a second run by hand. At most 69 functions came from one module.

| Measure | Bar | Read |
|---|---|---|
| listed functions drawn | 300 | 300 |
| modules | 3 | 12 |
| packages that build when masked | 0.99 | 300 of 300 (1.000) |
| a named test fails when masked | 0.90 | 288 of 300 (0.960) |
| named tests pass in all 10 runs before | | 298 of 300 |
| restored tests pass where before passed | all | 298 of 298 |

- Misses before the change: `google/uuid` `NewV6` and `yuin/goldmark` `New`. Both count against the masked share.
- `goldmark` `New` also failed after restore. The failing run was not recorded, so the cause is unknown. Three later runs of its 14 named tests passed.
- The ten other masked bodies that no named test caught: `chi` `contextKey.String` and `HeaderRouter.Route`, `cobra` `Command.Usage`, `logrus` `Entry.Bytes` and `Logger.level`, and five `constraint*` functions of `Masterminds/semver`. They are uses that do not check the function.
- Left out by name over the admitted modules: 196 `ambiguous-method`, 4 `build-constrained`.
- Output SHA-256 over the admitted modules: `c4a4e41a4ae8bc05526d76a05340c791e990ceadb2821d80ccf44a4901e6aff7`. Each module gave equal bytes on a rerun.
- The run took 17 minutes with 3 modules at once. A 3-case trial ran first and its cases were reused.

## Result, third draw

Ten modules admitted. `golang.org/x/mod` needs the network in its tests and `spf13/pflag` fails vet on the toolchain used, so both are left out. At most 86 functions came from one module.

| Measure | Bar | Read |
|---|---|---|
| listed functions drawn | 300 | 300 |
| modules | 3 | 10 |
| packages that build when masked | 0.99 | 300 of 300 (1.000) |
| a named test fails when masked | 0.90 | 292 of 300 (0.973) |
| named tests pass before the change | | 300 of 300 |
| every named test passes when restored | all | 299 of 300 |

- Output SHA-256 over the admitted modules: `5d332a4dc322c542cae86f577e07aafb9a3c0e372cec2c4781d68e8259940596`. Each module gave equal bytes on a rerun.
- The eight masked bodies that no named test caught: `chi` `contextKey.String` and `HeaderRouter.Route`, `cobra` `Command.Usage`, and five `constraint*` functions of `Masterminds/semver`. They are uses that do not check the function.
- Most functions left out in methods are `ambiguous-method`.

## Earlier draws

The rule was not stated before the first draw. It was fixed after it, so neither the third nor the fourth draw is a reading on a wholly unseen corpus.

| Draw | Modules | Drawn | Passed before | Built | Named test failed | Passed restored |
|---|---|---|---|---|---|---|
| 1 | 7, not checked | 300 | 240 | 242 | 239 | 240 |
| 2 | 8 admitted | 276 | 276 | 276 | 272 | 275 |
| 3 | 10 admitted | 300 | 300 | 300 | 292 | 299 |
| 4 | 12 admitted | 300 | 298 | 300 | 288 | 298 of 298 |

- Draw 1 admitted two modules whose tests do not pass offline. It also counted a panic in package setup as a build failure. It missed all bars.
- Draw 2 changed the build check to compile without running and admitted only passing modules. It was short of 300, so two modules were added.
- `NewV6` also failed after restore in draw 2.
- The third draw admitted 10 of 12 modules. At most 86 functions came from one module. 292 of 300 masked bodies failed a named test. Its output SHA-256 was `5d332a4dc322c542cae86f577e07aafb9a3c0e372cec2c4781d68e8259940596`.
- The listing rules did not change between draws.

## Not proven

- A use in a test does not prove that the test checks the function.
- Admission ran each test suite once, so it does not catch a test that fails by chance.
- 10 passing runs before do not prove that a test never fails by chance.
- The numbers are for one platform and one toolchain (go1.27.4, darwin/arm64).
