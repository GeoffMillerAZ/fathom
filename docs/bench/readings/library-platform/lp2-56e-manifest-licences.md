# LP2-56e: declared licences against cargo metadata and npm query

Grade: `calibration/oracles/lang-library/lp2-56e/record.py` writes what `cargo metadata --all-features --locked`
(cargo 1.100.1) and `npm query` (npm 11.19.0) print, for the projects of `pins.json`. Then
`FATHOM_LP2_56E_CORPUS=<record> go test ./pkg/lang/view -run '^TestManifestLicencesAgreeWithNativeTools$' -v`
grades the readers. The record holds written values and stays out of the repository.

## Result

No definite answer differs from the native field.

| Measure | Bar | Read |
|---|---|---|
| Projects, npm and Cargo | 5 each | 6 each |
| Manifests, npm | 150 | 1,211 |
| Manifests, Cargo | 150 | 3,736 |
| Cargo licences inherited from a workspace | 30 | 171 |
| Lockfile entries compared | 2,000 | 13,060 |
| Distinct expressions | 10 | 67 |

| Population | listed | custom | by-file | legacy-form | none-written | unknown |
|---|---|---|---|---|---|---|
| Cargo manifests | 3,423 | 0 | 3 | 306 | 4 | 0 |
| npm manifests | 318 | 0 | 0 | 1 | 886 | 6 |
| npm lockfile entries | 10,137 | 6 | 0 | 1 | 2,916 | 0 |

| Project | Commit | Manifests | Native lockfile entries |
|---|---|---|---|
| npm/cli | `7acc37758c66` | 473 | 13,016 |
| lerna/lerna | `28d09c00e46d` | 403 | 2,339 |
| open-telemetry/opentelemetry-js | `a1964c49a33c` | 62 | 1,753 |
| nestjs/nest | `4f555bf9f80a` | 55 | 1,815 |
| axios/axios | `c044b62edc4e` | 7 | 1,282 |
| babel/babel | `82e6e99b5d33` | 211 | 1,031 |
| BurntSushi/ripgrep | `4649aa970061` | 61 | |
| clap-rs/clap | `ac5fda6a799e` | 463 | |
| nushell/nushell | `9d9b5bd62f81` | 1,044 | |
| astral-sh/uv | `5fa93ac02c84` | 739 | |
| zellij-org/zellij | `af1cb35679f9` | 677 | |
| lapce/lapce | `b012cef46674` | 752 | |

## Not proven

- The Cargo manifests include every dependency that `cargo metadata` lists. A crate that two projects use counts twice.
- The 6 unknown manifests are fixtures that do not parse. `npm query` prints no licence for them.
- 39 version 1 lockfiles (7,007 native entries) and one lockfile with merge conflict marks are refused and not graded.
- `npm query` could not read one file of npm/cli. It is not graded.
- `npm query` prints one node for a link and its target. The record gives the link what was printed for the target.
- The corpus had no custom or by-file npm manifest. Those classes are proven on the fixtures only.
- A package that a workspace holds only through `[patch]` or a path dependency of a tree outside the root is not tried.
- The grade used the library with raised tree limits. The CLI keeps the default limits.

## Legacy Cargo controls

A separate local comparison used Cargo 1.98.1 with
`cargo metadata --offline --no-deps --format-version 1` on eight fixtures.
Seven accepted manifests or workspaces supplied nine package records. The
remaining manifest used `[project]` with edition 2024 and Cargo refused it.
The reader reports `unsupported-project-edition` there. It also withholds a
decision when the legacy table needs the edition from another manifest.

`TestReadManifestLicences` checks the legacy table, modern table precedence,
file and absent declarations, source lines, and the workspace licence at
zero, one and two intermediate directories under `crates/**/unit`.
The recursive member match already shipped in `bd7595708`. This control
covers both table names. A workspace root without a package stays outside
the package records.

Cargo reports a licence string verbatim. Fathom classifies a slash form as
legacy only when every part names a listed SPDX licence. The independent
check in `TestNativeCargoLegacyAgreement` rejects unknown and empty parts,
an embedded expression and an incorrect class on a valid list. These local
controls do not regrade the pinned corpus above.
