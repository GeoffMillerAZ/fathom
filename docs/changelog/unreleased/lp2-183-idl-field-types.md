### Added

- `fathom-lang extract` reports the declared type of each protobuf and OpenAPI field under the provisional key `idl.fieldtype.{field...}`, and `facts -values` includes it with `idl.unread`. `treedelta -facts` now reports a type change. A composed, inline or map-valued OpenAPI type reads `unknown`, and a change between two such types is not reported: a changed file has one unknown row with reason `type-unread` and the `count` of those types. A field with a credential-like name now shows its presence and its type.
