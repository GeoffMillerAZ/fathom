### Changed

- A `deny_reachable` rule (provisional) treats a file whose only unknowns are unpinned external packages as vouched.
- TypeScript and JavaScript dependency reads accept a `package.json` with a byte order mark. An invalid `package.json` now leaves only the external names it could declare unknown.
