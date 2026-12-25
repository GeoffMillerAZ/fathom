### Added

- `fathom-lang facts` reports the IDL surface of protobuf and OpenAPI files under four provisional keys: `idl.type`, `idl.field.{field...}` with its required-ness, `idl.operation` and `idl.unread`, which says why an entity's facts may be short. No default or other value is read. A fact of a nested message or an rpc names its symbol's key when only one symbol has it. A `$ref` in place of `properties`, `paths` or named schemas is `idl.unread`, never a field or type. Against buf and oasdiff, protobuf files the parser refuses still give no surface.
