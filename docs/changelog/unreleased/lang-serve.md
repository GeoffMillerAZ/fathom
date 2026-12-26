### Added

- `fathom-lang serve` answers reads as JSON-RPC 2.0 over stdio for one tree, and its `overlay` method lets `at`, `find`, `outline` and `window` answer over unsaved edits or a diff (provisional). Requests must name the tree digest, and `boundaries`, `closure`, `deps`, `extract` and `mentions` refuse an overlay.
- `fathom-lang serve -mcp` speaks MCP over stdio and offers the tools of the agent tool table that it can run (provisional).
