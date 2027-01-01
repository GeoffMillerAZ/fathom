### Changed

- `fathom-lang dialects` and `facts` report construct evidence for seven Go and five Python version ranges. Both languages still have unmeasured ranges.
- `facts` keeps open or unresolved version ranges unproven. A non-string `project.requires-python` reports a gap. Quoted TOML keys containing dots and nested array tables no longer count as version declarations.
