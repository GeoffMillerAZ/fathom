LX-55b count: GO

## Count before build (phase 1, no product code)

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
