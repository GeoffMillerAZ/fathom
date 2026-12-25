### Breaking

- A nested `.proto` message or enum and an RPC are keyed by their enclosing names, such as `n.A.I` and `n.S.Get`. A top-level name keeps its key. The old bare keys such as `n.I` and `n.Get` are gone, so a stored address or note that names one no longer resolves. An existing index reads every file again on its next ingest. `fathom-lang facts` names these entities by the new keys.
