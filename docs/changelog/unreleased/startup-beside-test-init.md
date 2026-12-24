### Fixed

- A Go test file that declares `func init()` no longer hides what the package's product files run at start-up. Functions registered with `var _ = register(f)` are reached by the product again. What only the test's `init` calls is still no product reach.
