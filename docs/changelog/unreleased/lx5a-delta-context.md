### Changed

- Go symbol deltas compare authored fingerprint context, so changes to a grouped const spec or an admitted directive can be reported even with equal node tokens. Declaration-kind changes with complete evidence appear as separate exact removals and additions. The review document's symbol entries follow delta. Its properties still use the context-free comparison until LX-43c.
