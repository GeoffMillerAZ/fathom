### Added

- `fathom-lang links` (provisional) sets `off_by_default` on a `helm-values` link whose read the chart's default values turn off, through `if`, `with`, `range` over an empty default, `else`, `not`, `and`, `or`, `eq` and `ne`. The link stays in the answer. A condition the defaults do not decide marks nothing, and so does a subchart. An unmarked link is not proof that a change renders differently.
