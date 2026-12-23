### Added

- `fathom-lang facts` reports the IDL surface of protobuf and OpenAPI files under four provisional keys: `idl.type`, `idl.field.{field...}` with its required-ness, `idl.operation` and `idl.unread`, which says why an entity's facts may be short. No default or other value is read. The surface is not yet compared with buf or oasdiff.
