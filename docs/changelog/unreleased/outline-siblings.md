### Changed

- `fathom-lang outline` lists symbols that share one line range side by side, unless one owns the other. `const a, b = 1, 2` and `:host, :root` no longer nest one name inside the other. Go callers see the same in `view.Outline`. `Enclosing` and `Touched` are unchanged.
