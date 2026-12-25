### Fixed

- Protobuf files with `import option`, `local` or `export` before a message or enum, or a comment inside an `extensions` statement are now read. A `.proto` file that still cannot be read states `idl.unread` for the whole file.
