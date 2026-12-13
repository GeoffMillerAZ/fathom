### Changed

- A whole-file tree-sitter read whose tree holds no syntax error no longer runs the grammar's error query: the reader reads the root's error cost from the parser's memory and runs the query only when it is set. Output is unchanged: the syntax report, the incomplete state, the fingerprints and the symbols are byte-equal on the pools and the LX-3 corpus. On the 24 TypeScript, TSX and JavaScript pools of the cost record (9,382 reads), total read CPU fell by 6.45 to 7.14 percent across the three measured orders (LX-3c, N3c-B4 b). Other pools and dialects were not timed.
