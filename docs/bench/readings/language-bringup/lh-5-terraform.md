# LH-5. Terraform construct boundaries

Three of eight registered Terraform cohorts meet the native and reader bar
at base 108bdd74a. Version support covers the listed constructs only. No
language level, syntax coverage or provider compatibility claim changes.

| Range | Evidence from the unchanged fixture and the default reader |
|---|---|
| 1.2 | The precondition reads `var.on` on line 4 of `null_resource.a`. |
| 1.3 through 1.4 | The optional attribute belongs to the full `var.a` declaration. A held-out object with a different default follows the same boundary. |
| 1.8 through 1.9 | The namespaced call is inside `output.a`. Both endpoints reject the standalone fixture. With the built-in provider declared in a second file, both pass and 1.7 rejects the first colon of `::`. |

All three require matching default-reader kinds, names and source ranges
and an error-free HCL read. The malformed control yields a symbol and an
HCL error. A symbol alone would give false assurance. The public syntax
result remains withheld.

The module iteration fixture passed 1.0.11. No native darwin_arm64
package was present in the signed 0.12.31 and 0.13.7 lists. For the
remaining four cohorts, moved, import and check, removed and ephemeral
blocks passed their native boundaries but yielded no corresponding
declaration. All five cohorts stay unmeasured.

## Replay

The pinned files under `pkg/lang/testdata/lh-5-terraform/` preserve the
initial selection, follow-up declaration, executable and archive hashes,
and 58 outcomes. Of these, 52 ran, with 28 acceptances and 24 diagnostic
results including the two missing-provider errors. Six cases lack the
required platform. Every available release also passes a common positive
and rejects a malformed configuration. Each feature requires a diagnostic
on the feature line in the preceding release. No setup failure counts.

The trial used the [signed release archives](https://releases.hashicorp.com/)
and the [published signing key](https://www.hashicorp.com/en/trust/security).
Place the ZIP files listed in `integrity.json` in a local directory.
On Apple Silicon macOS with an external TMPDIR, compare the output of
`python3 -I calibration/oracles/lang-library/lh-5-terraform/judge.py ARCHIVE_DIRECTORY`
with `answers.json`. The replay verifies digests, uses fresh temporary homes
and an offline provider mirror, denies IP networking and runs only
initialization without a backend where needed and
[validation](https://developer.hashicorp.com/terraform/cli/commands/validate).
Use `go test -race -count=1 ./pkg/lang ./cmd/fathom-lang -run 'Test(TerraformCohorts|FactsTerraformCohorts)$'`
for the reader and command checks.
