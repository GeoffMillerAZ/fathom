### Changed

- The default tree limits are now 200,000 entries, 65,536 files, 512 MiB and 10 minutes, so a large repository is read whole. The tree limit flags still set them.
- The Go dependency reader reads and parses each imported package file once per batch.
