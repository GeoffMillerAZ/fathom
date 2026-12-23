# LP2-62c: masked coding tasks

## Verdict

MISS by one function on the restore bar. The other bars were met in the third draw. One drawn function, `google/uuid` `NewV6`, has a test that fails by chance on the unchanged module (1 failure in 2,000 runs of the version 6 tests), so it did not pass after the body was restored.

## Rule

- Corpus: `calibration/oracles/lang-library/lp2-62c/pins.json`, each module at a version with its module sum.
- A module is admitted when `go test -count=1 ./...` passes offline on the unchanged module.
- Draw: order the listed functions by the SHA-256 of `lp2-62c`, module, path and name. Take the first 300, at most 120 from one module.
- For each: run the named tests, mask the body and drop the listed imports, run `go test -exec true` (compile and vet, no test run), run the named tests, restore, run them again.
- A named test that fails before the change counts as a miss.

Graded by `oracle.py` in the same folder. Every build and test ran with `GOPROXY=off`, natively.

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

The rule above was not stated before the first draw. It was fixed after it, so the third draw is not a reading on an unseen corpus.

| Draw | Modules | Drawn | Passed before | Built | Named test failed | Passed restored |
|---|---|---|---|---|---|---|
| 1 | 7, not checked | 300 | 240 | 242 | 239 | 240 |
| 2 | 8 admitted | 276 | 276 | 276 | 272 | 275 |
| 3 | 10 admitted | 300 | 300 | 300 | 292 | 299 |

- Draw 1 admitted two modules whose tests do not pass offline. It also counted a panic in package setup as a build failure. It missed all bars.
- Draw 2 changed the build check to compile without running and admitted only passing modules. It was short of 300, so two modules were added.
- `NewV6` also failed after restore in draw 2.
- The listing rules did not change between draws.

## Not proven

- A use in a test does not prove that the test checks the function.
- Admission ran each test suite once, so it does not catch a test that fails by chance.
- The numbers are for one platform and one toolchain (go1.27.4, darwin/arm64).
