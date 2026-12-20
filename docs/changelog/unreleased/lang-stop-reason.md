### Added

- `pkg/lang` results carry `stop` (`module-memory-limit` or `parse-deadline`) when an engine budget ended the read of the whole file, so a caller can tell a memory or deadline stop from a parse failure without reading the note. The extract schema gains the optional field, and the `fathom-lang -rows` file row carries it the same way, so the rows schema gains it too. The JSON and the rows of a complete read are unchanged.
- A grammar module whose memory grow is refused while it is still under the 64 MiB limit now reads as a memory stop, with the memory note and `stop`, where it read as a plain extractor error before.
