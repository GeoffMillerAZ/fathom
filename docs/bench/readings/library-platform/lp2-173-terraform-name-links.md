# Terraform name links against `tofu validate` (LP2-173)

Read with OpenTofu 1.13.13 (`tofu init -backend=false`, `tofu validate -json`) and
`calibration/oracles/lang-library/lp2-173/oracle.py`. A module is the root of a
repository or a directory under `modules/`. Every module validated unchanged.
Each declaration was renamed alone. The lines where tofu then refused a name are
the native references.

Sample: per module, the declarations with the smallest sha256 of `file:line`, at
most 150 (vpc), 40 (eks) and 20 (network). Child modules with callers give up to
a third of that to outputs.

| Project (Apache-2.0) | Commit | Modules | Renames | Refused | Refused and all missing | Native references | Linked | Missing unchanged |
|---|---|---|---|---|---|---|---|---|
| terraform-aws-modules/terraform-aws-vpc | de96717 | 3 | 233 | 216 | 216 | 467 | 467 | 0 |
| terraform-aws-modules/terraform-aws-eks | f057d60 | 8 | 308 | 258 | 258 | 422 | 422 | 0 |
| terraform-google-modules/terraform-google-network | 42394da | 18 | 242 | 215 | 215 | 334 | 334 | 0 |
| total | | 29 | 783 | 689 | 689 | 1223 | 1223 | 0 |

The network project was read once, after the code was final. The bar (300 native
references linked, 200 refused renames missing, no missing on an unchanged
module) is met.

Case digests: vpc `2b5f6a96`, eks `8096b8e6`, network `89a41cc0`.

## Not shown

- A rename tofu did not refuse is not graded. Most are declarations nothing reads.
- The oracle renames `locals` entries only at two spaces of indent.
- No subject has a `.tofu`, `.tf.json` or override file, a `check` block or an
  ephemeral resource that was graded here. Unit tests cover those.
- The offline record leaves out output renames. It states no call name. It keeps
  every second rename of each project, to stay a small file.

## Dot-prefixed files

A module can be present without loading any of its configuration files.
A visible call to `./child` still links to that directory when its only
file is `.old.tf`. An output declared there cannot satisfy a read of
`module.visible.x`. The directory name itself carries no such rule.
For example, `.internal/outputs.tf` can declare a usable output.

Five local cases compared `fathom-lang links -family terraform -jobs 1`
with OpenTofu 1.13.13 on darwin/arm64, with network access denied.
Each case used a fresh directory. Read links before running OpenTofu.
For module calls, run `tofu get` and compare the names and directories
in `.terraform/modules/modules.json`. Run `tofu validate -json` in
each root. None needs a provider.

| Case | Native answer and matching links |
|---|---|
| Read `var.old` from `.old.tf` and `var.active` from `vars.tf` | Only the first read has an undeclared input variable. |
| Call a child from both `.old.tf` and `main.tf`. Read the child outputs described above. | The hidden call is absent. The visible calls to `child` and `.internal` load. Only the output in `child/.old.tf` gives an unsupported attribute. |
| Set a different source in `.old_override.tf` | The original call loads its child. No diagnostic. |
| Put an empty object in `.old_override.tf.json` | The original call loads its child. No diagnostic. |
| Set a different source in `.old_override.tofu` | The original call loads its child. No diagnostic. |

The fixture checks are in `TestTerraformNameLinks` and
`TestTerraformModuleLinks`. These cases contribute no additional native
renames to the table above. They do not establish support for reading
ordinary `.tofu` or `.tf.json` declarations.
