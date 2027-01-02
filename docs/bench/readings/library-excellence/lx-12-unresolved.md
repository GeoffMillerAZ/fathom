# LX-12 Unbound references

LX-12 verdict: MISS

## Ring 1 census (2027-01-01)

The [fixtures](../../../../calibration/oracles/lang-library/lx12/cases.json)
list the file, source and every intentionally unbound or dynamic position.
The [replay](../../../../calibration/oracles/lang-library/lx12/census.py)
takes a `fathom-lang` binary and checks the fixture set against the public
ring. It reads the 17 files with `extract -walk` and the tree with `links`.
The extra Chart.yaml supplies the sibling evidence for Helm. No fixture runs.

The baseline at `9d3a5804db84b7e2fd6495ac610116f58c66dac8` accounted for
26 sites as follows. These controls establish where the reader can explain
an occurrence. They do not establish whole-dialect coverage.

| Dialects | Sites | File evidence | Tree evidence |
| --- | ---: | --- | --- |
| C, C++, Go, JavaScript, Python, Rust, TypeScript | 14 | Both calls on one line survive. The local control has a key. No reason is given for the unbound calls. | No call outcome |
| C#, Java | 4 | Same call lines. The declared method and the absent method both lack a target key. | No call outcome |
| Dockerfile | 1 | `docker.copy_from` at line 3, `expression` | No target |
| Docker Compose, GitHub Actions | 2 | The written targets survive. | `name-not-declared` at line 5 in each file |
| Kubernetes | 1 | Service account at line 5 | `needs-render` |
| Kustomize | 1 | Resource path at line 4 | `target-not-in-tree` |
| Terraform | 1 | Variable reference at line 2 | `name-not-declared` in the module |
| Helm | 1 | Template include at line 4 | A `reads` outcome at the same line does not prove the include target. |
| CloudFormation | 1 | No edge or explanation for the undeclared Ref at line 6 | No target |

`Reference.ToKey` records a unique same-file key or name match. In particular
a bare call and a class-qualified declaration can differ. An empty key alone
cannot prove a missing declaration. File evidence, tree status and language
binding remain separate. The CloudFormation change below was the only
difference on the 17 controls. The file result and `extract -rows` now
identify the Ref at line 6 with its resource owner and no operand text.

## CloudFormation local logical IDs

Before the change we required exact agreement for every accepted file.
The comparison checks occurrences, preserves the other fields of each file
result and rejects extra edges and operand text.

CloudFormation unresolved records agreed on 810/815 files, with 5 native rejections and 0 outside dispatch.

All 92 literal source misses across 53 templates agree by owner, edge, line,
multiplicity and reason. The other 757 accepted files have zero misses on
both sides. The baseline reported none of the 92. There were no extra
disclosures. Removing only the new disclosures left the full public file
results unchanged on all 810 accepted templates.

| Registered subject | Templates | Rejected | With misses | Ref | GetAtt | DependsOn |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| aws-cloudformation-templates | 298 | 1 | 9 | 8 | 12 | 0 |
| serverless-application-model | 192 | 0 | 19 | 30 | 11 | 0 |
| serverless-patterns | 286 | 0 | 24 | 1 | 24 | 5 |
| powertools-lambda-python | 34 | 4 | 1 | 0 | 1 | 0 |
| Total | 810 | 5 | 53 | 39 | 48 | 5 |

The reader reports `not-declared-in-source` for a literal name missing
from the relevant declarations in the template. A Ref can name a parameter
or resource. GetAtt and DependsOn name resources. Condition and the first
If operand name conditions. The four subjects contain no missing conditions,
so only the hand-listed YAML and JSON controls exercise those misses.
A transform may supply a name at deployment. Of the 92 sites, 34 occur in
templates with a Transform. The source report makes no deployment claim.

The decoder counted 8,807 bound occurrences, 719 pseudo-parameter uses and
26 nonliteral or invalid operands outside the missing-literal count.
The partial grade covers resource and output sites. It excludes substitution
patterns, other sections, computed names and effective bindings after
transforms. [LX-30](lx-30-cloudformation.md) separately measures locations of
nested templates. No CloudFormation service or deployment is involved.

The scalar controls follow the pinned YAML decoder, including short tags,
quoted booleans and plain alphanumeric IDs such as `009` and `1e3`.
The public `extract -rows` output joined the line 6 Ref to `stack.App`
by symbol index and left `raw` empty. `TestRowsCorpusReading` rebuilt
all 810 accepted file results losslessly, including 8,446 reference rows
and 110 unresolved rows. The latter include 18 pre-existing disclosures.

The library imports 81 non-standard packages at the T19 limit. The CLI's
260 non-standard dependencies were identical to the baseline. The stripped
darwin/arm64 binary grew from 54,244,978 to 54,261,506 bytes (+16,528).

## Reproduction

Use the four [registered revisions and sparse paths](../../../../calibration/corpus.d/cloudformation.yaml)
under one directory by repository basename. With the interpreter that has
cfn-lint 1.52.1 installed, run `test_unbound.py` and then
`unbound.py CORPUS BASELINE CANDIDATE` under
[calibration/oracles/cfn-lint](../../../../calibration/oracles/cfn-lint/unbound.py).
Build each CLI with Go 1.27.3, `CGO_ENABLED=0`, `-trimpath` and
`-ldflags='-s -w'`. The oracle visits all 2,325 candidates and excludes
1,510 non-templates before comparison. Short-form tags may decode to
strings without a mark. Their typed container retains the tag mark. A
zero line cannot match. The controls remove and duplicate rows, change
the owner, line or reason and inject raw operand text.
