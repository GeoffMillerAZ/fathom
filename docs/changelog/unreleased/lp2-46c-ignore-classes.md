### Changed

- The Dockerfile dependency reader applies ignore-file classes of letters, digits, `_`, `.` and `-`, such as `*.py[cod]`, and visits up to 65536 context entries. Before, either case left the build sources unknown. Other classes are still `unsupported-construct`.
