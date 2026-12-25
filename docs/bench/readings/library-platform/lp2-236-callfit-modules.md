LP2-236 verdict: PASS

`iac.ReadModuleCallMisfits` against `tofu validate`, OpenTofu 1.10.6, after `tofu init -backend=false`.

The cases are hand-written and built by `callCases` in `pkg/lang/iac/module_calls_test.go`: three layouts, the plain, `count` and `for_each` call forms, nine faults and nine sound changes each. No third-party module is in the sample.

| Cases | tofu invalid | tofu valid | callfit rows agree |
|---|---|---|---|
| 162 | 81 | 81 | 162 |

The OLD tree of all 162 cases validated when the answers were written. The stored answers are in `pkg/lang/iac/testdata/modulecalls/tofu.json`. Run `FATHOM_LP2_236_TOFU=<tofu> go test ./pkg/lang/iac -run TestTerraformCallMisfits` to ask tofu about the NEW trees again.

Not measured: public module trees, argument types and provider requirements.
