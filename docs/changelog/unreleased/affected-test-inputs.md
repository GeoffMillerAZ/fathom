### Added

- `fathom-lang affected` (provisional) takes `-observed DIR` and `-declared FILE`, which say what tests read while they run. With either one, any changed file can be a seed, and `test_inputs` names each arc with its source. A test folder with no record, a partial record or an undeclared program start is a stopper. Go callers use `compose.AffectedGoWithTestInputs`.
