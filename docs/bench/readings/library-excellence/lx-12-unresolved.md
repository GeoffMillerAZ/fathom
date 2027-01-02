# LX-12 Unbound references

LX-12 verdict: CEILING

All 17 ring 1 dialects explain why a recorded call or tool reference
lacks a file key. Of 46,927 such occurrences in the three pinned
comparisons, 46,925 have a source position. Two recovered C++ calls
have a reason without a defensible line.

## Disposition by dialect (2027-01-02)

The file question is whether a recorded operand has a unique symbol
key in this result. A reader can also withhold an operand and give an
explicit reason. A project lookup, a language binding and a deployed
target are separate questions. The file controls below prove the
reported subset. The [capability matrix](../../../../pkg/lang/capabilities.json)
keeps all 17 cells partial. It cannot count references a reader failed
to extract from source.

The [listed controls](../../../../calibration/oracles/lang-library/lx12/cases.json)
specify 26 deliberately missing or dynamic occurrences. Run
[test_census.py](../../../../calibration/oracles/lang-library/lx12/test_census.py)
with the CLI at `a4d7dac56`. It checks all 43 reference occurrences
and withheld operands including positive controls, repeated calls and
different projections of the same site. It ignores the tree verdict
when grading the file. All 26 controls agreed. It rejected deletion,
duplication, relocation and a missing reason or join for each record
(172/172 mutations). The previous CLI at `cfab3f7ef` failed the Dockerfile
control. The descriptive census below remains available on both CLIs.

The middle column counts recorded occurrences without a file key that
have **both** a line and a reason, divided by all occurrences without
a key. It includes strategy lookups, external base images and repeated
positions. A call without any position counts once in the denominator.
The tool sample includes the incomplete files identified below.
The separate `unresolved` array has its own controls and denominators.
Neither the number of distinct names nor the number of native findings
can be inferred from the occurrence share.

| Dialect | Located with reason / without key | Disposition and deciding evidence |
| --- | ---: | --- |
| Go | 5802/5802 | Proven for recorded file misses. An imported call needs package selection for the active build. |
| Java | 6433/6433 | Proven for recorded file misses. A bare method can have a class-qualified declaration. Types and overload selection determine its binding. |
| C | 3202/3202 | Proven for recorded file misses. Includes and macros depend on the translation unit and compiler flags. |
| C++ | 6978/6980 | Ceiling on position. Two parser recoveries have no trustworthy callee span. A valid member capture or a compiler spelling location would decide them. |
| C# | 2789/2789 | Proven for recorded file misses. A qualified method may have a bare caller. The compilation and receiver type determine the method. |
| Python | 2909/2909 | Proven for recorded file misses. Duplicate definitions share a spelling. The executed scope can rebind a name. |
| JavaScript | 1447/1447 | Proven for recorded file misses. Module selection and runtime property values can change the target. |
| TypeScript | 3695/3695 | Proven for recorded file misses. Imported aliases and overloads need the selected compiler project. |
| Rust | 8867/8867 | Proven for recorded file misses. Crate features and macro expansion decide the active definitions. |
| Dockerfile | 195/195 | Proven for recorded file misses. A variable in COPY can withhold the target. The build supplies its value. |
| Docker Compose | 350/350 | Proven for recorded file misses. A second service can share a key spelling. The project service lookup tests the authored name. |
| GitHub Actions | 249/249 | Proven for recorded file misses. A missing job is a file miss. Action paths and remote actions have separate lookups. |
| Helm | 911/911 | Proven for recorded file misses. Included template availability depends on chart loading and rendering. See [LX-24](lx-24-helm.md). |
| Kubernetes | 10/10 | Proven for recorded file misses. A service account lookup needs the effective namespace and resource set. See [LX-21](lx-21-kubernetes.md). |
| Kustomize | 208/208 | Proven for recorded file misses. A resource path needs the selected repository tree. A local spelling match cannot establish file existence. |
| Terraform | 2059/2059 | Proven for recorded file misses. References can name a variable declared in another module file. |
| CloudFormation | 821/821 | Proven for recorded file misses. Two symbol positions can share a key. Source logical IDs and transformed resources require separate checks. |

The C++ [recovery controls](lx-10-refline.md) cover the missing member
and the callee crossing a declaration. Replaying the two fmt files
returned `no-file-match` with zero as the line on both. The public
[TestLX12FileGroundWithoutLine](../../../../pkg/lang/lx12_calls_test.go)
and the two SQL loaders preserve that absence. Guessing the containing
declaration line would convert an unknown into a false position.

The public reader, `extract`, archive, reference and site rows,
generated wrappers and SQL joins carry the result. A missing key adds
no duplicate call to `unresolved`.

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
binding remain separate. The intermediate CLI at `f9345e29b` changed only
the CloudFormation result on those 17 controls. The file result and `extract -rows` now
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

## Code calls (2027-01-02)

The nine ring 1 code readers now explain the existing file join on the
reference. `to_key_reason` is `no-file-match` when no symbol position in
the result has a key or name equal to the written target. It is
`ambiguous-file-match` when several positions match, even if their keys
are identical. A unique match leaves the field absent. A call can name
a declared method by a shorter spelling or refer to code in another file.
Neither reason establishes a language binding or an error.

Before the run we required every ordered file result to equal the
`f9345e29b` baseline after removing only the added field. The
[checker](../../../../calibration/oracles/lang-library/lx12/calls.py)
independently enumerates matching positions in the baseline symbol
array, including cases where one symbol matches twice by name and key.
It checks each reason against that enumeration, then compares the
reference rows, joins and ordered site positions. [Mutation controls](../../../../calibration/oracles/lang-library/lx12/test_calls.py)
reject a lost or invented site, wrong position, reason or join, and
changes to earlier fields.

The unit for agreement is a file. A call is a reference record. The
next three columns count located sites including repeats. The last
column counts calls without a location. The agreement check requires
their unknown positions to survive. It gives them no location credit.
No files were excluded for a native parser rejection. The Python check
below is the only additional native parser run for this comparison.

| Dialect | Selected | Exact | Rejected | Outside dispatch | Calls | Unique | No match | Multiple | Unlocated |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| go | 64 | 64 | 0 | 0 | 4511 | 702 | 5802 | 0 | 0 |
| java | 64 | 64 | 0 | 0 | 4898 | 84 | 6344 | 89 | 0 |
| c | 64 | 64 | 0 | 0 | 2491 | 535 | 3111 | 91 | 0 |
| cpp | 96 | 94 | 0 | 2 | 4670 | 298 | 6738 | 240 | 2 |
| csharp | 64 | 64 | 0 | 0 | 1659 | 1 | 2789 | 0 | 0 |
| python | 64 | 64 | 0 | 0 | 2474 | 98 | 2896 | 13 | 0 |
| javascript | 32 | 32 | 0 | 0 | 1237 | 63 | 1447 | 0 | 0 |
| typescript | 64 | 64 | 0 | 0 | 2985 | 209 | 3687 | 8 | 0 |
| rust | 64 | 64 | 0 | 0 | 5906 | 714 | 8836 | 31 | 0 |
| Total | 576 | 574 | 0 | 2 | 30831 | 2704 | 41650 | 472 | 2 |

Two spdlog headers (`include/spdlog/fmt/fmt.h` and
`include/spdlog/fmt/xchar.h`) went to the C reader on both sides. The
two unlocated C++ calls are separate cases, both from fmt. They occur in
`include/fmt/ranges.h` and `test/gtest/gmock/gmock.h`. The first lacks a
member identifier and the second crosses a class declaration during error
recovery. Both are part of the [LX-10 controls](lx-10-refline.md).

On the 64 Python files, CPython 3.14.7 `ast.parse` independently reported
798 direct calls to bare names. All 798 agreed by file, spelling, line and
multiplicity in both directions. This separate check concerns positions.
The other eight dialects have the earlier [LX-10](lx-10-refline.md)
position readings. The current file comparison grades only recorded
calls against the symbol array. It cannot detect a call or declaration
that the original reader never emitted. Every dialect stays partial.

The first uses are the nested `extract` result, archive and reference
rows. Join `rows_reference` and `rows_site` on path and reference
index to count occurrences. The hand-listed Python and C++ controls
exercise duplicate positions, two calls on the same line and a
recovered call without a position. The SQL views preserve a null
line in the last case. No call is copied into `unresolved`.

### Reproduction

Use the 18 public Git revisions in [the language readings](../lang)
from [LX-10](lx-10-refline-protocol.md) in a directory by owner-repo.
Run `test_calls.py` then `calls.py SUBJECTS BASELINE CANDIDATE` with
Python 3.14.7 and the same build flags as above. The selection takes
the first 32 regular tracked paths per subject in ascending order of
SHA-256 of the Git path bytes, after the LX-10 extension filter.
Every checkout must be clean at the pin before and after extraction.
Each receipt hashes the selected paths in order with NUL separators.

The 576 selected paths emitted 21,346,235 bytes before and
22,685,856 after in nested JSON, an increase of
6.28 percent. The non-standard imports remained identical at 81
for the Go reader and 260 for the CLI.
With the same Go 1.27.3 flags the stripped darwin/arm64 CLI grew
from 54,261,506 to 54,261,538 bytes (+32).

In both SQLite and DuckDB 1.4.4, the [reference and site controls](../../../../cmd/fathom-lang/sqlkit_calls_test.go)
preserved repeated positions and the unknown line. As a regression check,
Q8 returned 176 rows and Q9 through Q11 each returned 775 on the 36
Cobra files. Q14 returned 11 duplicate groups with 24 members on the
737 cli/cli files. Both engines matched the independent expected rows.

The separate [rows round trip](../../../../pkg/lang/view/rows_corpus_test.go)
uses all regular tracked Go and Python files at these pins and the same
32 paths per subject for the other seven dialects. Of 2,479 selected
files, 2,476 had at least one symbol and entered the round trip. All
2,476 nested results were byte-identical after rebuilding from the rows,
including 37,436 symbols and 74,389 references. The three files without
a symbol are outside this test.

## Sibling context for tool files (2027-01-02)

A directory symlink supplied as `extract -walk -root` silently returned
an empty sibling set. All 64 sampled Helm templates lost chart context.
Opening the named directory before walking it restored the real-root
result on every selected path. The table counts selections within each
group, so two groups can use the same path. A changed output includes
changes to sibling context even when the primary dialect stayed the same.

| Intended dialect | Eligible | Selected | Prior alias dispatch | Real and fixed alias dispatch | Changed outputs | Incomplete among dispatched |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| GitHub Actions | 358 | 64 | 62 | 62 | 0 | 0 |
| Docker Compose | 78 | 64 | 62 | 62 | 2 | 0 |
| Helm | 3906 | 64 | 0 | 64 | 64 | 27 |
| Kustomize | 305 | 64 | 64 | 64 | 0 | 0 |
| Kubernetes | 6946 | 64 | 48 | 48 | 11 | 18 |
| Terraform | 164 | 64 | 64 | 64 | 0 | 0 |
| Total | 11757 | 384 | 300 | 364 | 77 | 45 |

The 20 other dispatches and 45 incomplete results are retained.
Equality here tests path handling. It gives no credit for binding a
reference. The [regression tests](../../../../cmd/fathom-lang/walk_root_test.go)
exercise supervised and in-process extraction, hidden Git metadata,
nested links and a missing directory.

Run [roots.py](../../../../calibration/oracles/lang-library/lx12/roots.py)
from the repository root with the subjects directory and two stripped
CLIs. Use `0e7e6f00e` as the baseline. Supply the LP2-87, LP2-162,
LP2-164 and LP2-165 checkouts by subject and both Terraform revisions from
[the language reading](../lang/terraform.json) by owner-repo. Within each
group the script selects the first 64 eligible tracked regular files by
SHA-256 of the subject, a NUL and the relative path. It compares the bytes
of in-process output from the original real directory with both directory
names on the candidate, and rechecks pins and selections after the run.
Both stripped CLIs measured 54,261,538 bytes on darwin/arm64. The 260
non-standard dependencies were identical.

## Repeated job and service dependencies (2027-01-02)

The document reader retained the earliest position per owner, relation
and target. In the standalone path this lost later occurrences of
GitHub Actions `needs` and Compose `depends_on`. The reader now emits
one file reference per written operand on those edges. Each occurrence
uses `line`. The target set in the graph stays the same.

Two [hand-listed controls](../../../../pkg/lang/lx12_sites_test.go) each
have one bound dependency, two references to an undeclared name on the
same line and one on the following line. The baseline `3d1b42e22`
reported two of four sites in each. The candidate retained all four in
both files. The authored `links` bytes were identical before and after,
with one linked and three missing per file. The [product control](../../../../internal/extractor/local_ref_sites_test.go)
also checks the original document projection and call sets.

Run [dependency_sites.py](../../../../calibration/oracles/lang-library/lx12/dependency_sites.py)
with the same arguments as `roots.py`, using PyYAML 6.0.3 with libyaml.
The comparison counts matching owner names, target spellings and source
lines with multiplicity in both directions. It reads explicit mappings,
sequences and scalar job dependencies. It does not evaluate expressions.

| Group | Selected | Other dispatch | Excluded YAML | Compared | Files with sites | Sites matched before and after | Extra |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Actions | 64 | 2 | 0 | 62 | 13 | 62/62 | 0 |
| Compose | 64 | 2 | 10 | 52 | 22 | 52/52 | 0 |

Nine Compose files contained an alias and one had an unsupported shape.
No dispatched result was incomplete. No public sample output changed.
Only the controls demonstrate the recovered repeats. The measured
positions do not establish that a job or service exists at runtime.
The stripped CLI remained 54,261,538 bytes.

## Tool file keys (2027-01-02)

For each recorded reference, [the comparison](../../../../calibration/oracles/lang-library/lx12/tools.py)
uses the symbols and targets from `a83789dd8`. A declared strategy
bypasses the exact file join. Its reason is `strategy-target` even if a
symbol shares the spelling. With no strategy, zero and multiple matching
symbol positions give the same reasons as the code readers. The [controls](../../../../pkg/lang/lx12_tools_test.go)
cover all six readers and a Compose service whose name equals the key
of a different service. With `db` and `compose.db`, the target
`compose.db` is ambiguous by file key or name. The `in-file-name` strategy
still links it to the explicitly declared name `compose.db`.
A unique file match leaves the field absent. A file
reason gives no verdict on project binding.

Agreement requires a complete result from the intended reader, unchanged
earlier fields, a correct reason on every unjoined reference and exact
position and join rows. Incomplete results fail the completeness requirement
even if all their recorded positions agree. The first six numeric columns
count files. Rejected counts native rejections in this comparison, which
uses no external parser. Files with references and the reference counts
include incomplete results. The separate source checks above have their
own denominators.

| Dialect | Selected | Agreed | Rejected | Outside dispatch | Incomplete | With references | References | Unique | No match | Multiple | Strategy | Unlocated |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| github-actions | 64 | 62 | 0 | 2 | 0 | 59 | 311 | 62 | 0 | 0 | 249 | 0 |
| docker-compose | 64 | 62 | 0 | 2 | 0 | 59 | 542 | 192 | 6 | 34 | 310 | 0 |
| helm | 64 | 37 | 0 | 0 | 27 | 62 | 911 | 0 | 0 | 0 | 911 | 0 |
| kustomize | 64 | 64 | 0 | 0 | 0 | 60 | 450 | 242 | 0 | 0 | 208 | 0 |
| kubernetes | 64 | 30 | 0 | 16 | 18 | 8 | 10 | 0 | 0 | 0 | 10 | 0 |
| terraform | 64 | 64 | 0 | 0 | 0 | 27 | 2261 | 202 | 627 | 0 | 1432 | 0 |
| Total | 384 | 319 | 0 | 20 | 45 | 275 | 4485 | 698 | 633 | 34 | 3120 | 0 |

Every recorded site agreed. The comparison cannot detect a reference
that the earlier reader omitted. It does not resolve template variables,
render charts, evaluate Terraform or look up repository or image contents.
These are partial readings. The [SQL check](../../../../cmd/fathom-lang/sqlkit_calls_test.go)
distinguishes a joined service, two missing operands on one line and
a strategy-owned image target. The [mutation tests](../../../../calibration/oracles/lang-library/lx12/test_tools.py)
reject a lost reference or site, a changed join or line and an incorrect
reason in both representations.

Use the frozen selection from the sibling comparison. Run `test_tools.py`
then `tools.py SUBJECTS BASELINE CANDIDATE` with Python 3.14.7. The
nested JSON across 384 selections grew from 5,027,055 to 5,208,263 bytes
(+3.60 percent). The stripped CLI grew from 54,261,538 to 54,278,130
bytes (+16,592) including the capability matrix. The dependency lists
remained identical at 81 packages for the reader and 260 for the CLI.

## Dockerfile image name lines (2027-01-02)

The document reader had dropped the image-name captures on its tag
calls. The scanner can move a stage from its alias to the beginning of
a continued FROM. Keep the original operand line through that move.
`TestLX12DockerTagLocations` checks continuations before and after the
image, repeated bases and declaration reordering. The multistage LX-10
fixture now locates all seven references, up from four.

On the three [DEP-M3 pins](../../../../calibration/oracles/deps-docker/pins.json),
the [lexical replay](../../../../calibration/oracles/deps-docker/lx20/tag_sites.py)
checked the image name on each captured line against the written single-line
FROM token. Run `tag_sites.py SUBJECTS BASELINE CANDIDATE` with the three
checkouts under SUBJECTS and the baseline CLI from `f26851a25`. The replay
requires identical extracted output after restoring those lines to zero.

| Subject | Selected | Read as Dockerfile | FROM lines | Located tags | With key | Without key |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| docker-cli | 14 | 4 | 46 | 45 | 14 | 31 |
| docker-compose | 30 | 30 | 60 | 60 | 31 | 29 |
| docker-python | 42 | 42 | 42 | 42 | 0 | 42 |
| All | 86 | 76 | 148 | 147 | 45 | 102 |

One `FROM scratch` has no tag call. Ten files took other routes. The
BuildKit semantic comparison in [LX-20](lx-20-dockerfile.md) separately
admits 75 files and excludes tag calls. A captured name on its source
line establishes neither the image identity nor an actual build.

The separate LP2-163 BuildKit range replay checked all 405 file hashes.
Four native refusals and 29 incomplete reads left 372 graded files.
All 932 stage ranges and 618 ARG ranges matched. The product stored-link
parity test passed. With Go 1.27.3, CGO disabled, `-trimpath` and
`-ldflags="-s -w"`, the stripped CLI grew from 54,278,130 to 54,278,258 bytes.

## Dockerfile and CloudFormation file keys (2027-01-02)

The [same position and file-key test](../../../../calibration/oracles/lang-library/lx12/tools.py)
now covers the other two tool readers. A Dockerfile `docker.base_image`
skips stage matching even if the image and stage names are identical.
Its reason is `external-image`. A tag call still uses ordinary spelling
matches. In CloudFormation, a resource and output with the same name can
share a key and occupy two symbol positions. That case accounts for
671 of the 763 ambiguous references. Reporting both positions as a
collision avoids selecting a declaration by order.

| Reader | Selected | Complete | Outside | With references | References | Unique | No match | Multiple | Strategy | External image | Unlocated | Unresolved rows |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| dockerfile | 86 | 76 | 10 | 76 | 320 | 125 | 102 | 0 | 0 | 93 | 0 | 90 |
| cloudformation | 810 | 810 | 0 | 719 | 8446 | 7625 | 0 | 763 | 58 | 0 | 0 | 110 |

The Dockerfile denominator includes all DEP-M3 inputs. The stack
denominator includes only the 810 accepted templates from the earlier
815-file comparison. Five native refusals remain outside it. All 92
undeclared logical ID positions still match the independent reading.
All 200 existing unresolved records were preserved. A missing file key
does not add an unresolved record.

Run [images_stacks.py](../../../../calibration/oracles/lang-library/lx12/images_stacks.py)
with the DEP-M3 subjects directory, CloudFormation corpus, baseline CLI
from `cfab3f7ef` and candidate CLI under cfn-lint 1.52.1. The replay
requires each ordered file, reference and site row to agree after
accounting for the new reasons. The seven selected trees kept byte-equal
`links` output, one Dockerfile link and 38 CloudFormation links. These
trees contain only the selected paths. Their links give no assurance
about a full build or stack deployment.

The nested Dockerfile results grew from 553,647 to 562,710 bytes and
CloudFormation from 5,858,827 to 5,902,050. Both SQL loaders preserve
the external image reason at the source line. The
[hand-listed cases](../../../../pkg/lang/lx12_tools_test.go) cover
stage and image name collisions, resource and output names, and a
separate nested stack lookup. The [mutation controls](../../../../calibration/oracles/lang-library/lx12/test_tools.py)
check both matching rules and detect a dropped or relocated row.
