### Changed

- A whole-file tree-sitter read whose tree holds no syntax error no longer runs the grammar's error query: the reader reads the root's error cost from the parser's memory and runs the query only when it is set. Output is unchanged: the syntax report, the incomplete state, the fingerprints and the symbols are byte-equal on the pools and the LX-3 corpus. The read-CPU figure is the record's N3c-B4 b reading (LX-3c).
