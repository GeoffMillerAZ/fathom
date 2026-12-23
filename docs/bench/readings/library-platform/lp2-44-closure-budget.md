# LP2-44: closure budget re-read

Command: `go list -deps -f '{{if not .Standard}}x{{end}}' PKG | grep -c x`
Toolchain: `go1.27.4`, `darwin/arm64`. Counts are build and toolchain specific.

| Package | Non-standard packages |
|---|---|
| `pkg/lang` | 81 |
| `pkg/lang/view` | 83 |
| `pkg/depgraph/compose` | 92 |
| `pkg/lang/change` | 93 |

`packageBudget` stays 81 and binds `pkg/lang` and `pkg/lang/iac`. `pkg/lang/change`
is outside it. `TestChangeClosure` holds it to what `compose` and `view` link
plus itself, with the same forbidden set.
