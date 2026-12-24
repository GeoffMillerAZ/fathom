### Fixed

- `fathom-lang facts` gives a `.json` file that holds a Kubernetes manifest an `unvouched` `resources` coverage record with ground `unclassified`. Before, such a file had no record, so a policy could read its resources as absent (LP2-79).
