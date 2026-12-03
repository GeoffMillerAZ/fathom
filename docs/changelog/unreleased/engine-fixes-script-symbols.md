### Fixed

- Python: a parameter, local assignment or for target that shares an imported name no longer yields a reference, so no file-resolved edge, to the import in the function that binds it (B9).
- JavaScript: `module.exports = function ...` no longer defines a function named `exports` (B10).
- JavaScript and TypeScript: Playwright's `test.step(title, fn)` is no longer a test block (B11).
- JavaScript: a test title holding an escape sequence no longer splits into one test per string fragment; such a title names no test (B12).
- TypeScript: the same escaped-title split no longer states fragment-named, nested tests (B13).
- Rust: an attribute's arguments inside a function body (`#[cfg(not(test))]`) are no longer calls of that function (B14).
- Ruby: `def Const.x` outside Const's own body is no longer a bare top-level method, or a method of the class around it; it is left out (B17).
- Ruby: `define_method` with an interpolated string name no longer defines a method named by the literal `#{...}` text (B18).
- Ruby: a block's implicit parameter (`it`, `_1` to `_9`) is no longer a call to a method of that name (B19).
- PHP: a constant whose value is a bare name (`const LIMIT = PHP_INT_MAX`) no longer defines a second constant for the value (B20).
- PHP: a promoted constructor property is named under its class (`Box.$width`), no longer with no owner (B21).
