# LP2-67a: the module interface against terraform-config-inspect

Date: 2026-12-23. Test: `TestModuleInterfaceAgreesWithConfigInspect`. Verdict: the bar is met.

## Subjects

Eight public projects, pinned by commit in `calibration/oracles/lang-library/lp2-67a/subjects.tsv`. A module is the
root or a `modules/*` folder that has a `.tf` file. Under `pkg/lang/iac/testdata/interface` each module keeps only
the `.tf` files that declare a variable or an output, unchanged, and each project keeps its licence. No module
folder of the pinned commits held an override, `.tf.json` or `.tofu` file, so the filter drops none. A file with a
syntax error and no declaration would have been dropped, and config-inspect was not run over the dropped files.

The projects were chosen to reach the required and sensitive counts of the bar. The first five tried had 102
required and 2 sensitive inputs, with every module equal, and were replaced.

## Oracle

`terraform-config-inspect` at `v0.0.0-20260904064934-75d64de68c31`, in its own Go module. Regenerate from that
folder with `GOWORK=off go run . <testdata/interface> > <testdata/interface>/config-inspect.json`. It writes names,
type kinds and flags, no values.

## Result

| Measure | Bar | Read |
|---|---|---|
| Modules | 60 | 67 |
| Inputs | 600 | 1649 |
| Required inputs | 200 | 612 |
| Sensitive inputs | 30 | 31 |
| Outputs (8 sensitive) | 200 | 415 |
| Partial modules | at most 0.10 | 0 |
| Modules that differ, either direction | 0 | 0 |

## Not proven

- The sample has no partial module. Unit tests cover override, JSON syntax, syntax error and duplicate names.
- config-inspect does not report `nullable`, lines or `.tofu` files. Unit tests cover them.
- The sensitive count clears the bar by one.
