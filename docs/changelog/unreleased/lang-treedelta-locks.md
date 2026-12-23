### Added

- `fathom-lang treedelta -locks` (provisional) says what a lockfile change did: per npm or Cargo lockfile that differs, the packages added, removed and changed in version, source class changes and removed integrity marks. A refused lockfile reads unknown with no rows. Output without the flag is unchanged.
- `deps.DiffLockfiles` (provisional) is the same comparison of the two sides of one lockfile.
