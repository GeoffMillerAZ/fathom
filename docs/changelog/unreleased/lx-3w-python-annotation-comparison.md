### Fixed

- Python annotations with a subscripted type followed by a comparison chain, including a boolean or conditional continuation, now read clean and produce syntax trees for those forms. Python syntax findings remain advisory while `check` is partial. Every service reads its files again on the first ingest after the upgrade because the grammar lock changes the extractor epoch.
