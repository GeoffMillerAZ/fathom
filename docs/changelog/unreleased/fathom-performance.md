### Changed

- Full graph loads are faster and resolve constructor calls through an index, with the same results.
- Reads of files without syntax errors use less CPU, with unchanged output.
- A YAML or JSON document on one very long line is read in time that grows with its size.
