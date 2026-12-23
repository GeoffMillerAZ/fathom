### Added

- External dependency edges carry `package_url` for a pinned Go or npm package, or `package_withheld` with the reason (provisional). Cargo edges read `ecosystem-unmeasured`. `deps.ReadPackageURL` reads one from a target and its version.
