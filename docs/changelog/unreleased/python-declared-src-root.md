### Changed

- The Python dependency reader reads a `src` layout declared in `pyproject.toml`. Names under `src` bind there, and relative imports no longer stop because `src` has no initializer.
- A symbolic link in a Python tree now blocks `outside-tree` for its own name only. It no longer blocks every name. An archive or a link with an archive suffix still does.
