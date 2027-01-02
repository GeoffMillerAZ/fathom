LX-30 verdict: PASS

# Nested CloudFormation templates

This verdict covers nested stack and application declarations on the four
[pinned subjects](../../../../calibration/corpus.d/cloudformation.yaml).
It requires exact source sites and local template pairs, explicit unknowns
elsewhere, exact external input records and zero extra links. Both capability
grades remain partial. Deployment, rendering, general template validation,
SBOM, review and transitive closure are outside the measurement.

| Subject | Native templates | Rejected | Outside dispatch | Parents | Linked | Unknown | Inputs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| aws-cloudformation-templates | 298 | 1 | 0 | 6 | 0 | 12 | 12 |
| powertools-lambda-python | 34 | 4 | 0 | 1 | 0 | 1 | 1 |
| serverless-application-model | 192 | 0 | 0 | 4 | 0 | 5 | 5 |
| serverless-patterns | 286 | 0 | 0 | 8 | 20 | 0 | 0 |
| Total | 810 | 5 | 0 | 19 | 20 | 18 | 18 |

The `resolved_link_sites` evidence is 20/38 (18 unknown, 0 ungraded, 0 disagreed).

AWS SAM CLI 1.171.0 found all ten nested stacks and ten applications.
The standalone tree linked those same 20 children with zero extras.
Fifteen computed locations need rendering. Three application identifiers
refer outside the tree. One has a literal version classified as a tag.
The two remaining identifiers and all computed locations have unknown pins.
All 18 inventory sites match extracted facts by path, entity, field and line.
No location text or version is needed in these records.

| Input records by file | Selected | Matched | Native rejected | Outside dispatch |
| --- | ---: | ---: | ---: | ---: |
| CloudFormation files | 815 | 810 | 5 | 0 |

The file denominator includes every recognized template and every decode
rejection, including files with no sites. The decoder excluded 1,510
non-templates from 2,325 candidates. A replay after c4500435a compared the complete
`extract` file records for all 2,325 paths, using the same native selection.
The only changed record was `homepage/install/sar/scoped_down_iam.yaml`.
Its whole mapping is indented. It now reads as a template with two IAM
resources. All 810 native templates reached the reader, and none of the
other 1,515 paths was claimed as CloudFormation.
Only the serverless-application-model tree returned exit 0 for both tree
commands. The other three returned partial reports with exit 1. They
skipped 47, 22 and 1,371 paths respectively in table order, including
binary, ambiguous, unreadable and size-limited files. No nested parent or
local child was skipped. Unread files cannot establish absence.

## Replay

1. Use the four registered commits, sparse paths and subdirectories. Run
   `calibration/oracles/cfn-lint/cfn_oracle.py` with cfn-lint 1.52.1,
   `-subject ROOT -out defs.json -xref-out pairs.json -summary-out stats.json -files-out templates`.
   Run `sam_probe.py -xref PAIRS` from the serverless-patterns root offline.
   Compare the two nested edge kinds only. The other subjects have no local pairs.
2. For each file in `templates`, use the same native decoder. Walk Resources
   for AWS::CloudFormation::Stack and AWS::Serverless::Application. Record
   the logical ID and the key line of Properties.TemplateURL or
   Properties.Location. Separate relative paths, expressions and application
   mappings with and without a literal three-part version.
3. Run `fathom-lang links -family cloudformation` and `fathom-lang inventory`
   with `-root ROOT -max-bytes 512MiB -deadline 12m` on each full checkout
   scope. Compare multisets including the edge, source key and line, target
   path and template key or unknown reason. Compare each
   `cloudformation-template` record including pin class, value class and
   blank reference to the native sites. Cross-check the source in
   `fathom-lang extract -root ROOT PATH...` over the templates.
4. Run the race tests matching `TestCloudFormationLocation` and
   `TestCloudFormationTemplateLocations` in `./pkg/lang/view` and
   `./cmd/fathom-lang`. These add deletion and refusal cases, JSON, YAML,
   query withholding, malformed pins and conflicting path evidence.

Two independent `fathom-lang keys` runs emitted byte-identical catalogs.
The 376 templates include `cloudformation.Location` and
`cloudformation.TemplateURL` as provisional classes. The digest is
`sha256:923aed1623d0ec6fa66131f9971dca894dd23d69990ced830d6b8af9f463aa5d`.
The fixture `pkg/lang/testdata/lx30/inputs.yaml` exercises both keys.

The stripped darwin/arm64 CLI uses the same 260 nonstandard packages as
7d916999e with Go 1.27.3, CGO disabled, `-trimpath -ldflags='-s -w'`.
The build grew from 54,228,050 to 54,244,818 bytes (+16,768).
