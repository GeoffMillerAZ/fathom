### Added

- `fathom-lang review -graph` (provisional) adds what changed in the dependency graphs of the two trees to the review, as `treedelta -graph` prints it. It exits 1 when a graph was not built. Output without the flag is unchanged.
- `pkg/lang/change` (provisional) is a new package for operators that need both the views and the composed graphs. `change.ReviewTrees` joins the two.
