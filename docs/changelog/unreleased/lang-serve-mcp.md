### Added

- `fathom-lang serve -mcp` (provisional) speaks MCP over stdio. It lists the agent tool table and runs `outline_file` and `enclosing_symbol` with the same answers as `serve`. A listed tool whose command is not a served method answers `tool_not_served`.
- `pkg/lang/supervise.ServeMCP` (provisional).
