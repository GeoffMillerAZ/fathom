### Changed

- `fathom-lang dialects` and `facts` report construct evidence for seven Go and five Python version ranges. Both languages still have unmeasured ranges.

### Fixed

- `facts` no longer reports a version range as proven when its upper bound is unmeasured or unresolved. A non-string `project.requires-python` reports a gap. Quoted TOML keys containing dots no longer masquerade as nested declarations.
