### Added

- `fathom-lang review` now lists the xUnit, NUnit and MSTest tests of changed `.cs` files that were removed, renamed, skipped or weakened. A file with conditional directives or a syntax error reads unknown. A changed C# test file no longer reads `language-unread`. Go callers use `view.ReadCSharpTests`.
