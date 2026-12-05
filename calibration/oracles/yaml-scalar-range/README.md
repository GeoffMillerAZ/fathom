# yaml-scalar-range (LX-55b)

Opt-in second parser for the authored ranges of written YAML path operands
(Compose and GitHub Actions links). It is never a gate dependency and is
never imported by the product. The link-site graders stay standard library
only.

- Tool: PyYAML 6.0.3 (MIT), the pure-Python scanner only (`yaml.Loader`).
  `CLoader` is libyaml, the lineage of `gopkg.in/yaml.v3`, so it is not an
  independent position.
- Install outside the repository tree:
  `python3 -m pip install --target SCRATCH/pyyaml pyyaml==6.0.3`
- Run: `python3 -I lx55b_scalar_ranges.py SCRATCH/pyyaml OPERANDS_JSON ROOTS_JSON`

`OPERANDS_JSON` is the operand list written by the LX-55b harness
(`FATHOM_LX55B_TREES=MANIFEST FATHOM_LX55B_OUT=DIR go test ./internal/extractor -run TestLX55b`);
`ROOTS_JSON` maps each subject name (and `control`) to its tree root. The
oracle takes the scalar token's `start_mark.index` and `end_mark.index`,
not node marks (a node starts at its anchor or tag), drops one quote at
each end for a quoted style, and converts a character index to bytes with
`len(text[:index].encode())` over `text = bytes.decode('utf-8')`. It
reports equal, different and not comparable per dialect and form, and
exits 1 on any difference.

## B2 on the product fixtures, and B2b

`FATHOM_LX55B_FIXTURES_OUT=DIR go test ./pkg/lang/view -run TestLX55bOperandFixtures`
writes each LX-55b product fixture and the operands the product ranged; run
`python3 -I lx55b_scalar_ranges.py SCRATCH/pyyaml DIR/operands.json DIR -by-offset`
to compare each with the scanner token that starts at its start byte (one
byte before it for a quoted form).

`lx55b_native_endpoints.py MANIFEST_JSON` (standard library only) reads the
bytes at each operand's range on every link the LX-22 and LX-26 native
oracles attest, joins them by the reader's rule (a `not-written` operand
takes its default) and compares the result with the native endpoint. The
manifest lists `{dialect, subject, root, links, native}` per subject: the
`fathom-lang links` output and the native oracle's JSON
(`calibration/oracles/docker-compose` `-subject` output, or
`calibration/oracles/github-actions` `-xref-out` output).
