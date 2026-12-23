### Fixed

- Declared versions now include the `go` and `toolchain` lines of `go.work`, the version in `.nvmrc` and `.node-version`, and the Poetry `python` constraint in `pyproject.toml`.
- A `python_requires` in `setup.py` or `setup.cfg`, and a Poetry `python` entry written as a table or a list, are reported as `unread-form`.
- A UTF-8 byte order mark no longer hides or spoils a declared version. `go.mod` and `go.work` are unchanged in this respect.
