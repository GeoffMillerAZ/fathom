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
