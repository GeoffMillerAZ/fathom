### Added

- `fathom-lang segment` and `view.SegmentFile` (provisional) partition a Go, Python, TypeScript or Markdown file into header, symbol and gap regions with byte offsets. The regions join back to the file byte for byte. A region that may hide a symbol reads partial with a reason.
