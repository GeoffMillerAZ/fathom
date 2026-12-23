### Fixed

- `fathom-lang delta -schema` no longer calls a removed directive definition breaking when the new document still applies that directive. The class is now unknown with the reason `undefined_directive`, because the definition may live in another file. The same holds for a directive that is added where the old document already applied it.
