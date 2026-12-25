### Added

- `fathom-lang extract` reports the declared type of each protobuf and OpenAPI field under the provisional key `idl.fieldtype.{field...}`, and `facts -values` includes it with `idl.unread`. `treedelta -facts` now reports a type change. A composed, inline or map-valued OpenAPI type reads `unknown`, and a change between two such types is not reported. A field with a credential-like name has its type masked, and `treedelta` reads it as unknown.
