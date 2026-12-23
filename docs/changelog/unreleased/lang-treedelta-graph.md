### Added

- `fathom-lang treedelta -graph` (provisional) compares the dependency graphs of two trees. It lists the nodes and arcs only one side holds as added or removed, or as unknown with reasons when the other side was not read well enough to say. Coverage per edge kind reads vouched only when both trees are. Output without the flag is unchanged.
- `compose.DiffGraphs` (provisional) is the same comparison of two composed graphs.
