### Changed

- The Python dependency reader decides from names, not from substrings, whether a package `__init__.py` can change where its modules come from. Text such as `system`, a comment, a string or `sys.version_info` no longer makes the imports below the package read `missing-config`. An initializer with a syntax error now does.
