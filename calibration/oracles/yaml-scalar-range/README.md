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
