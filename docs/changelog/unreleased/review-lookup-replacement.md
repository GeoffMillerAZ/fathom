### Fixed

- `fathom-lang review` (provisional): where a CloudFormation template changes a mapping or a condition, each property that reads one through `Fn::FindInMap` or `Fn::If` has an `unknown` replacement row with reason `lookup-table-changed`. Before this `hazards.replacements` was empty for such a change.
