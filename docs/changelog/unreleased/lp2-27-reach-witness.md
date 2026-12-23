### Added

- `fathom-lang paths` answers reachability in the new field `reach` (provisional): `yes` with a shortest `witness`, `no` only when every file with no known path to the target has vouched coverage for each followed kind, and `unknown` with the `stoppers` otherwise. An endpoint can be a Go package, written `d:DIR/`. The other fields do not change. Go callers use `compose.FindReachWitness`.
