### Added

- LP2-222: `fathom-lang inventory` (provisional) lists the packages that `package.json`, `pyproject.toml` and `go.mod` declare, with name, group, line and pin class. A manifest or a form that is not read is an unknown entry with a reason. `pkg/lang/view` adds `InventoryWithPackages`.
