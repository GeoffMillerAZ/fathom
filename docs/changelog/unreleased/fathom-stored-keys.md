### Breaking

- A nested `.proto` message, enum or RPC is keyed by its enclosing names, such as `n.A.I`, so a stored address with the old bare key no longer resolves. An existing index reads every file again on its next ingest.
- A Python class attribute with an annotation and a value is now named `C.count`, not `count`. Python files are extracted again.
