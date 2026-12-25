### Changed

- `fathom-lang review` now lists the JUnit 4 and 5 tests of changed `.java` files that were removed, renamed, disabled or weakened. A file that does not parse, a JUnit 3 class and a TestNG file read unknown. A changed C#, Kotlin, Ruby, PHP, Swift or Rust test file now reads unknown as `language-unread`. Go callers use `view.ReadJavaTests` and `view.AddReviewJavaTests`.
