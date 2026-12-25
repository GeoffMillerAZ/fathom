### Changed

- `treedelta -facts` on protobuf and OpenAPI: a changed package is one `idl.package` row. A field type is resolved by protobuf scope rules inside its file, and a type the file does not declare reads `unresolved <name>`. A type that cannot be compared is an unknown row with reason `type-name-unresolved`, `value-unread-old` or `value-unread-new`. `idl.unread` and `idl.import` give no change row. A side with `idl.unread` has an `idl.*` unknown row, and nothing is reported as added to or removed from what it did not read.
