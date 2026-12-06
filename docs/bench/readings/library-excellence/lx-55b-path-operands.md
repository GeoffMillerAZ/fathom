LX-55b verdict: PASS

Every bar is met. The quoted forms and every withheld class are proven on
fixtures only: the pinned corpora write all their ranged operands plain
(Compose 90 of 91 written local operands, the 91st an interpolation;
Actions 259 of 259). A holdout is owed and is not run here.

| Bar | Number | How |
|---|---|---|
| B1 read-back | 349/349 corpus ranges and 54/54 fixture ranges read back to the parser's value; 0 failures | by construction (R3b self-check) and measured (`TestLX55bCount` re-reads every product range of both corpora; `TestLX55bOperandFixtures`) |
| B2 second parser | corpora: Compose 90 plain, Actions 259 plain equal, 0 different, 0 not comparable; fixtures: 33 plain, 10 single, 10 double equal, 0 different, 1 not comparable (tab) | measured, PyYAML 6.0.3 pure scanner on the product's ranges |
| B2b native loader | Compose 74/74 (71 build, 1 extends, 2 includes), Actions 170/170 reusable-workflow endpoints equal; 0 different, 0 withheld | measured, `lx55b_native_endpoints.py` |
| B3 coverage | Compose 90/91 written ranged (98.9%), Actions 259/259 (100%); withheld: interpolation 1, not-written 68, every other reason 0 | measured (zeros measured; merge 0 is no coverage) |
| B4 fixtures | 82 product fixtures, 13 C4 controls, 7 helper readback cases; every reason at least 5 | `TestLX55bOperandFixtures`, `TestYAMLScalarRange*` |
| B5 identity | 960 links on 8 trees equal to main once `operands` is removed; 620 rows without operands and 5 whole outputs byte-identical; 357 extract files equal once the two fields are removed; the four link-site graders pass unchanged | measured against main's `fathom-lang` |
| B6 edit proof | 5 of 5 edits (plain, single with a doubled quote, double with a length change, include, uses) move the target; every other row identical up to the shift | `TestLX55bEditProof` |

## Round 3

| Item | Regression controls in `TestLX55bOperandFixtures` | Result |
|---|---|---|
| Merge provenance | `merge-both`, `merge-shape`, `r3-merge-extends-no-file`, `r3-merge-sequence-nested` | A bounded walk through aliases, merge sequences and nested merge keys must find the named operand. |
| Applicable defaults | `nw-override-shape`, `r3-extends-defaults` | Omit the defaulted operand for an auto-loaded override or an extending service. |
| Alias provenance | `r3-alias-build-map`, `r3-alias-service-map`, `r3-alias-step-map` | Aliased ancestor mappings withhold the operand as `alias`; an anchored mapping written at the use site retains its authored range. |
| Remote Actions uses | `r3-remote-uses-expression` | A written remote repository with an interpolated version has no operand entry. |

The negative fixtures failed before the fixes and pass under race.
The five pinned selections replayed all 700 links, with byte ranges
and withholding counts unchanged from round 2 and every existing link
field equal. PyYAML 6.0.3 agreed on all 349 comparable corpus ranges.
Of 54 ranged fixture operands, it agreed on all 53 comparable cases
and refused the retained tab control.

## Build (round 2)

### The carrier (ruled in round 2)

`lang.Fact`, `lang.Reference` and `lang.Unresolved` gain two optional
fields, both omitted when empty: `range` (`lang.SourceRange`) and
`range_withheld` (one of `block-scalar`, `multi-line`, `escape`, `alias`,
`property`, `merge`, `interpolation`, `readback`). At most one is set. The
readers set them from the raw yaml.v3 node in their own parse:

- Compose build and extends (`addComposeFacts`): the value fact
  (`compose.build.context`, `compose.build.dockerfile`,
  `compose.extends.file`) carries the range or the reason; the class fact
  carries `merge` (a merged mapping supplies the unwritten key) or `interpolation` (a `$`,
  where no value fact is written). A remote context carries neither.
- Compose includes: the include reference (or the no-target unresolved
  entry) the document engine produced, matched by value and line.
- Actions: each `uses_action` and `calls_workflow` reference or unresolved
  entry whose value is local (`./`, `$/`, `.\`) or an expression that
  does not have a written remote repository (`interpolation`), from a parse that also runs when the file's
  declarations are unreadable.

`not-written` comes from a `defaulted` class where the Compose default
applies. Auto-loaded override files and extending services omit that
entry. Every result with neither field is unchanged, and
the rows export carries both fields on reference, unresolved and fact rows
(the SQL kit leaves them in `rows_raw`: no new column).

### Coverage per dialect and role (B3)

| Dialect | Edge | Role | Written | Ranged | Withheld (reason) | Not written |
|---|---|---|---:|---:|---|---:|
| Compose | build_dockerfile | context | 78 | 78 | 0 | 0 |
| Compose | build_dockerfile | dockerfile | 10 | 9 | 1 (interpolation) | 68 |
| Compose | extends | path | 1 | 1 | 0 | 0 |
| Compose | includes | path | 2 | 2 | 0 | 0 |
| Actions | calls_workflow | path | 170 | 170 | 0 | 0 |
| Actions | uses_action | path | 89 | 89 | 0 | 0 |

Withheld by reason on the corpora: interpolation 1, not-written 68;
block-scalar, multi-line, escape, alias, property, merge and readback 0
(measured). `readback` is zero on both corpora.

### Fixtures per class (B4)

Product fixtures (`pkg/lang/view/lx55b_operands_test.go`), operands per
class: single-quoted ranges 10, double-quoted ranges 10, block-scalar 6,
multi-line 6, escape 6, alias 13, property 6, merge 8, interpolation 5,
not-written 30; each class has one fixture taken from a real file's shape
(a CI workflow step, a service with build args, an override file, a shared
anchor) and written from scratch. `readback` cannot be reached through the
readers on any fixture; its seven cases are at the helper
(`TestYAMLScalarRangeReadback`: no node, a sequence, a mapping, stale bytes,
a position past the end, a shifted value, a changed quote). The thirteen C4
controls run through the product; the other seven count controls (doubled
quote, escape, multi-line, block, interpolation, tag, merge) are class
fixtures.

The tab control is not comparable: PyYAML 6.0.3 (YAML 1.1) refuses a tab
that starts a token. Checked by hand against the YAML 1.2 rule: after the
mapping value indicator `:` the separation `s-separate-in-line` is
`s-white+`, and `s-white` is a space or a tab, so `context:<TAB>./app` is a
valid plain scalar `./app`. The product's range is [43, 48): byte 42 is the
tab, the bytes at the range are `./app`, which is the parser's value, and
byte 48 is the line feed that ends the scalar.

### Native loader (B2b)

The Compose oracle (`calibration/oracles/docker-compose`, run with the
Docker Compose binary present in this VM, v5.7.1, not the earlier pinned
binary) reproduced 36 and 38 native endpoints; the Actions oracle
(`@actions/workflow-parser` 0.3.61) 170 reusable-workflow endpoints. For
each attested link the bytes at its ranges, joined by the reader's rule
(a `not-written` operand taking `.` or `Dockerfile`), equal the endpoint.

### Identity (B5)

Main's and this branch's `fathom-lang links` over the five corpus trees
and three Kustomize and Kubernetes pins (kustomize `examples`,
argocd-example-apps, kubernetes/examples): 960 links, 340 with operands,
all equal once `operands` is removed and in the same order; the five trees
with no operand are byte-identical. `extract` over 357 YAML files of three
trees: equal once `range` and `range_withheld` are removed (350 rows carry
one). The Compose link-site grader (36/36, 38/45 with the same split) and
both Actions graders (source records, link sites) pass on this branch's
output unchanged.

### The helper's contract (for LX-55c and LX-55d)

`yamlScalarRange(src, n)` takes a file's bytes and the raw yaml.v3 node of
one value (before any alias is followed or any line rewritten) and returns
either a `core.SourceRange` or a reason. It walks from offset 0 (skipping a
UTF-8 byte order mark, counting lines on CRLF, CR, LF, NEL, LS and PS and
columns one per UTF-8 character) to the node's line and column, and emits
a range only when the bytes there read back to the parser's value under
three closed forms: a plain scalar on one line (ending at a break, the end,
blanks before a comment or a break, or a flow indicator), a single-quoted
scalar on one line (`''` halved), or a double-quoted scalar on one line with
no backslash; the range covers the text between the quotes. Otherwise it
returns `alias`, `property`, `block-scalar`, `multi-line`, `escape` or
`readback` (a stream that is not UTF-8, a node that is no scalar, or any
other disagreement). `interpolation`, `merge` and `not-written` are the
caller's to decide. The range's own line counts LF only. A reader builds one
`yamlRanger` per file and calls `scalar` per node.

### Reproduction (build)

Fetch the pins into scratch as for the count, run the branch's
`fathom-lang links -family F -root TREE` per subject and the count harness
(below) with the same manifest: it now also checks each product operand
against the count (role, range or reason, read-back) and writes the
product's ranges to `operands.json`. Run the oracle on it, and with
`-by-offset` on the fixture export
(`FATHOM_LX55B_FIXTURES_OUT=DIR go test ./pkg/lang/view -run TestLX55bOperandFixtures`).
Run the native oracles and
`python3 -I calibration/oracles/yaml-scalar-range/lx55b_native_endpoints.py MANIFEST`.

Holdout: owed after landing, on two repositories the maintainer names.

## Count before build (phase 1, no product code)

LX-55b count: GO

Taken with a test-only harness (`internal/extractor/lx55b_count_test.go`,
`TestLX55bCount`) over the link rows that `fathom-lang links` reports on
the pinned corpora, and an opt-in second parser
(`calibration/oracles/yaml-scalar-range/`, PyYAML 6.0.3, pure-Python scanner).
The pools are the LX-22 and LX-26 link-site pools unchanged: Compose
`samples` (docker/awesome-compose) and `suite` (docker/compose
`pkg/e2e/fixtures`), 81 link sites; Actions `workflows`, `cli` and
`framework` (the three pins of `calibration/corpus.d/github-actions.yaml`,
staged with the LX-26 selection: `.github/workflows/*.y*ml` and
`.github/**/action.y*ml`), 619 link sites. Both totals equal the LX-22 and
LX-26 readings.

### C1 Operands by link kind and role

| Dialect | Link kind | Sites | Role | Written | Not written |
|---|---|---:|---|---:|---:|
| Compose | build_dockerfile | 78 | context | 78 | 0 |
| Compose | build_dockerfile | 78 | dockerfile | 10 | 68 |
| Compose | extends | 1 | path | 1 | 0 |
| Compose | includes | 2 | path | 2 | 0 |
| Actions | calls_workflow | 218 | path | 170 | 0 |
| Actions | uses_action | 401 | path | 89 | 0 |

Compose: 91 written local operands, 68 not written (a defaulted
Dockerfile). Actions: 259 written local operands. Of the Actions sites, 354
read `remote` and carry no operand, and 6 more read `unreadable` (an
invalid action declaration) while naming a remote action, so they carry no
local operand either; the other 7 `unreadable` sites name a local action
and are counted.

### C2 Written operands by YAML form

| Dialect | plain | single | double | block-scalar | multi-line | escape | alias | property | merge | interpolation | readback |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Compose | 90 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 0 |
| Actions | 259 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

Closed forms: Compose 90/91 (98.9%), Actions 259/259 (100%). The one
Compose interpolation is the dockerfile of the `needs-render` build site.
The corpora write every local path operand plain; the quoted forms are
exercised by the C4 controls only.

### C3 Independent position (PyYAML 6.0.3 scanner)

| Dialect | Form | Equal | Different | Not comparable |
|---|---|---:|---:|---:|
| Compose | plain | 90 | 0 | 0 |
| Actions | plain | 259 | 0 | 0 |
| Controls | plain | 12 | 0 | 1 |
| Controls | single | 3 | 0 | 0 |
| Controls | double | 2 | 0 | 0 |

Zero differences (measured). The control that is not comparable is the tab
before a value: PyYAML (YAML 1.1) refuses a tab that starts a token, while
yaml.v3 reads it.

### C4 Controls

Twenty controls written from scratch, each a Compose file, in
`lx55bControlCases`: a byte order mark, CRLF line ends, a non-ASCII
character before the operand on its line, a tab before a value, a flow
sequence, a flow mapping, a comment after the value, an anchor on the
value (and its alias), a key and value on different lines with the value's
text in a comment on the key's line at the value's column, a lone CR and a
NEL as line breaks, a document start marker, trailing spaces, a doubled
single quote, an escape, a multi-line plain scalar, a block scalar, an
interpolation, an explicit tag and a merge key. Each control's classes
match the expected classes (`TestLX55bControls`).

### Floor

Fixed in the brief, per dialect: at least 30 comparable Compose operands
and at least 100 Actions operands with zero differences in C3, and at least
80 percent of written local operands in the three closed forms.

- Compose: 90 comparable (floor 30), 0 differences, 98.9% closed (floor 80%).
- Actions: 259 comparable (floor 100), 0 differences, 100% closed (floor 80%).

Decision at the floor: GO.

### Reproduction (count)

Fetch the five pins of `calibration/corpus.d/docker-compose.yaml` and
`calibration/corpus.d/github-actions.yaml` into a scratch directory outside
the repository. Stage the Actions selection per subject. Run
`fathom-lang links -family docker-compose -root TREE` (or
`-family github-actions`) per subject and save each output. Write a
manifest `[{dialect, subject, root, links}]` and run
`FATHOM_LX55B_TREES=MANIFEST FATHOM_LX55B_OUT=DIR go test ./internal/extractor -run TestLX55b -v`.
Then run
`python3 -I calibration/oracles/yaml-scalar-range/lx55b_scalar_ranges.py PYYAML_DIR DIR/operands.json ROOTS_JSON`
with `ROOTS_JSON` mapping each subject, and `control` to `DIR`, to its root.
