LX-46 T26 first-slice verdict: PASS

The standalone `facts` command composes reader output, capability states,
resources, inventory, direct dependencies and link disclosures. This slice
carries only closed scalar facts and the unresolved reasons that belong to
them. It counts deferred link sites. It leaves the syntax-check section
unavailable pending LX-3 and names that gap in each document. Dependency
trust stays off.

The mixed-source tests compare the facts document to the public source
views in default and `-values` modes and verify the provisional schema. The dependency comparison selects the
complete expected set from the public dependency reader, independently of
extract. It includes the explicit Dockerfile.authors witness.
They check value withholding and equality of every guide example with its
proof fixture. The pinned composition replay matches all source projections
on 20 trees and 293 files, including one and four worker output. The replay
uses up to 15 eligible tracked paths sorted within each subject's recorded
scope. Its verified Git blob manifest has SHA-256
`74db4ce28c527339fb5a09bf213a3bf88e99783520b09ec261b7453e7113aeab`.
Extract uses the same sibling context, and the known unreadable Actions file
keeps its skip reason. No replayed dependency set is trusted. A bracketed path refused by the
dependency reader is disclosed at that path. The facts report still
carries the admitted Python and Dockerfile dependency rows in both
modes, with the same edges and unknowns as the public dependency view.

| Proof | Pinned population | Fail | Unknown |
| --- | ---: | ---: | ---: |
| R1 written base image without a digest | 86 Dockerfiles | 70 | 16 |
| R4 written workflow write grant, empty allowlist | 134 workflows | 62 | 72 |
| R10 base registry ceiling | 86 Dockerfiles | 0 | 86 |

The pinned replay recounts distinct files with literal written registry facts.
Six of 86 Dockerfiles supply one, or 6.98 percent.
An unwritten registry depends on runtime configuration. R10 therefore
reports the measured ceiling. The selected GitHub Actions corpus also has
24 action metadata files outside the workflow policy denominator. The
policy replay for R1 and R4 uses the facts document's corresponding file
and its inventory entries. Both policy engines agree on all pinned
verdicts and the counts above.

The authored proof suite also grades 50 labelled source cases for
R1, 50 for R4 and 12 ceiling controls for R10. R1 and R4 each have 26
violations and 24 unknowns. Each has 20 paired single-value flips. The
alternate workflow allowlist control returns unknown for an observed write
to an allowed scope. Every unknown is typed and Conftest emits one
`unknown:` denial with exit 1. Every fail is typed with a different denial
prefix. No case returns pass.

The policy replay uses OPA v1.21.2 and Conftest commit
`744c5637a97d60d9cbc06ff41881749c2dc766b9`, built offline after a recorded
module fetch. The Conftest build stamp identifies the clean pinned source
and links OPA v1.21.2. The offline command and its zero exit are in the
replay receipt, and the rebuilt bytes match the replay binary. The
standalone release binary matches its published
digest.

## Later proof fixtures

R2 and R3 wait for the Kubernetes resource read. R5 needs the written
commit-pin decision. R6 and R7 need the admitted resource value tables and
their own native coverage. R8 needs proven dependency admission. R9 takes
the exact LX-40 cycles view. Pass needs proven capability coverage and
the published syntax section.

## Replay

Run the following with paths to the exact standalone candidate, the
verified native binaries and the verified pinned snapshots.

```sh
python3 calibration/oracles/lang-library/lx46-facts/recipes.py \
  --facts-cli "$FATHOM_LANG" --opa "$OPA" --conftest "$CONFTEST" --scratch "$REPLAY"
python3 calibration/oracles/lang-library/lx46-facts/compose.py \
  --facts-cli "$FATHOM_LANG" --inputs "$INPUTS" --trees "$PINNED_TREES"
```
