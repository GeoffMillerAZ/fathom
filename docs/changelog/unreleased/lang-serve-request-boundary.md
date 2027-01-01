### Fixed

- Serve accepts a full 1 MiB request before its line ending, reports JSON-RPC error `-32600` before closing on a larger request and accepts MCP initialization with omitted parameters.
