LX-28 verdict: PASS

# Symbol ranges across six tool dialects

Of 87,585 emitted symbols on the pinned inputs, 87,347 had a corresponding
node and matched both inclusive line numbers. No graded range disagreed.
The remaining 238 symbols fall into two classes below. LX-28 allows a
classified remainder. This measures ranges for emitted symbols only.
It does not measure extraction recall, rendering or deployment behavior.

| Dialect and replay | Files | Matched ranges | What the parser marked |
| --- | ---: | ---: | --- |
| [Docker Compose](../../../../calibration/oracles/lang-library/lp2-87/lx-28.jsonl) | 77 | 489 | Document root, mapping entries and sequence items |
| [GitHub Actions](../../../../calibration/oracles/lang-library/lp2-87/lx-28.jsonl) | 353 | 4,476 | Workflow and action roots, mapping entries and steps |
| [Kustomize](../../../../calibration/oracles/lang-library/lp2-162/recorded.jsonl) | 305 | 1,559 | 305 roots, 899 resources, 189 patches, 86 images, 64 config maps and 16 secrets |
| [Helm](../../../../calibration/oracles/lang-library/lp2-165/recorded.jsonl) | 406 | 62,546 | 62,161 values keys, 177 charts and 208 dependencies |
| [Kubernetes](../../../../calibration/oracles/lang-library/lp2-164/lx-28.jsonl) | 5,287 | 9,331 | 5,395 resources or list items, 573 containers and 3,363 fact keys |
| [CloudFormation](../../../../calibration/oracles/lang-library/lp2-244/lx-28.jsonl) | 810 | 8,946 | Nodes in the four [LX-30](lx-30-cloudformation.md) template sets |

LP2-87 now checks the start of every root directly, even after a preamble.
All 430 starts also matched a second read with PyYAML. For other symbols
the start selects a mapping entry or sequence item and the end must agree.
The LP2-162 after rows and LP2-165 rows reproduced the existing counts.
The CloudFormation selection includes the indented template. It excludes
five decoder rejects before range grading. The broader historical LP2-244
sample is separate.

## Kubernetes exceptions

* The parser refused 238 of 5,287 YAML streams. Fathom emitted 80
  `K8sWorkload` symbols in those streams. There is no parser range to
  compare for any of the 80.
* Of 5,049 accepted files, those with embedded Grafana payloads contributed
  158 symbols without separate nodes in the surrounding YAML. These were
  97 panels, 25 rows, 21 variables, seven dashboards and two each of
  dashboard providers, data sources, links and provisioning records.
  All carried ranges. Their payload positions remain ungraded.

The old LP2-164 `other_symbols` count of 3,521 comprised the 158 above
and 3,363 fact keys. The replay checks each fact by field path against
the key token itself. A multi-line value does not extend the key's range.

## Reproduce

The 2027-01-01 replay used the extractor at `f1768e905` with Go 1.27.3.
The four LP2 subject lists specify 25 project runs on 23 distinct public
pins. Add the four CloudFormation pins for 27. Use the exact revisions in
each suite's `subjects.json`, with one directory per subject in `CORPUS`.
Run the following once per suite with a new output path. Existing output
resumes the run. The first five dialects used Ruby 2.6.10, Psych 3.1.0
and libyaml 0.2.1.

```sh
for n in 87 162 164 165
do
  python3 -I "calibration/oracles/lang-library/lp2-$n/grade.py" \
    "$CORPUS" "$FATHOM_LANG" "$FRESH_OUTPUT/$n.jsonl" || exit 1
done
```

For each [CloudFormation subject](../../../../calibration/corpus.d/cloudformation.yaml),
use the registered subdirectory as `ROOT` and the LX-30 decoder's
`-files-out` list as `FILES`. The bridge loads LP2-244's node matcher with
PyYAML 6.0.5 and libyaml, crossplane 0.5.8 and protobuf 7.37.1. It rejects
any change of file selection, missing extraction or range mismatch.

```sh
python3 -I calibration/oracles/lang-library/lp2-244/cloudformation.py \
  "$ROOT" "$FILES" "$FATHOM_LANG"
```
