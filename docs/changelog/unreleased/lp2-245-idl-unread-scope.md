### Fixed

- `treedelta -facts` on protobuf and OpenAPI: `idl.unread` hides only the entity it names and what lies below it, so changes in the rest of the file are reported. The `idl.*` unknown row names that entity. An unread part that names no entity still covers the file. A type that one side declares and the other imports under the same full name is no change.
- `treedelta -facts` on OpenAPI: a `type` written beside `$ref` is part of the field type, written `#name&type`. Two operations that differ only in the name of a path parameter are one operation.
