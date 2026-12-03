### Fixed

- Java: an annotation or a return type written above a declaration's name is a reference made by that declaration, not by the enclosing class, and a top-level class's annotation is no longer dropped (B3).
- Java: a package annotation (`@NonNullApi` in package-info.java) is no longer read as the package of the file's symbols (B4).
- C#: a `record struct` is a struct, no longer a class (B7).
- Kotlin: a function declared in an `init` block is a local of that block, no longer a member of the class (B16).
