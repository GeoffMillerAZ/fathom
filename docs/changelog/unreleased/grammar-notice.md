### Changed

- Release archives include grammar licence notices generated from the grammar lock and authenticated pinned source. Publication refuses missing, stale or unsafe notices before attestation or upload.
- The release workflow fetches the pinned grammar sources itself. A `dry_run` input on manual start builds and checks a snapshot and uploads nothing.
