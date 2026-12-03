### Fixed

- The pre-push pin-loss check (`fathom conserve --strict-plane integrity`) no longer blocks a push that removes, renames, skips or weakens a test in a vendored mirror (a `third_party`, `vendor` or `node_modules` path) just because a governing source names a test of the same bare name. A vendored test is never a pin: its loss is listed as `vendored test, not a pin (review)` with its path and counted as `N vendored (not pins)` on the summary line. A lost test outside vendored paths still blocks exactly as before, whether or not a vendored namesake remains.
