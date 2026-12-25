### Fixed

- A Python file is read as a script only for a `__main__.py`, a shebang line or a module level `if` that compares `__name__` with `"__main__"`. The same words in a comment or a string no longer link an import of a standard module name to a sibling file.
